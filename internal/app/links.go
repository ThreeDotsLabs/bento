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
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) openLink(ev core.OpenLinkRequested) {
	if a.OpenTarget == nil {
		return
	}
	if ev.System {
		if file, isFile := a.linkedFile(ev); isFile {
			a.openInSystem(file)
			return
		}
	}
	var target string
	var ok bool
	switch ev.Kind {
	case core.LinkURL:
		if file, isFile := fileURLPath(ev.Target); isFile {
			if !a.openInEditor(ev.PaneID, file, "") {
				a.openInSystem(file)
			}
			return
		}
		target, ok = ev.Target, true
	case core.LinkPath:
		found := a.linkTargetsBy(a.patientLook(), ev.PaneID, ev.Target)
		if len(found.Targets) != 1 {
			return
		}
		if full := found.Targets[0].Full; !a.openInEditor(ev.PaneID, full, found.Text) {
			a.openInSystem(full)
		}
		return
	case core.LinkHost:
		if file, isFile := a.linkFile(ev.PaneID, ev.Target); isFile {
			if !a.openInEditor(ev.PaneID, file, ev.Target) {
				a.openInSystem(file)
			}
			return
		}
		target, ok = term.HostURL(ev.Target), true
	case core.LinkOSC8:
		if file, isFile := fileURLPath(ev.Target); isFile && a.openInEditor(ev.PaneID, file, "") {
			return
		}
		target, ok = osc8Target(a.Files, ev.Target)
	}
	if ok {
		_ = a.OpenTarget(target)
	}
}

func (a *App) linkedFile(ev core.OpenLinkRequested) (string, bool) {
	switch ev.Kind {
	case core.LinkURL, core.LinkOSC8:
		if strings.ContainsFunc(ev.Target, unsafeRune) {
			return "", false
		}
		return fileURLPath(ev.Target)
	case core.LinkPath:
		found := a.linkTargetsBy(a.patientLook(), ev.PaneID, ev.Target)
		if len(found.Targets) != 1 {
			return "", false
		}
		return found.Targets[0].Full, true
	case core.LinkHost:
		return a.linkFile(ev.PaneID, ev.Target)
	}
	return "", false
}

func (a *App) openInSystem(full string) {
	if real, ok := safeFile(a.Files, full); ok {
		_ = a.OpenTarget(real)
		return
	}
	if _, err := a.Files.Stat(full); err == nil && a.ShowInFinder != nil {
		a.ShowInFinder(full)
	}
}

const sentenceEnd = ".!?;"

func (a *App) linkFile(paneID core.ID, text string) (string, bool) {
	if target, ok := a.patientLook().resolve(text, a.linkDir(paneID)); ok {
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
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			root := l.fact(filepath.Clean(expandPath(a.Files, wt.Path))).real
			if (full == root || strings.HasPrefix(full, root+string(filepath.Separator))) && len(root) > len(bestRoot) {
				best, bestRoot = wt, root
			}
		}
	}
	if bestRoot == "" {
		return core.Worktree{}, "", false
	}
	return best, filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(full, bestRoot), string(filepath.Separator))), true
}

func (a *App) openInEditor(paneID core.ID, full, text string) bool {
	st, err := a.Files.Stat(full)
	if err != nil || st.IsDir() {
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
	if best, rel, ok := a.worktreeOfFile(a.patientLook(), full); ok {
		a.apply(a.now(), core.OpenFile{WorktreeID: best.ID, Path: rel, Line: line, Col: col})
		return true
	}
	_, wt, _, ok := a.State.Pane(paneID)
	if !ok {
		return false
	}
	a.apply(a.now(), core.OpenFile{WorktreeID: wt.ID, Path: full, Line: line, Col: col, Scratch: true, Pin: true})
	return true
}

func (a *App) linkDir(paneID core.ID) string {
	if s, ok := a.sessions[paneID]; ok && s.term != nil {
		if dir, ok := s.term.Cwd(); ok {
			return dir
		}
	}
	_, wt, pane, ok := a.State.Pane(paneID)
	if !ok {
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
		return safeFile(fsys, p)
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
