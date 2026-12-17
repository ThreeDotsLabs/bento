package app

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/linkpick"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) openLink(ev core.OpenLinkRequested) {
	if a.signInLinkInSandbox(ev) {
		return
	}
	if a.OpenTarget == nil {
		return
	}
	if ev.Kind == core.LinkImage {
		a.openTokenImage(ev.PaneID, ev.Target, ev.System)
		return
	}
	a.afterReads(func(l *pathLook) { a.openLinkBy(l, ev) })
}

func (a *App) openLinkBy(l *pathLook, ev core.OpenLinkRequested) {
	if ev.System {
		file, isFile := a.linkedFile(l, ev)
		if l.reading() {
			return
		}
		if isFile {
			a.openInSystemNoted(l, ev, file)
			return
		}
	}
	var target string
	var ok bool
	switch ev.Kind {
	case core.LinkURL:
		if file, isFile := fileURLPath(ev.Target); isFile {
			a.openFileNoted(l, ev, file, "")
			return
		}
		target, ok = ev.Target, true
	case core.LinkPath:
		found := a.linkTargetsBy(l, ev.PaneID, ev.Target)
		if l.reading() {
			return
		}
		if n := len(found.Targets); n != 1 {
			a.noteOpen(ev, "opened nothing: "+strconv.Itoa(n)+" files found", ev.Target)
			return
		}
		a.openFileNoted(l, ev, found.Targets[0].Full, found.Text)
		return
	case core.LinkRemEnv:
		if file, isFile := a.linkFile(l, ev.PaneID, ev.Target); isFile {
			a.openFileNoted(l, ev, file, ev.Target)
			return
		}
		target, ok = term.HostURL(ev.Target), true
	case core.LinkOSC8:
		if file, isFile := fileURLPath(ev.Target); isFile && a.openInEditor(l, ev.PaneID, file, "") {
			if !l.reading() {
				a.noteOpen(ev, "opened in the editor", file)
			}
			return
		}
		target, ok = osc8TargetBy(ev.Target, l.safeFile)
	}
	switch {
	case l.reading():
	case !ok:
		a.noteOpen(ev, "refused", ev.Target)
	default:
		a.openTargetNoted(ev, target)
	}
}

func (a *App) openFileNoted(l *pathLook, ev core.OpenLinkRequested, file, text string) {
	if a.openInEditor(l, ev.PaneID, file, text) {
		if !l.reading() {
			a.noteOpen(ev, "opened in the editor", file)
		}
		return
	}
	a.openInSystemNoted(l, ev, file)
}

func (a *App) openInSystemNoted(l *pathLook, ev core.OpenLinkRequested, full string) {
	a.openInSystem(l, full, func(step string) { a.noteOpen(ev, step, full) })
}

func (a *App) linkedFile(l *pathLook, ev core.OpenLinkRequested) (string, bool) {
	switch ev.Kind {
	case core.LinkURL, core.LinkOSC8:
		if strings.ContainsFunc(ev.Target, unsafeRune) {
			return "", false
		}
		return fileURLPath(ev.Target)
	case core.LinkPath:
		found := a.linkTargetsBy(l, ev.PaneID, ev.Target)
		if len(found.Targets) != 1 {
			return "", false
		}
		return found.Targets[0].Full, true
	case core.LinkRemEnv:
		return a.linkFile(l, ev.PaneID, ev.Target)
	}
	return "", false
}

func (a *App) openInSystem(l *pathLook, full string, said func(step string)) {
	real, safe := l.safeFile(full)
	there := l.fact(full).exists
	if l.reading() {
		return
	}
	if safe {
		a.openBehind(real, said)
		return
	}
	if there && a.ShowInFinder != nil {
		show := a.ShowInFinder
		a.background(func() { show(full) })
		said("shown in Finder")
		return
	}
	said("opened nothing: no such file")
}

const sentenceEnd = ".!?;"

func (a *App) linkFile(l *pathLook, paneID core.ID, text string) (string, bool) {
	if target, ok := l.resolve(text, a.linkDir(paneID)); ok {
		return target, true
	}
	return a.findInWorktree(paneID, text)
}

func (a *App) LinkTargets(paneID core.ID, text string) core.LinkTargets {
	return a.linkTargetsBy(a.frameLook(), paneID, text)
}

func (a *App) FileTargets(wt core.ID, text string) core.LinkTargets {
	out := core.LinkTargets{Text: text}
	root, ok := a.worktreeDir(wt)
	if !ok {
		return out
	}
	rel := strings.TrimPrefix(lineSuffix.ReplaceAllString(text, ""), "./")
	for _, m := range a.linkIndex(wt).Find(rel) {
		if !m.EndsWith(rel) {
			return out
		}
		out.Targets = append(out.Targets, core.LinkTarget{Full: filepath.Join(root, filepath.FromSlash(m.Path)), WorktreeID: wt, Path: m.Path, Dir: m.Dir})
	}
	if len(out.Targets) == 0 {
		return out
	}
	out.Whole = true
	if m := lineSuffix.FindStringSubmatch(text); m != nil {
		out.Line, _ = strconv.Atoi(m[1])
		if m[2] != "" {
			col, _ := strconv.Atoi(m[2])
			out.Col = max(col-1, 0)
		}
	}
	return out
}

func (a *App) linkTargetsBy(l *pathLook, paneID core.ID, text string) core.LinkTargets {
	spellings := []string{text}
	if cut := strings.TrimRight(text, sentenceEnd); cut != "" && cut != text {
		spellings = append(spellings, cut)
	}
	for _, t := range spellings {
		if targets, whole := a.linkTargets(l, paneID, t); len(targets) > 0 {
			out := core.LinkTargets{Text: t, Targets: targets, Whole: whole, Pending: l.pending}
			if m := lineSuffix.FindStringSubmatch(t); m != nil {
				out.Line, _ = strconv.Atoi(m[1])
				if m[2] != "" {
					col, _ := strconv.Atoi(m[2])
					out.Col = max(col-1, 0)
				}
			}
			return out
		}
	}
	return core.LinkTargets{Text: spellings[len(spellings)-1], Pending: l.pending}
}

func (a *App) linkTargets(l *pathLook, paneID core.ID, text string) (out []core.LinkTarget, whole bool) {
	rel := lineSuffix.ReplaceAllString(text, "")
	bare := !strings.ContainsAny(text, "/~$")
	if bare && !linkpick.Name(rel) {
		return nil, false
	}
	dir := a.linkDir(paneID)
	if full, ok := l.resolve(text, dir); ok {
		isDir := l.fact(full).dir
		switch {
		case !bare:
			return []core.LinkTarget{a.linkTarget(l, full, isDir)}, true
		case !isDir:
			out = append(out, a.linkTarget(l, full, false))
		}
	}
	_, wt, _, ok := a.State.Pane(paneID)
	if !ok {
		return out, len(out) > 0
	}
	root := expandPath(a.Files, wt.Path)
	whole = len(out) > 0
	for _, m := range a.linkIndex(wt.ID).Find(rel) {
		whole = whole || m.EndsWith(rel)
		full := filepath.Join(root, filepath.FromSlash(m.Path))
		if len(out) > 0 && l.sameFile(out[0].Full, full) {
			continue
		}
		out = append(out, core.LinkTarget{Full: full, WorktreeID: wt.ID, Path: m.Path, Dir: m.Dir})
	}
	a.rankLinkTargets(l, wt, dir, out)
	return out, whole
}

func (a *App) linkTarget(l *pathLook, full string, dir bool) core.LinkTarget {
	t := core.LinkTarget{Full: full, Dir: dir}
	if wt, rel, ok := a.worktreeOfFile(l, full); ok {
		t.WorktreeID, t.Path = wt.ID, rel
	}
	return t
}

func (l *pathLook) sameFile(x, y string) bool {
	if x == y {
		return true
	}
	fx, fy := l.fact(x), l.fact(y)
	return fx.exists && fy.exists && fx.real == fy.real
}

const linkIndexInline = 4096

func (a *App) linkIndex(wt core.ID) *linkpick.Index {
	paths, version, ok := a.FileList(wt)
	if !ok {
		return linkpick.NewIndex(nil)
	}
	return a.linkIndexOf(wt, paths, version)
}

func (a *App) linkIndexOf(wt core.ID, paths []string, version uint64) *linkpick.Index {
	c, have := a.linkIndexes[wt]
	if have && c.ready && c.version == version {
		return c.index
	}
	if a.linkIndexes == nil {
		a.linkIndexes = map[core.ID]linkIndexAt{}
	}
	if len(paths) <= linkIndexInline {
		c = linkIndexAt{version: version, index: linkpick.NewIndex(paths), ready: true}
		a.linkIndexes[wt] = c
		return c.index
	}
	if !have {
		c.index = linkpick.NewIndex(nil)
	}
	if !c.building || c.buildingVersion != version {
		c.building, c.buildingVersion = true, version
		a.background(func() {
			ix := linkpick.NewIndex(paths)
			a.post(func() {
				if now := a.linkIndexes[wt]; now.building && now.buildingVersion == version {
					a.linkIndexes[wt] = linkIndexAt{version: version, index: ix, ready: true}
				}
			})
		})
	}
	a.linkIndexes[wt] = c
	return c.index
}

type linkIndexAt struct {
	version         uint64
	index           *linkpick.Index
	ready           bool
	building        bool
	buildingVersion uint64
}

func (a *App) rankLinkTargets(l *pathLook, wt core.Worktree, paneDir string, targets []core.LinkTarget) {
	if len(targets) < 2 {
		return
	}
	var changed []string
	if ch, ok := a.Changes(wt.ID); ok {
		for _, f := range ch.Files {
			changed = append(changed, f.Path)
		}
	}
	open := map[string]bool{}
	for _, t := range a.State.EditorTabs(wt.ID) {
		open[t.Active().Path] = true
	}
	here := ""
	if w, rel, ok := a.worktreeOfFile(l, paneDir); ok && w.ID == wt.ID {
		here = rel
	}
	away := make([]int, len(targets))
	for i := range targets {
		t := &targets[i]
		if t.WorktreeID != wt.ID {
			continue
		}
		at := path.Dir(t.Path)
		if t.Dir {
			at = t.Path
			for _, c := range changed {
				if strings.HasPrefix(c, t.Path+"/") {
					t.Changed = true
					break
				}
			}
		} else {
			t.Changed, t.Open = slices.Contains(changed, t.Path), open[t.Path]
		}
		away[i] = dirDistance(here, at)
	}
	order := make([]int, len(targets))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(x, y int) bool {
		p, q := targets[order[x]], targets[order[y]]
		switch {
		case p.Changed != q.Changed:
			return p.Changed
		case p.Open != q.Open:
			return p.Open
		case away[order[x]] != away[order[y]]:
			return away[order[x]] < away[order[y]]
		}
		return p.Full < q.Full
	})
	sorted := make([]core.LinkTarget, len(targets))
	for i, k := range order {
		sorted[i] = targets[k]
	}
	copy(targets, sorted)
}

func dirDistance(x, y string) int {
	split := func(d string) []string {
		if d == "" || d == "." {
			return nil
		}
		return strings.Split(d, "/")
	}
	xs, ys := split(x), split(y)
	shared := 0
	for shared < len(xs) && shared < len(ys) && xs[shared] == ys[shared] {
		shared++
	}
	return len(xs) + len(ys) - 2*shared
}

func (a *App) worktreeOfFile(l *pathLook, full string) (core.Worktree, string, bool) {
	full = l.fact(full).real
	var best core.Worktree
	bestRoot := ""
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			root := filepath.Clean(expandPath(a.Files, wt.Path))
			if _, _, onRemEnv := remEnvSplit(root); !onRemEnv && a.State.WorktreePlace(*wt).FoldersOnThisMac() {
				root = l.fact(root).real
			}
			if (full == root || strings.HasPrefix(full, root+string(filepath.Separator))) && len(root) > len(bestRoot) {
				best, bestRoot = *wt, root
			}
		}
	}
	if bestRoot == "" {
		return core.Worktree{}, "", false
	}
	return best, filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(full, bestRoot), string(filepath.Separator))), true
}

func (a *App) openInEditor(l *pathLook, paneID core.ID, full, text string) bool {
	f := l.fact(full)
	best, rel, inWorktree := a.worktreeOfFile(l, full)
	if l.reading() {
		return true
	}
	if !f.exists || f.dir {
		return false
	}
	if core.RunsWhenOpened(full) {
		return false
	}
	line, col := 0, 0
	if m := lineSuffix.FindStringSubmatch(text); m != nil {
		line, _ = strconv.Atoi(m[1])
		if m[2] != "" {
			col, _ = strconv.Atoi(m[2])
			col = max(col-1, 0)
		}
	}
	if inWorktree {
		a.apply(a.now(), core.OpenFile{WorktreeID: best.ID, Path: rel, Line: line, Col: col})
		return true
	}
	_, wt, _, ok := a.State.Pane(paneID)
	if !ok && a.State.InTerminalWindow(paneID) {
		wt, ok = a.State.ActiveWorktree()
	}
	if !ok {
		return false
	}
	a.apply(a.now(), core.OpenFile{WorktreeID: wt.ID, Path: full, Line: line, Col: col, Scratch: true, Pin: true})
	return true
}

func (a *App) linkDir(paneID core.ID) string {
	if s, ok := a.sessions.lookup(paneID); ok && s.term != nil {
		if dir, ok := s.dir(); ok {
			return dir
		}
	}
	_, wt, pane, ok := a.State.Pane(paneID)
	if !ok {
		if p, in := a.anyPane(paneID); in && a.State.InTerminalWindow(paneID) {
			if p.Cwd != "" {
				return p.Cwd
			}
			return a.homeFolder()
		}
		return ""
	}
	if pane.Cwd != "" {
		return pane.Cwd
	}
	return expandPath(a.Files, wt.Path)
}

func (a *App) findInWorktree(paneID core.ID, text string) (string, bool) {
	rel := lineSuffix.ReplaceAllString(text, "")
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, ".") || strings.ContainsAny(rel, "~$") {
		return "", false
	}
	_, wt, _, ok := a.State.Pane(paneID)
	if !ok {
		return "", false
	}
	paths, _, ok := a.FileList(wt.ID)
	if !ok {
		return "", false
	}
	found := ""
	for _, p := range paths {
		if p != rel && !strings.HasSuffix(p, "/"+rel) {
			continue
		}
		if found != "" {
			return "", false
		}
		found = p
	}
	if found == "" {
		return "", false
	}
	return filepath.Join(expandPath(a.Files, wt.Path), filepath.FromSlash(found)), true
}

var lineSuffix = regexp.MustCompile(`:(\d+)(?::(\d+)|-\d+)?$`)

func resolveLinkPath(fsys files.FS, text, dir string) (string, bool) {
	return resolveLinkPathBy(fsys, text, dir, func(p string) bool {
		_, err := fsys.Stat(p)
		return err == nil
	})
}

func (l *pathLook) resolve(text, dir string) (string, bool) {
	return resolveLinkPathBy(l.a.Files, text, dir, func(p string) bool { return l.fact(p).exists })
}

func resolveLinkPathBy(fsys files.FS, text, dir string, exists func(string) bool) (string, bool) {
	p := os.Expand(text, func(name string) string {
		if name == "PWD" {
			return dir
		}
		return fsys.Getenv(name)
	})
	if p == "~" || strings.HasPrefix(p, "~/") {
		p = expandPath(fsys, p)
	}
	if !filepath.IsAbs(p) {
		if dir == "" {
			return "", false
		}
		p = filepath.Join(dir, p)
	}
	p = filepath.Clean(p)
	if exists(p) {
		return p, true
	}
	if q := lineSuffix.ReplaceAllString(p, ""); q != p && exists(q) {
		return q, true
	}
	return "", false
}

func osc8Target(fsys files.FS, s string) (string, bool) {
	return osc8TargetBy(s, func(p string) (string, bool) { return safeFile(fsys, p) })
}

func osc8TargetBy(s string, safe func(string) (string, bool)) (string, bool) {
	if s == "" || strings.ContainsFunc(s, unsafeRune) {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return "", false
		}
		return s, true
	case "mailto":
		if u.Opaque == "" && u.Path == "" {
			return "", false
		}
		return s, true
	case "file":
		p, ok := fileURLPath(s)
		if !ok {
			return "", false
		}
		return safe(p)
	}
	return "", false
}

func fileURLPath(s string) (string, bool) {
	u, err := url.Parse(s)
	if err != nil || !strings.EqualFold(u.Scheme, "file") || u.Path == "" {
		return "", false
	}
	if u.RawQuery != "" || u.Fragment != "" || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) {
		return "", false
	}
	return u.Path, true
}

func safeFile(fsys files.FS, p string) (string, bool) {
	if p == "" {
		return "", false
	}
	real, err := fsys.EvalSymlinks(p)
	if err != nil {
		return "", false
	}
	st, err := fsys.Stat(real)
	if err != nil {
		return "", false
	}
	if core.RunsWhenOpened(real) {
		return "", false
	}
	switch {
	case st.IsDir():
		return real, true
	case st.Mode().IsRegular() && st.Mode().Perm()&0o111 == 0:
		return real, true
	}
	return "", false
}

func (l *pathLook) safeFile(p string) (string, bool) {
	if p == "" {
		return "", false
	}
	f := l.fact(p)
	if !f.exists || core.RunsWhenOpened(f.real) {
		return "", false
	}
	switch {
	case f.dir:
		return f.real, true
	case f.mode.IsRegular() && f.mode.Perm()&0o111 == 0:
		return f.real, true
	}
	return "", false
}

func unsafeRune(r rune) bool {
	switch {
	case r <= 0x1f, r >= 0x7f && r <= 0x9f:
		return true
	case r == 0x061c, r >= 0x200b && r <= 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
		return true
	case r == 0x2028, r == 0x2029, r == 0x2060, r == 0xfeff:
		return true
	}
	return unicode.Is(unicode.Cf, r)
}

func (a *App) signInLinkInSandbox(ev core.OpenLinkRequested) bool {
	if ev.PaneID == "" || ev.Kind != core.LinkURL && ev.Kind != core.LinkOSC8 {
		return false
	}
	page, err := mcp.BrowserSignIn(ev.Target)
	if err != nil {
		return false
	}
	if _, ok := a.forwardSandboxOf(ev.PaneID); !ok {
		return false
	}
	now := a.now()
	a.apply(now, core.AskBrowserOpen{Caller: ev.PaneID, URL: page.URL, Host: page.Host, Port: page.Port, At: now})
	return true
}
