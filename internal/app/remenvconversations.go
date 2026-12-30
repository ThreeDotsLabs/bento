package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const remEnvConversationsWithin = 2 * time.Minute

var codexRolloutID = regexp.MustCompile(`^rollout-.*-([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?:_[^/]*)?\.jsonl$`)

func (a *App) RemEnvConversations(id core.ID) (core.RemEnvConversations, bool) {
	l, ok := a.remEnvsState().conversations[id]
	if !ok {
		return core.RemEnvConversations{}, false
	}
	out := *l
	h, known := a.State.RemEnv(id)
	if known {
		out.Rows = a.namedRemEnvConversations(h, l.Rows)
	}
	out.Again = a.agentsAgainOn(id)
	return out, true
}

func (a *App) RefreshRemEnvConversations(id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil {
		return
	}
	st := a.remEnvsState()
	if st.conversations == nil {
		st.conversations = map[core.ID]*core.RemEnvConversations{}
	}
	l := st.conversations[id]
	if l == nil {
		l = &core.RemEnvConversations{}
		st.conversations[id] = l
	}
	if l.Reading {
		return
	}
	l.Reading = true
	copies := a.lastCopiesOn(h)
	folders := a.remEnvWorktreeFolders(h)
	asked := map[string]bool{}
	if q, ok := st.serverAsks[id]; ok {
		for _, f := range q.Conversations {
			asked[f.Path] = true
		}
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), remEnvConversationsWithin)
		defer cancel()
		rows, older, gone, err := a.readRemEnvConversations(ctx, h, copies, folders, asked)
		a.post(func() {
			l := a.remEnvsState().conversations[id]
			if l == nil {
				return
			}
			l.Reading, l.At = false, a.now()
			if err != nil {
				l.Err, l.Rows = said.Of(err), nil
				return
			}
			l.Err, l.Rows, l.Older = "", rows, older
			st := a.remEnvsState()
			if st.goneThere == nil {
				st.goneThere = map[core.ID]map[core.ID]bool{}
			}
			st.goneThere[id] = gone
			a.wantAskedPrompts(id)
		})
	})
}

func (a *App) remEnvWorktreeFolders(h core.RemEnv) map[core.ID]string {
	out := map[core.ID]string{}
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			if w.RemEnv == h.ID {
				out[w.ID] = a.State.WorktreePlace(w).FolderThere(w.Path)
			}
		}
	}
	return out
}

func (a *App) readRemEnvConversations(ctx context.Context, h core.RemEnv, copies []remEnvCopy, folders map[core.ID]string, asked map[string]bool) (rows []core.RemEnvConversation, older bool, gone map[core.ID]bool, err error) {
	more, fell, err := a.machineCopies(ctx, h, copies)
	if err != nil {
		return nil, false, nil, err
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return nil, false, nil, err
	}
	defer release()
	seen := map[string]bool{}
	for _, c := range append(slices.Clone(copies), more...) {
		if c.volume != "" && !c.whole {
			if c.cfg, err = api.AgentConfig(ctx, c.volume); err != nil {
				return nil, false, nil, err
			}
		}
		src, _ := c.source()
		files, err := filesUnder(ctx, api, src)
		if err != nil {
			return nil, false, nil, err
		}
		for _, r := range a.copyConversations(c, src, files) {
			key := r.Volume + "\x00" + string(r.Kind) + "\x00" + r.Session
			if !seen[key] {
				seen[key] = true
				rows = append(rows, r)
			}
		}
	}
	for i := range rows {
		for _, f := range rows[i].Files {
			here := rows[i].Here[f]
			if !asked[f] || here == "" {
				continue
			}
			chk, err := a.checkCopy(ctx, api, h.Revision, f, here)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, false, nil, err
			}
			rows[i].Copy = &chk
			break
		}
	}
	gone = map[core.ID]bool{}
	for id, dir := range folders {
		if _, err := api.StatFile(ctx, dir, false); errors.Is(err, fs.ErrNotExist) {
			gone[id] = true
		} else if err != nil {
			return nil, false, nil, err
		}
	}
	slices.SortStableFunc(rows, func(x, y core.RemEnvConversation) int {
		if c := y.Written.Compare(x.Written); c != 0 {
			return c
		}
		return strings.Compare(x.Session, y.Session)
	})
	return rows, fell >= 0, gone, nil
}

func (a *App) copyConversations(c remEnvCopy, src string, files []thereFile) []core.RemEnvConversation {
	kind := core.AgentClaude
	switch {
	case c.codex || c.whole && strings.HasSuffix(c.src, "/codex/sessions"):
		kind = core.AgentCodex
	case c.opencode || c.whole && strings.HasSuffix(c.src, "/opencode/data"):
		kind = core.AgentOpencode
	}
	volume := c.volume
	if volume == "" {
		volume = path.Base(c.cfg)
	}
	at := map[string]int{}
	var out []core.RemEnvConversation
	held := map[string]bool{}
	for _, f := range files {
		rel := strings.TrimPrefix(f.path, src+"/")
		session := conversationSession(kind, rel)
		if session == "" {
			continue
		}
		i, ok := at[session]
		if !ok {
			i = len(out)
			at[session] = i
			out = append(out, core.RemEnvConversation{Session: session, Kind: kind, Volume: volume})
			held[session] = c.mac != ""
		}
		r := &out[i]
		r.Files = append(r.Files, f.path)
		r.Size += f.fi.Size
		if f.fi.ModTime.After(r.Written) {
			r.Written = f.fi.ModTime
		}
		if why := uncopyableWhy(c, rel, f); why != "" && r.Uncopyable == "" {
			r.Uncopyable = why
		}
		if c.mac != "" {
			here := filepath.Join(c.mac, filepath.FromSlash(rel))
			st, err := a.Files.Lstat(here)
			copied := err == nil && st.Mode().IsRegular()
			if copied {
				if r.Here == nil {
					r.Here = map[string]string{}
				}
				r.Here[f.path] = here
			}
			held[session] = held[session] && copied && st.Size() >= f.fi.Size
		}
	}
	out = slices.DeleteFunc(out, func(r core.RemEnvConversation) bool {
		return kind == core.AgentClaude && !slices.Contains(r.Files, path.Join(src, r.Session+".jsonl"))
	})
	for i := range out {
		out[i].OnMac = held[out[i].Session] && out[i].Uncopyable == ""
	}
	return out
}

func conversationSession(kind core.AgentKind, rel string) string {
	parts := strings.Split(rel, "/")
	switch kind {
	case core.AgentCodex:
		if m := codexRolloutID.FindStringSubmatch(parts[len(parts)-1]); m != nil {
			return m[1]
		}
		return ""
	case core.AgentOpencode:
		for _, p := range parts {
			if strings.HasPrefix(p, "ses_") {
				return strings.TrimSuffix(p, ".json")
			}
		}
		return ""
	}
	if len(parts) == 1 {
		if path.Ext(rel) != ".jsonl" {
			return ""
		}
		return strings.TrimSuffix(rel, ".jsonl")
	}
	if parts[0] == "memory" {
		return ""
	}
	return parts[0]
}

func uncopyableWhy(c remEnvCopy, rel string, f thereFile) string {
	if c.mac == "" {
		return whyNoFolder(c.harness())
	}
	for _, p := range strings.Split(rel, "/") {
		if !remEnvFileName.MatchString(p) {
			return whyName
		}
	}
	switch {
	case !f.fi.Mode.IsRegular():
		return whyLink
	case f.fi.Size > maxCopiedFile:
		return whyTooBig()
	}
	return ""
}

func (a *App) namedRemEnvConversations(h core.RemEnv, rows []core.RemEnvConversation) []core.RemEnvConversation {
	type there struct {
		wt      core.Worktree
		removed bool
	}
	byVolume := map[string]there{}
	for _, r := range a.State.Removed {
		if r.Worktree.RemEnv == h.ID {
			byVolume[r.Worktree.AgentFolder()] = there{r.Worktree, true}
		}
	}
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			if w.RemEnv == h.ID {
				byVolume[w.AgentFolder()] = there{wt: w}
			}
		}
	}
	asked := map[string]string{}
	if q, ok := a.remEnvsState().serverAsks[h.ID]; ok {
		for _, f := range q.Conversations {
			asked[f.Path] = f.Why
		}
	}
	gone := a.remEnvsState().goneThere[h.ID]
	others := a.remEnvLive(h.ID).Agents
	open, closed := map[string]string{}, map[string]string{}
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			for _, t := range w.Tabs {
				for _, p := range t.Panes {
					if p.Kind == core.PaneAgent && p.SessionID != "" {
						open[p.SessionID] = cmp.Or(a.State.AgentTitleOfPane(p.ID), t.Title)
					}
				}
			}
		}
	}
	for _, e := range a.State.Recent {
		if e.Closed && e.Kind == core.PaneAgent && e.SessionID != "" {
			closed[e.SessionID] = e.Title
		}
	}
	var prompts map[string]string
	if p := a.remEnvsState().prompts[h.ID]; p != nil {
		prompts = p.got
	}
	out := slices.Clone(rows)
	for i := range out {
		r := &out[i]
		_, ours := open[r.Session]
		r.Prompt = prompts[r.Session]
		r.Title = cmp.Or(open[r.Session], closed[r.Session], r.Prompt, r.Kind.Name())
		for _, f := range r.Files {
			if why, ok := asked[f]; ok && why != "" {
				r.Uncopyable, r.OnMac, r.Asked = why, false, true
				break
			}
		}
		w, known := byVolume[r.Volume]
		if known {
			r.WorktreeID, r.Worktree = w.wt.ID, cmp.Or(w.wt.Name, w.wt.Branch)
		}
		cant := r.Kind.Name() + " can't be started in it"
		switch {
		case !known:
			r.NoOpen = "bento has no record of its worktree on " + h.Name + ": " + cant
		case w.removed || w.wt.Gone || gone[w.wt.ID]:
			r.NoOpen = "its worktree " + r.Worktree + " is no longer on " + h.Name + ": " + cant
		case !resumableID(r.Kind, r.Session):
			r.NoOpen = "can't be opened: " + r.Kind.Name() + " can't resume a conversation with this id"
		}
		if r.NoOpen != "" {
			continue
		}
		if ours {
			continue
		}
		dir := a.State.WorktreePlace(w.wt).FolderThere(w.wt.Path)
		for _, ag := range others {
			if ag.Device != h.Device && ag.WorktreeDir == dir && ag.Agent == r.Kind.Name() {
				r.NoOpen = fmt.Sprintf("%s that %s started runs in %s there: bento can't tell whether it runs this conversation", r.Kind.Name(), cmp.Or(ag.DeviceName, "another Mac"), r.Worktree)
				break
			}
		}
	}
	return out
}

func resumableID(kind core.AgentKind, id string) bool {
	if kind == core.AgentOpencode {
		return remEnvOpencodeSession.MatchString(id)
	}
	return core.PlainSessionID(id)
}

func (a *App) OpenRemEnvConversation(id core.ID, session string, background bool) error {
	l, ok := a.RemEnvConversations(id)
	if !ok {
		return errors.New("bento hasn't listed the conversations there yet")
	}
	for _, r := range l.Rows {
		if r.Session != session {
			continue
		}
		if r.NoOpen != "" {
			return errors.New(r.NoOpen)
		}
		title := ""
		if r.Title != r.Kind.Name() && r.Title != r.Prompt {
			title = r.Title
		}
		return a.Dispatch(a.now(), core.OpenRemEnvConversation{WorktreeID: r.WorktreeID, Session: r.Session, Agent: r.Kind.Name(), Title: title, Background: background})
	}
	h, _ := a.State.RemEnv(id)
	return fmt.Errorf("no conversation %s on %s: list them again", session, h.Name)
}

func (a *App) noteStartWhileAsked(env, paneID core.ID) {
	st := a.remEnvsState()
	if _, asked := st.serverAsks[env]; !asked {
		return
	}
	if st.serverAskAgain == nil {
		st.serverAskAgain = map[core.ID]map[core.ID]bool{}
	}
	if st.serverAskAgain[env] == nil {
		st.serverAskAgain[env] = map[core.ID]bool{}
	}
	st.serverAskAgain[env][paneID] = true
}

func (a *App) agentsAgainOn(env core.ID) int {
	n := 0
	for pane := range a.remEnvsState().serverAskAgain[env] {
		_, wt, _, ok := a.State.Pane(pane)
		if s := a.sessions.get(pane); ok && wt.RemEnv == env && s != nil && !s.ending {
			n++
		}
	}
	return n
}
