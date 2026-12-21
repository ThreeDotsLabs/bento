package app

import (
	"context"
	"errors"
	"io"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

var errRemEnvLangOld = errors.New("this remote environment's server runs no language server")

func langKey(space core.ID, group string, remEnv core.ID) string {
	k := sessionKey(space, group)
	if remEnv != "" {
		k += "\x00" + string(remEnv)
	}
	return k
}

func serverPath(w core.Worktree, full string) string {
	if w.RemEnv == "" {
		return full
	}
	_, remote, ok := remenv.SplitRemEnvPath(full)
	if !ok {
		return ""
	}
	return remote
}

func (a *App) remEnvRunsLang(w core.Worktree, l lang.Language) bool {
	if l.Server == nil || a.RemEnvs.Link == nil || a.langOff(l) {
		return false
	}
	if _, ok := remenv.LangServers[lang.Head(l).Server.Name()]; !ok {
		return false
	}
	if caps, known := a.remEnvsState().caps[w.RemEnv]; known && len(caps) > 0 && !slices.Contains(caps, remenvapi.StreamProgram) {
		return false
	}
	return true
}

func (a *App) remEnvLangStatus(st lang.Status, w core.Worktree, path string, l lang.Language) lang.Status {
	st.RemEnv = hostName(a.State, w.RemEnv)
	if !a.remEnvRunsLang(w, l) {
		return st
	}
	sp, _, _ := a.worktreeOf(w.ID)
	st.State = "stopped"
	st.SpaceID, st.Space = string(sp.ID), sp.Name
	if p, ok := tools.LangPickFor(st.Server); ok {
		st.AddTool, st.AddOff, st.Pinned = p.Server, p.Greyed, p.Version
	}
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	s, have := a.lang.sessions[langKey(sp.ID, lang.Head(l).ID, w.RemEnv)]
	switch {
	case !have:
	case s.oldServer:
		st.State = "none"
	case s.noProgram:
		st.State, st.NotInImage = "none", true
	default:
		st.State, st.Detail, st.Folders = s.state, s.detail, len(s.folders)
		st.Can = canOf(s)
		st.Output, st.ServerOlder = s.output, s.older
		st.Since, st.Typical, st.Forecast = a.langWaitLocked(s)
		a.langStatusProblemLocked(&st, s)
		a.langSetupLocked(&st, s, w, path)
		st.Code = s.diagCountLocked(w.ID)
		if v, why := remEnvServerOld(sp.Sandbox, st.Server); why != "" && !a.lang.remKept[lang.Head(l).ID] {
			st.State, st.Version, st.Detail = "outdated", v, why
		}
	}
	return st
}

func remEnvServerOld(sb core.Sandbox, server string) (version, why string) {
	p, ok := tools.LangPickFor(server)
	if !ok || p.Min == "" {
		return "", ""
	}
	switch {
	case sb.FrozenPackages != nil && slices.Contains(sb.Packages, server) && sb.FrozenPackages.Packages[server].Version != "":
		version = tools.DebianUpstream(sb.FrozenPackages.Packages[server].Version)
	case sb.Frozen[p.Tool].Version != "":
		version = sb.Frozen[p.Tool].Version
	default:
		return "", ""
	}
	if tools.Compare(version, p.Min) >= 0 {
		return "", ""
	}
	return version, "is older than bento's editor takes (" + p.Min + " or newer)"
}

func (a *App) remEnvLangOpen(s *langSession, sp core.Space) (string, func(context.Context, lsp.Handlers) (*lsp.Client, error), bool) {
	h, ok := a.State.RemEnv(s.remEnv)
	link := a.RemEnvs.Link
	if !ok || link == nil || len(s.folders) == 0 {
		return "", nil, false
	}
	ids := make([]core.ID, 0, len(s.folders))
	for id := range s.folders {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	_, w, ok := a.worktreeOf(ids[0])
	if !ok {
		return "", nil, false
	}
	root := s.folders[ids[0]]
	spec := remenv.ProgramSpec{Server: s.adapter.Name(), WorktreeDir: root, Image: image.Tag(), ImageUser: remEnvAgentImageUser, Docker: h.Docker}
	if spec.Docker == "" {
		spec.Docker = remenv.AnswerAccount
	}
	if repo, _, err := remEnvWorktreeDirs(h, macDirOf(a.State, w.ID), w.Branch); err == nil {
		spec.RepoDir = repo
	}
	spec.Git, spec.NoNetwork, _, _ = remEnvSandbox(sp.Sandbox, h, spec.Docker)
	spec.Network = remEnvNetRule(sp.Sandbox)
	pkgs := remEnvPackages(sp.Sandbox.Packages)
	if len(pkgs) > 0 {
		spec.Image = image.PackagesTag(image.Tag(), pkgs)
	}
	settings := settingsSnapshot(a.State.Sandboxing)
	detail := func(text string) {
		a.post(func() {
			a.lang.mu.Lock()
			if s.state == "starting" {
				s.detail = text
			}
			a.lang.mu.Unlock()
		})
	}
	open := func(ctx context.Context, hs lsp.Handlers) (*lsp.Client, error) {
		api, hello, release, err := a.remEnvAPIFresh(ctx, h)
		if err != nil {
			return nil, err
		}
		defer release()
		if !slices.Contains(hello.Capabilities, remenvapi.StreamProgram) {
			return nil, errRemEnvLangOld
		}
		if err := remEnvNetHeld(spec.Network, hello.Revision, h); err != nil {
			return nil, err
		}
		progress := func(p remenv.Progress) { detail(remenv.Line(p.Text, remenv.MaxDetail)) }
		if err := api.PrepareImage(ctx, image.Tag(), image.Dockerfile(), spec.Docker, progress); err != nil {
			return nil, err
		}
		if len(pkgs) > 0 {
			if err := api.PrepareImage(ctx, spec.Image, image.PackagesDockerfile(image.Tag(), pkgs), spec.Docker, progress); err != nil {
				return nil, err
			}
		}
		w := detailWriter(detail)
		if spec.ToolsLock, spec.Tools, err = a.remEnvSpaceTools(ctx, api, h, sp, settings, spec.Image, spec.Docker, w, false); err != nil {
			return nil, err
		}
		detail("")
		stderr := &lsp.LineWriter{Line: hs.Stderr}
		conn, err := link.AttachProgram(ctx, h.Name, h.Target, h.Revision, spec, stderr)
		if err != nil {
			stderr.Flush()
			return nil, err
		}
		return lsp.StartConn(ctx, remEnvProgramConn{ReadWriteCloser: conn, program: remEnvLangProgram(spec.Server), stderr: stderr}, hs), nil
	}
	return root, open, true
}

func remEnvLangProgram(server string) string {
	if argv := remenv.LangServers[server]; len(argv) > 0 {
		return path.Base(argv[0])
	}
	return server
}

type remEnvProgramConn struct {
	io.ReadWriteCloser
	program string
	stderr  *lsp.LineWriter
}

func (c remEnvProgramConn) Read(b []byte) (int, error) {
	n, err := c.ReadWriteCloser.Read(b)
	if err != nil {
		c.stderr.Flush()
	}
	return n, remEnvProgramEnd(c.program, err)
}

func remEnvProgramEnd(program string, err error) error {
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, remenv.ErrNoProgram) {
		return err
	}
	line, ok := strings.CutPrefix(err.Error(), program+" stopped: ")
	if !ok {
		return err
	}
	return &lsp.Stopped{Program: program, Err: err, Output: line}
}

func langEnd(e error) error {
	var stopped *lsp.Stopped
	if errors.As(e, &stopped) {
		return stopped
	}
	return e
}

type detailWriter func(string)

func (d detailWriter) Write(p []byte) (int, error) {
	if line := strings.TrimSpace(strings.TrimRight(string(p), "\r\n")); line != "" {
		d(line)
	}
	return len(p), nil
}

func (a *App) locationsOf(s *langSession, locs []lsp.Location) []lang.Location {
	out, _ := a.locationsOfFrom(s, locs)
	return out
}

func (a *App) locationsOfFrom(s *langSession, locs []lsp.Location) ([]lang.Location, []int) {
	if s == nil || s.remEnv == "" {
		a.noteClassFiles(s, locs)
		return a.locationsFrom(locs)
	}
	a.lang.mu.Lock()
	var roots []string
	for _, dir := range s.folders {
		roots = append(roots, path.Clean(dir))
	}
	a.lang.mu.Unlock()
	prefix := remenv.RemEnvPrefix(string(s.remEnv))
	var kept []lsp.Location
	var keptFrom []int
	for i, l := range locs {
		p := lsp.Path(l.URI)
		if !path.IsAbs(p) {
			continue
		}
		p = path.Clean(p)
		inside := false
		for _, r := range roots {
			if p == r || strings.HasPrefix(p, r+"/") {
				inside = true
				break
			}
		}
		if !inside {
			continue
		}
		l.URI = lsp.URI(prefix + p)
		kept = append(kept, l)
		keptFrom = append(keptFrom, i)
	}
	out, from := a.locationsFrom(kept)
	for i, k := range from {
		from[i] = keptFrom[k]
	}
	return out, from
}

func outsideOnRemEnv(s *langSession, kind lang.Kind, locs []lsp.Location, out []lang.Location) []lang.Location {
	if s == nil || s.remEnv == "" || kind == lang.References || len(locs) == 0 || len(out) > 0 {
		return out
	}
	return []lang.Location{{OutsideOn: string(s.remEnv), OutsideIn: libraryOf(locs[0].URI)}}
}

const remEnvLangAgain = 30 * time.Second

func (a *App) remEnvLangAgainLocked(s *langSession) bool {
	if s.remEnv == "" || len(s.docs) == 0 || (!s.again.IsZero() && a.now().Sub(s.again) < remEnvLangAgain) {
		return false
	}
	s.again = a.now()
	s.state, s.detail = "stopped", ""
	return true
}

func (a *App) stopRemEnvLang(remEnv core.ID) {
	a.lang.mu.Lock()
	var on []*langSession
	for _, s := range a.lang.sessions {
		if s.remEnv == remEnv {
			on = append(on, s)
		}
	}
	a.lang.mu.Unlock()
	for _, s := range on {
		a.stopLangSession(s, "stopped")
	}
}

func remEnvLangWord(remEnv core.ID, s string) string {
	if remEnv == "" {
		return s
	}
	return remenv.Line(s, remenv.MaxDetail)
}

func remEnvLangFailed(remEnv core.ID, err error) string {
	if remEnv == "" {
		return err.Error()
	}
	var failed *remenv.Failed
	var stopped *lsp.Stopped
	if errors.As(err, &failed) || errors.As(err, &stopped) {
		return remenv.Line(err.Error(), remenv.MaxDetail)
	}
	return remenv.Line(said.Of(err), remenv.MaxDetail)
}

func (a *App) serverWordsLocked(s *langSession, words string) string {
	if s.remEnv == "" || words == "" {
		return words
	}
	where := "in its remote environment"
	if h, _ := a.State.RemEnv(s.remEnv); h.Name != "" {
		where = "on " + h.Name
	}
	return s.adapter.Name() + " " + where + ": " + remenv.Line(words, remenv.MaxDetail)
}
