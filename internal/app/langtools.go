package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

const (
	langLogToolEntries = 100
	langLogToolMost    = 1000
	langLogToolBytes   = 200 << 10
)

type langLogOut struct {
	Server  string   `json:"server"`
	State   string   `json:"state"`
	Detail  string   `json:"detail,omitempty"`
	Problem string   `json:"problem,omitempty"`
	File    string   `json:"file,omitempty"`
	Left    int      `json:"older_entries_left_out,omitempty"`
	Hidden  []string `json:"hidden,omitempty"`
	Log     string   `json:"log"`
}

func (a *App) readLanguageServerLog(caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Path     string `json:"path"`
		Worktree string `json:"worktree"`
		Contains string `json:"contains"`
		Limit    int    `json:"limit"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	if args.Path == "" {
		return nil, errors.New("path is missing: a file of the language, as src/main.go")
	}
	if args.Worktree == "" {
		_, own, _, ok := a.State.Pane(caller.ID)
		if !ok {
			return nil, errors.New("worktree is missing: the worktree's id from list_worktrees")
		}
		args.Worktree = string(own.ID)
	}
	sc := a.scopeOf(caller.ID)
	sp, wt, err := a.findSeenWorktree(sc, args.Worktree)
	if err != nil {
		return nil, err
	}
	if err := a.readsCode(sc, sp); err != nil {
		return nil, err
	}
	l := lang.ForPath(args.Path)
	if l.Server == nil {
		return nil, fmt.Errorf("bento runs no language server for %s", args.Path)
	}
	st := a.LangStatus(wt.ID, args.Path)
	out := langLogOut{Server: st.Server, State: st.State, Detail: st.Detail, Problem: st.Problem, File: st.Log}
	entries := a.serverSaid(wt.ID, args.Path)
	if want := strings.ToLower(args.Contains); want != "" {
		var kept []langEntry
		for _, e := range entries {
			if strings.Contains(strings.ToLower(e.Kind+" "+e.Level+" "+e.Text), want) {
				kept = append(kept, e)
			}
		}
		entries = kept
	}
	limit := args.Limit
	if limit <= 0 {
		limit = langLogToolEntries
	}
	limit = min(limit, langLogToolMost)
	from, size := len(entries), 0
	for from > 0 && len(entries)-from < limit {
		n := len(langLogLine(entries[from-1]))
		if size+n > langLogToolBytes && from < len(entries) {
			break
		}
		size += n
		from--
	}
	out.Left = from
	var b strings.Builder
	for _, e := range entries[from:] {
		b.WriteString(langLogLine(e))
	}
	text := b.String()
	if len(text) > langLogToolBytes {
		text = strings.ToValidUTF8(text[:langLogToolBytes], "") + "\n… cut here: the rest is in file"
	}
	var hidden []string
	out.Log, hidden = hideTerminal(text, nil, hidden)
	out.Hidden = hiddenWords(hidden)
	return out, nil
}

func (a *App) serverSaid(wt core.ID, path string) []langEntry {
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if s := a.langSessionOfLocked(wt, path); s != nil {
		return s.log.said()
	}
	return nil
}
