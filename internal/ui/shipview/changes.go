package shipview

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"path"
	"slices"
	"sort"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type changesLoader interface {
	ChangesLoading(worktreeID core.ID) bool
}

func (u *ShipView) changesLoading(wt core.ID) bool {
	l, ok := u.Changes().(changesLoader)
	return ok && l.ChangesLoading(wt)
}

type changeRowKind int

const (
	rowGroup changeRowKind = iota
	rowDir
	RowFile
	rowMore
)

type changeGroup int

const (
	groupChanges changeGroup = iota
	groupStaged
	groupUnstaged
	groupUnversioned
	groupLeftOut
)

func (g changeGroup) title() string {
	switch g {
	case groupStaged:
		return "Staged Changes"
	case groupUnstaged:
		return "Unstaged Changes"
	case groupUnversioned:
		return "Unversioned Files"
	case groupLeftOut:
		return "Left out"
	}
	return "Changes"
}

func groupOf(wt core.Worktree, f gitdiff.File, staged bool) changeGroup {
	switch {
	case staged && f.Kind == gitdiff.Untracked:
		return groupUnversioned
	case staged && f.Staged:
		return groupStaged
	case staged:
		return groupUnstaged
	case review.LeftOut(wt.Changes, f) != "":
		return groupLeftOut
	}
	return groupChanges
}

type changeRow struct {
	Id           string
	Kind         changeRowKind
	group        changeGroup
	depth        int
	label        string
	Path         string
	File         gitdiff.File
	Files        []gitdiff.File
	ticked       bool
	partial      bool
	folded       bool
	added        int
	deleted      int
	score        review.Score
	hasScore     bool
	mark         core.MarkState
	tier         bool
	noReview     bool
	reason       review.Rule
	madeOf       string
	copiesOf     string
	copyRow      bool
	flat         bool
	dim          bool
	autoReviewed bool
	tag          string
	tagAccent    bool
	openKey      string
	icon         *widget.Icon
	count        string
	hiddenUnder  int
}

type shipRowInfo struct {
	noTick, noMarks, warn  bool
	commit, seg, note, who string
	tip, short             string
	lead                   int
}

func (v *CommitView) shipOf(r *changeRow) shipRowInfo {
	if v.Ship == nil || v.Ship.info == nil {
		return shipRowInfo{}
	}
	if in := v.Ship.info[r.Id]; in != nil {
		return *in
	}
	return shipRowInfo{}
}

func (v *CommitView) shipSet(r *changeRow) *shipRowInfo {
	t := v.Ship
	if t.info == nil {
		t.info = map[string]*shipRowInfo{}
	}
	in := t.info[r.Id]
	if in == nil {
		in = &shipRowInfo{}
		t.info[r.Id] = in
	}
	return in
}

type changeRowState struct {
	links  hoverLinks
	click  widget.Clickable
	tick   widget.Clickable
	fold   widget.Clickable
	eye    widget.Clickable
	dirEye widget.Clickable
	cursor bool
	menu   menus.Menu
	tip    kit.Tooltip
	keyTip kit.Tooltip
	seen   int
}

type CommitView struct {
	List   widget.List
	Rows   []changeRow
	States map[string]*changeRowState
	Frame  int
	folded map[core.ID]map[string]bool

	tools                    FileTools
	stepTools                map[string]*FileTools
	reveal                   string
	locating                 string
	Insights                 review.Insights
	hasInsight               bool
	amend                    widget.Bool
	history                  widget.Clickable
	historyMenu              menus.Menu
	Message                  widget.Editor
	commit, commitPush, push kit.ActionClick
	Run                      commitRunView
	formFold                 widget.Clickable
	emptyMenu                menus.Menu
	messageWT                core.ID
	messageText              string
	amendWT                  core.ID
	amendValue               bool
	Sel                      uiview.TreeSelection
	FocusMessage             bool
	guard                    uiview.HideGuard
	byImp                    bool
	inPlace                  bool
	plan                     uiview.FoldPlan
	files                    map[string]gitdiff.File
	buf                      commitBuild
	filter                   *uiview.TreeFilter
	shown, total             int
	hiddenKind               map[string]uiview.HideKind
	under                    uiview.HiddenUnder
	hidden, hiddenMatch      uiview.HiddenFiles
	hideOf                   uiview.HiddenFiles
	hiddenTicked             int
	search                   widget.Clickable
	Ship                     *ShipTree
	gid                      string
	foldsGen, shipGen        int
}

func (v *CommitView) state(id string) *changeRowState {
	if v.States == nil {
		v.States = map[string]*changeRowState{}
	}
	st, ok := v.States[id]
	if !ok {
		st = &changeRowState{}
		v.States[id] = st
	}
	st.seen = v.Frame
	return st
}

func (v *CommitView) isFolded(wt core.ID, dir string) bool {
	return v.folded[wt][dir] && !v.filter.Active()
}

func (v *CommitView) opened(wt core.ID, key string) bool {
	return v.folded[wt][key] || v.filter.Active()
}

func (u *ShipView) CommitFilter(wt core.ID) *uiview.TreeFilter {
	return u.TreeFilterFor("commit:" + string(wt))
}

func (v *CommitView) setFolded(wt core.ID, dir string, folded bool) {
	v.foldsGen++
	if v.folded == nil {
		v.folded = map[core.ID]map[string]bool{}
	}
	if v.folded[wt] == nil {
		v.folded[wt] = map[string]bool{}
	}
	if folded {
		v.folded[wt][dir] = true
	} else {
		delete(v.folded[wt], dir)
	}
}

func (v *CommitView) foldRow(wt core.ID, r changeRow, fold bool) {
	switch {
	case r.Kind == rowMore:
		if !fold {
			v.setFolded(wt, "all:"+r.copiesOf, true)
		}
	case r.openKey != "":
		v.setFolded(wt, r.openKey, !fold)
		if !fold && strings.HasPrefix(r.Id, "hidden") {
			v.reveal = r.Id
		}
		if strings.HasPrefix(r.Id, "ship:noreview:in:") {
			v.reveal = "ship:noreview"
		}
	default:
		v.setFolded(wt, r.Id, fold)
	}
}

func (v *CommitView) byImportance(u *ShipView, n int) bool {
	switch u.State().Settings.ChangesSort {
	case core.ChangesByPath:
		return false
	case core.ChangesByImportance:
		return true
	}
	return u.State().Settings.Review.GroupsByImportance(n)
}

func (v *CommitView) markOf(u *ShipView, wt core.Worktree, p string) core.MarkState {
	return uiview.EffectiveMark(wt.Review.Mark(p, v.Insights.Hashes[p]), v.Insights.Scores[p], u.State().Settings.Review)
}

type commitBuild struct {
	rows, body []changeRow
	paths      []string
	groups     [groupLeftOut + 1][]gitdiff.File
	files      []gitdiff.File
	tierPaths  []string
	tierPoints []int
}

func (b *commitBuild) cut(n int) []gitdiff.File {
	b.files = slices.Grow(b.files, n)
	at := len(b.files)
	b.files = b.files[:at+n]
	return b.files[at : at : at+n]
}

func (v *CommitView) buildRows(u *ShipView, wt core.Worktree, ch gitdiff.Changes) []changeRow {
	staged := u.State().Settings.ChangesStaged
	v.Insights, v.hasInsight = review.Insights{}, false
	if u.Changes() != nil {
		v.Insights, v.hasInsight = u.Changes().Insights(wt.ID)
	}
	v.byImp = v.byImportance(u, len(ch.Files))
	v.filter = u.CommitFilter(wt.ID)
	v.inPlace = !v.byImp || u.State().Settings.Review.KeepInPlace || v.filter.Active()
	v.shown, v.total, v.hiddenTicked = 0, 0, 0
	v.hidden, v.hiddenMatch, v.hideOf = uiview.HiddenFiles{}, uiview.HiddenFiles{}, uiview.HiddenFiles{}
	if v.hiddenKind == nil {
		v.hiddenKind, v.under = map[string]uiview.HideKind{}, uiview.HiddenUnder{}
	}
	clear(v.hiddenKind)
	clear(v.under)
	if v.files == nil {
		v.files = make(map[string]gitdiff.File, len(ch.Files))
	}
	clear(v.files)
	paths := v.buf.paths[:0]
	for _, f := range ch.Files {
		v.files[f.Path] = f
		paths = append(paths, f.Path)
	}
	v.buf.paths, v.buf.files = paths, v.buf.files[:0]
	v.plan = uiview.PlanFolds(paths, v.Insights.Scores)
	hide := u.State().Settings.ChangesHide()
	v.guard.Begin()
	groups := &v.buf.groups
	for g := range groups {
		groups[g] = groups[g][:0]
	}
	for _, f := range ch.Files {
		if !staged && review.LeftOut(wt.Changes, f) != "" {
			v.total++
			if v.filter.Match(f.Path) {
				v.shown++
				groups[groupLeftOut] = append(groups[groupLeftOut], f)
			}
			continue
		}
		mark, sc := wt.Review.Mark(f.Path, v.Insights.Hashes[f.Path]), v.Insights.Scores[f.Path]
		v.hideOf.Add(uiview.KindOf(mark, false, sc))
		if k := uiview.HiddenAs(hide, mark, false, sc, 0); k != uiview.HideNone {
			v.guard.Hid(f.Path)
			v.hiddenKind[f.Path] = k
			v.under.Add(f.Path)
			v.hidden.Add(k)
			if review.Ticked(wt.Changes, f) {
				v.hiddenTicked++
			}
			if v.filter.Active() && v.filter.Match(f.Path) {
				v.hiddenMatch.Add(k)
			}
			continue
		}
		v.total++
		if !v.filter.Match(f.Path) {
			continue
		}
		v.shown++
		if !v.inPlace && v.plan.Out[f.Path] {
			continue
		}
		switch {
		case !staged:
			groups[groupChanges] = append(groups[groupChanges], f)
		case f.Kind == gitdiff.Untracked:
			groups[groupUnversioned] = append(groups[groupUnversioned], f)
		default:
			if f.Staged {
				groups[groupStaged] = append(groups[groupStaged], f)
			}
			if f.Unstaged {
				groups[groupUnstaged] = append(groups[groupUnstaged], f)
			}
		}
	}
	order := []changeGroup{groupChanges, groupLeftOut}
	if staged {
		order = []changeGroup{groupStaged, groupUnstaged, groupUnversioned}
	}
	rows := v.buf.rows[:0]
	for _, g := range order {
		files := groups[g]
		main := g == groupChanges || g == groupUnstaged
		noReview := v.noReviewFiles()
		if len(files) == 0 && g != groupChanges && g != groupStaged && !(main && len(noReview) > 0) {
			continue
		}
		head := changeRow{Id: "group:" + g.title(), Kind: rowGroup, group: g, label: g.title(), Files: files}
		head.ticked, head.partial = v.tickOf(wt, files)
		if g == groupLeftOut {
			head.count = kit.Plural(len(files), "file", "files")
			head.openKey = "open:" + head.Id
			head.folded = !v.opened(wt.ID, head.openKey) && !v.filter.Active()
		} else {
			head.folded = v.isFolded(wt.ID, head.Id)
		}
		head.added, head.deleted = lineCounts(files)
		rows = append(rows, head)
		if head.folded {
			continue
		}
		body := v.buf.body[:0]
		if v.byImp && main {
			body = v.tierRows(body, u, wt, g, files)
		} else {
			body = append(body, v.dirRows(u, wt, g, files, "", 1)...)
		}
		v.buf.body = body
		rows = append(rows, v.withCopyRows(u, wt, body)...)
		if !v.inPlace && main {
			rows = append(rows, v.noReviewRows(u, wt, g, noReview)...)
		}
	}
	v.buf.rows = append(rows, v.hiddenRows(u, wt, ch, staged)...)
	return v.buf.rows
}

func (v *CommitView) hiddenRows(u *ShipView, wt core.Worktree, ch gitdiff.Changes, staged bool) []changeRow {
	if v.hidden.Total() == 0 {
		return nil
	}
	filtering := v.filter.Active()
	var byKind [uiview.HideKinds][]gitdiff.File
	var all []gitdiff.File
	for _, f := range ch.Files {
		if k := v.hiddenKind[f.Path]; k != uiview.HideNone && v.filter.Match(f.Path) {
			byKind[k] = append(byKind[k], f)
		}
	}
	for _, k := range uiview.HideChipKinds {
		all = append(all, byKind[k.Kind]...)
	}
	if len(all) == 0 {
		return nil
	}
	header := func(id, label string, depth int, files []gitdiff.File) changeRow {
		r := changeRow{Id: id, Kind: rowDir, group: groupChanges, depth: depth, label: label, Files: files, openKey: "open:" + id}
		on, off := 0, 0
		for _, f := range files {
			if review.Ticked(wt.Changes, f) && len(wt.Changes.UntickedHunks[f.Path]) == 0 {
				on++
			} else {
				off++
			}
			r.added += max(f.Added, 0)
			r.deleted += max(f.Deleted, 0)
		}
		r.ticked, r.partial = on > 0 && off == 0, on > 0 && off > 0
		r.folded = !v.opened(wt.ID, r.openKey)
		return r
	}
	head := header("hidden", "Hidden", 0, all)
	head.tier = true
	head.count = uiview.HiddenLabel(len(all), v.hidden.Total(), filtering, "file", "files")
	head.folded = head.folded && v.shown > 0
	rows := []changeRow{head}
	if head.folded {
		return rows
	}
	reason := func(r changeRow, files []gitdiff.File, total int) {
		if len(files) == 0 {
			return
		}
		r.count = uiview.HiddenLabel(len(files), total, filtering, "file", "files")
		rows = append(rows, r)
		if r.folded {
			return
		}
		for _, f := range files {
			fr := v.fileRow(u, wt, groupOf(wt, f, staged), f, 2, path.Base(f.Path))
			fr.flat, fr.dim = true, true
			rows = append(rows, fr)
		}
	}
	for _, k := range uiview.HideChipKinds {
		files := byKind[k.Kind]
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		label, rule, made := uiview.HiddenReason(k.Kind, paths, v.Insights.Scores)
		r := header("hidden:"+k.ID, label, 1, files)
		r.reason, r.madeOf = rule, made
		if rule == "" {
			r.icon = u.Icons().Eye
		}
		reason(r, files, v.hidden[k.Kind])
	}
	return rows
}

func (v *CommitView) noReviewFiles() []gitdiff.File {
	var out []gitdiff.File
	for _, p := range v.plan.FoldedPaths() {
		if v.hiddenKind[p] != uiview.HideNone {
			continue
		}
		out = append(out, v.files[p])
	}
	return out
}

func (v *CommitView) noReviewRows(u *ShipView, wt core.Worktree, g changeGroup, files []gitdiff.File) []changeRow {
	if len(files) == 0 {
		return nil
	}
	head := changeRow{Id: "noreview:" + g.title(), Kind: rowDir, group: g, depth: 1, label: review.TierNoReview.String(), Files: files, tier: true, noReview: true}
	head.openKey = "open:" + head.Id
	head.ticked, head.partial = v.tickOf(wt, files)
	head.folded = !v.opened(wt.ID, head.openKey)
	rows := []changeRow{head}
	if head.folded {
		return rows
	}
	in := map[string]bool{}
	for _, f := range files {
		in[f.Path] = true
	}
	for _, rule := range review.Rules {
		var fs []gitdiff.File
		var ps []string
		for _, p := range v.plan.Folded[rule] {
			if in[p] {
				fs, ps = append(fs, v.files[p]), append(ps, p)
			}
		}
		if len(fs) == 0 {
			continue
		}
		r := changeRow{Id: fmt.Sprintf("reason:%s:%s", g.title(), rule), Kind: rowDir, group: g, depth: 2, label: rule.Label(), Files: fs, reason: rule, madeOf: uiview.MadeOf(rule, ps, v.Insights.Scores)}
		r.openKey = "open:" + r.Id
		r.ticked, r.partial = v.tickOf(wt, fs)
		for _, f := range fs {
			r.added += max(f.Added, 0)
			r.deleted += max(f.Deleted, 0)
		}
		r.folded = !v.opened(wt.ID, r.openKey)
		rows = append(rows, r)
		if r.folded {
			continue
		}
		for _, f := range fs {
			fr := v.fileRow(u, wt, g, f, 3, path.Base(f.Path))
			fr.flat = true
			rows = append(rows, fr)
		}
	}
	return rows
}

func (v *CommitView) withCopyRows(u *ShipView, wt core.Worktree, rows []changeRow) []changeRow {
	if v.inPlace || len(v.plan.Copies) == 0 {
		return rows
	}
	var out []changeRow
	for _, r := range rows {
		out = append(out, r)
		var copies []string
		for _, c := range v.plan.Copies[r.Path] {
			if v.hiddenKind[c] == uiview.HideNone {
				copies = append(copies, c)
			}
		}
		if r.Kind != RowFile || len(copies) == 0 {
			continue
		}
		head := changeRow{Id: "copies:" + r.Path, Kind: rowDir, group: r.group, depth: r.depth + 1, label: uiview.CopiesLabel(len(copies), r.Path), copiesOf: r.Path}
		head.openKey = "open:" + head.Id
		for _, c := range copies {
			head.Files = append(head.Files, v.files[c])
		}
		head.ticked, head.partial = v.tickOf(wt, head.Files)
		head.folded = !v.opened(wt.ID, head.openKey)
		out = append(out, head)
		if head.folded {
			continue
		}
		shown := copies
		if !v.folded[wt.ID]["all:"+head.Id] && len(copies) > uiview.CopyRows+1 {
			shown = copies[:uiview.CopyRows]
		}
		for _, c := range shown {
			cr := v.fileRow(u, wt, r.group, v.files[c], r.depth+2, uiview.DistinctPath(c, r.Path))
			cr.copyRow = true
			out = append(out, cr)
		}
		if len(shown) < len(copies) {
			out = append(out, changeRow{Id: "more:" + r.Path, Kind: rowMore, group: r.group, depth: r.depth + 2, label: fmt.Sprintf("%d more copies…", len(copies)-len(shown)), copiesOf: head.Id})
		}
	}
	return out
}

func (v *CommitView) fileRow(u *ShipView, wt core.Worktree, g changeGroup, f gitdiff.File, depth int, label string) changeRow {
	r := changeRow{Id: v.gid + "file:" + f.Path, Kind: RowFile, group: g, depth: depth, label: label, Path: f.Path, File: f, added: f.Added, deleted: f.Deleted}
	r.ticked, r.partial = v.tickOf(wt, []gitdiff.File{f})
	r.score, r.hasScore = v.Insights.Scores[f.Path]
	r.mark = wt.Review.Mark(f.Path, v.Insights.Hashes[f.Path])
	if r.mark == core.NotReviewed && uiview.AutoReviewed(r.score, u.State().Settings.Review) {
		r.mark, r.autoReviewed = core.Reviewed, true
	}
	r.tag, r.tagAccent = uiview.FileTag(r.score, v.inPlace)
	r.dim = r.score.Fold != ""
	switch {
	case g == groupLeftOut:
		r.tag, r.tagAccent, r.dim = leftOutTag(review.LeftOut(wt.Changes, f), f.Size), false, true
	case f.Kind == gitdiff.Untracked && u.NotCommitted(wt.ID, f.Path):
		r.tag, r.tagAccent = notCommittedTag, true
	}
	return r
}

func (v *CommitView) tierRows(rows []changeRow, u *ShipView, wt core.Worktree, g changeGroup, files []gitdiff.File) []changeRow {
	tierOf := func(f gitdiff.File) review.Tier {
		t := review.TierNormal
		if sc, ok := v.Insights.Scores[f.Path]; ok {
			t = sc.Tier
		}
		if t == review.TierNoReview {
			t = review.TierLow
		}
		return t
	}
	var count [review.TierLow + 1]int
	for _, f := range files {
		count[tierOf(f)]++
	}
	var byTier [review.TierLow + 1][]gitdiff.File
	for t := range byTier {
		byTier[t] = v.buf.cut(count[t])
	}
	for _, f := range files {
		t := tierOf(f)
		byTier[t] = append(byTier[t], f)
	}
	for _, t := range []review.Tier{review.TierFirst, review.TierNormal, review.TierLow} {
		fs := byTier[t]
		if len(fs) == 0 {
			continue
		}
		slices.SortStableFunc(fs, func(a, b gitdiff.File) int {
			if pa, pb := v.Insights.Scores[a.Path].Order(), v.Insights.Scores[b.Path].Order(); pa != pb {
				return cmp.Compare(pb, pa)
			}
			return strings.Compare(a.Path, b.Path)
		})
		head := changeRow{Id: v.gid + fmt.Sprintf("tier:%s:%d", g.title(), t), Kind: rowDir, group: g, depth: 1, label: t.String(), Files: fs, tier: true}
		head.ticked, head.partial = v.tickOf(wt, fs)
		head.folded = v.isFolded(wt.ID, head.Id)
		rows = append(rows, head)
		if head.folded {
			continue
		}
		paths, points := v.buf.tierPaths[:0], v.buf.tierPoints[:0]
		for _, f := range fs {
			paths, points = append(paths, f.Path), append(points, v.Insights.Scores[f.Path].Order())
		}
		v.buf.tierPaths, v.buf.tierPoints = paths, points
		for _, dg := range uiview.GroupByDir(paths, points, true) {
			depth := 2
			if dg.Dir != "" {
				files := v.buf.cut(len(dg.Files))
				for _, i := range dg.Files {
					files = append(files, fs[i])
				}
				dir := changeRow{Id: v.gid + fmt.Sprintf("tierdir:%s:%d:%s/", g.title(), t, dg.Dir), Kind: rowDir, group: g, depth: 2, label: uiview.ShortDir(dg.Dir), Path: dg.Dir + "/", Files: files}
				dir.ticked, dir.partial = v.tickOf(wt, files)
				dir.added, dir.deleted = lineCounts(files)
				dir.folded = v.isFolded(wt.ID, dir.Id)
				if v.Ship != nil && len(files) >= shipFoldFrom {
					dir.openKey = "open:" + dir.Id
					dir.folded = !v.opened(wt.ID, dir.openKey)
				}
				rows = append(rows, dir)
				if dir.folded {
					continue
				}
				depth = 3
			}
			for _, i := range dg.Files {
				rows = append(rows, v.fileRow(u, wt, g, fs[i], depth, path.Base(fs[i].Path)))
			}
		}
	}
	return rows
}

func (v *CommitView) dirRows(u *ShipView, wt core.Worktree, g changeGroup, files []gitdiff.File, prefix string, depth int) []changeRow {
	type node struct {
		name  string
		files []gitdiff.File
		leaf  *gitdiff.File
	}
	byName := map[string]*node{}
	var names []string
	for i := range files {
		f := files[i]
		rest := strings.TrimPrefix(f.Path, prefix)
		name, _, isDir := strings.Cut(rest, "/")
		n, ok := byName[name]
		if !ok {
			n = &node{name: name}
			byName[name] = n
			names = append(names, name)
		}
		if isDir {
			n.files = append(n.files, f)
		} else {
			n.leaf = &files[i]
		}
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := byName[names[i]], byName[names[j]]
		if (a.leaf == nil) != (b.leaf == nil) {
			return a.leaf == nil
		}
		return names[i] < names[j]
	})
	var rows []changeRow
	for _, name := range names {
		n := byName[name]
		if n.leaf != nil {
			rows = append(rows, v.fileRow(u, wt, g, *n.leaf, depth, name))
			continue
		}
		dir := prefix + name + "/"
		label := name
		for {
			next := map[string]bool{}
			var only string
			leaf := false
			for _, f := range n.files {
				rest := strings.TrimPrefix(f.Path, dir)
				child, _, isDir := strings.Cut(rest, "/")
				if !isDir {
					leaf = true
					break
				}
				next[child] = true
				only = child
			}
			if leaf || len(next) != 1 {
				break
			}
			dir += only + "/"
			label += "/" + only
		}
		r := changeRow{Id: v.gid + "dir:" + dir, Kind: rowDir, group: g, depth: depth, label: label, Path: dir, Files: n.files, hiddenUnder: v.under.Of(dir)}
		r.ticked, r.partial = v.tickOf(wt, n.files)
		r.added, r.deleted = lineCounts(n.files)
		r.folded = v.isFolded(wt.ID, r.Id)
		if tag, ok := v.allFolded(n.files); ok {
			r.dim, r.tag, r.openKey = true, tag, "open:"+r.Id
			r.folded = !v.opened(wt.ID, r.openKey)
		} else if v.Ship != nil && len(n.files) >= shipFoldFrom {
			r.openKey = "open:" + r.Id
			r.folded = !v.opened(wt.ID, r.openKey)
		}
		rows = append(rows, r)
		if !r.folded {
			rows = append(rows, v.dirRows(u, wt, g, n.files, dir, depth+1)...)
		}
	}
	return rows
}

func (v *CommitView) allFolded(files []gitdiff.File) (string, bool) {
	if len(files) == 0 {
		return "", false
	}
	tag := ""
	for i, f := range files {
		sc := v.Insights.Scores[f.Path]
		if sc.Fold == "" {
			return "", false
		}
		t := sc.Fold.Tag()
		if i > 0 && t != tag {
			t = "no review needed"
		}
		tag = t
	}
	return tag, true
}

func (v *CommitView) tickOf(wt core.Worktree, files []gitdiff.File) (ticked, partial bool) {
	on, off := 0, 0
	for _, f := range files {
		if review.Ticked(wt.Changes, f) {
			on++
			if len(wt.Changes.UntickedHunks[f.Path]) > 0 {
				off++
			}
		} else {
			off++
		}
	}
	return on > 0 && off == 0, on > 0 && off > 0
}

func (v *CommitView) Layout(u *ShipView) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.Frame++
		uiview.SweepRowStates(v.States, v.Frame)
		wt, hasWorktree := u.DockWorktree()
		v.syncForm(u, wt, hasWorktree)
		at := v.windowTools(u, wt, hasWorktree)
		v.fileToolsInput(u, gtx, &v.tools, at)
		toolbar := func(gtx layout.Context) layout.Dimensions {
			return v.toolIcons(u, gtx, &v.tools, at)
		}
		if sp, ok := u.ActiveNoGit(); ok && hasWorktree {
			return u.ToolWindow(gtx, "Commit", uiview.AreaCommit, toolbar, func(gtx layout.Context) layout.Dimensions {
				return u.NoGitWindow(gtx, "commit:no-git", sp)
			})
		}
		return u.ToolWindow(gtx, "Commit", uiview.AreaCommit, toolbar, func(gtx layout.Context) layout.Dimensions {
			if !hasWorktree {
				return u.EmptyHint(gtx, "Open a worktree to see its changes.")
			}
			var ch gitdiff.Changes
			loaded := false
			if u.Changes() != nil {
				ch, loaded = u.Changes().Changes(wt.ID)
			}
			flt := u.CommitFilter(wt.ID)
			u.TreeFilterInput(gtx, flt, uiview.TreeFilterNav{Step: func(n int) { u.stepCommitMatch(n, false) }, Open: func() { u.stepCommitMatch(0, true) }})
			v.Rows = v.buildRows(u, wt, ch)
			if v.locating != "" {
				v.unfoldTo(u, wt, ch, v.locating)
				v.locating = ""
			}
			if v.reveal != "" {
				for i, r := range v.Rows {
					if r.Id == v.reveal {
						v.List.List.ScrollTo(i)
					}
				}
				v.reveal = ""
			}
			v.guard.End(string(wt.ID), gtx.Now)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(v.sortRow(u, &v.tools, v.windowTools(u, wt, hasWorktree), nil)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LayoutTreeFilter(gtx, flt, "commit", uiview.AreaCommit, uiview.FilterCount(v.shown, v.total, "files"), flt.Active() && v.shown == 0)
				}),
				layout.Flexed(1, kit.LabelledBox("commit:tree-area", func(gtx layout.Context) layout.Dimensions {
					switch {
					case !loaded:
						return u.LoadingHint(gtx, "Reading changes…", u.readLoad(wt.ID, "git is reading", "the changes", "load/changes"))
					case len(ch.Files) == 0:
						return v.emptyMenu.Layout(u.MenusOf(), gtx, u.Area("commit:tree", func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = gtx.Constraints.Max
							return u.EmptyHint(gtx, "No changes.")
						}), v.TreeMenu(u, wt))
					case flt.Active() && v.shown == 0 && v.hiddenMatch.Total() == 0:
						return u.TreeFilterEmpty(gtx, flt, "commit")
					}
					return kit.LayoutList(gtx, &v.List.List, len(v.Rows), func(gtx layout.Context, i int) layout.Dimensions {
						return v.layoutRow(u, gtx, wt, v.Rows[i])
					})
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.TreeFilterFoot(gtx, flt, "commit")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.BatchRow(gtx, wt, &u.ShipBatchWidgets().CommitRow, "commit:batch")
				}),
				layout.Rigid(kit.Hline(theme.Border)),
				layout.Rigid(v.form(u, wt, ch)),
			)
		})
	}
}

func (u *ShipView) setCommitHide(k uiview.HideKind, on bool) {
	switch k {
	case uiview.HideReviewed:
		u.Sink().Push(core.SetHideReviewed{On: on})
	case uiview.HideGenerated:
		u.Sink().Push(core.SetHideGenerated{On: on})
	case uiview.HideIdentical:
		u.Sink().Push(core.SetHideIdentical{On: on})
	}
}

func (u *ShipView) frontChange(wt core.Worktree) string {
	if tab, ok := u.State().ActiveTab(); ok {
		if pane := tab.Active(); pane.Kind == core.PaneEditor && !pane.Scratch {
			return pane.Path
		}
	}
	if core.SelectedFile(wt.Changes.Selected) {
		return wt.Changes.Selected
	}
	return ""
}

func (v *CommitView) selectOpened(u *ShipView, gtx layout.Context, wt core.Worktree) {
	u.FocusToolWindow(gtx, uiview.TwCommit)
	p := u.frontChange(wt)
	if _, changed := v.files[p]; !changed {
		return
	}
	if f := u.CommitFilter(wt.ID); f.Open {
		f.Close()
	}
	if wt.Changes.Selected != p {
		u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: p})
	}
	v.Sel.Reset(string(wt.ID), "file:"+p)
	v.locating = p
}

func (v *CommitView) unfoldTo(u *ShipView, wt core.Worktree, ch gitdiff.Changes, p string) {
	for range 64 {
		over := -1
		for i, r := range v.Rows {
			if r.Kind == RowFile && r.Path == p {
				pos := v.List.List.Position
				if i < pos.First || i >= pos.First+pos.Count-1 {
					v.List.List.ScrollTo(max(i-3, 0))
				}
				return
			}
			if over < 0 && r.folded && slices.ContainsFunc(r.Files, func(f gitdiff.File) bool { return f.Path == p }) {
				over = i
			}
		}
		if over < 0 {
			return
		}
		if r := v.Rows[over]; r.openKey != "" {
			v.setFolded(wt.ID, r.openKey, true)
		} else {
			v.setFolded(wt.ID, r.Id, false)
		}
		v.Rows = v.buildRows(u, wt, ch)
	}
}

func (v *CommitView) Folds() bool {
	return slices.ContainsFunc(v.Rows, func(r changeRow) bool { return r.openKey != "" || r.Kind == rowDir })
}

func (v *CommitView) FoldAll(wt core.ID, fold bool) { v.foldAllUnder(wt, "", fold) }

func (v *CommitView) layoutRow(u *ShipView, gtx layout.Context, wt core.Worktree, r changeRow) layout.Dimensions {
	st := v.state(r.Id)
	read, hasRead := uiview.ShipReadFile{}, false
	if v.Ship != nil && r.Kind == RowFile {
		read, hasRead = v.Ship.read.file(v.shipOf(&r).seg)
		if hasRead {
			r.mark = read.Mark
		}
	}
	ticked := st.tick.Clicked(gtx)
	folded := st.fold.Clicked(gtx)
	eyed := st.dirEye.Clicked(gtx)
	fileEyed := st.eye.Clicked(gtx)
	_, clicked := st.click.Update(gtx)
	mods, pressed := u.PressedNow(gtx, &st.click)
	inner := ticked || folded || eyed || fileEyed || st.tick.Hovered() || st.fold.Hovered() || st.eye.Hovered() || st.dirEye.Hovered()
	chosen := (pressed || clicked && !uiview.EndedPress(gtx, &st.click)) && !inner && r.Kind != rowMore
	double := chosen && pressed && mods == 0 && u.PressCount(gtx, "change:"+r.Id) == 2
	if (ticked || eyed || fileEyed) && v.guard.Holds(gtx.Now) {
		ticked, eyed, fileEyed, chosen = false, false, false, false
	}
	owner := string(wt.ID)
	if chosen {
		switch {
		case mods.Contain(keymap.Shortcut()):
			v.Sel.Toggle(owner, v.leadID(wt), r.Id)
			if !v.Sel.Rows[r.Id] {
				chosen = false
				if next, ok := v.firstSelected(); ok && v.leadID(wt) == r.Id {
					u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: next.selectKey()})
				}
			}
		case mods.Contain(key.ModShift):
			v.Sel.Extend(owner, v.leadID(wt), v.rowIDs(), r.Id)
		default:
			v.Sel.Reset(owner, r.Id)
		}
	}
	if chosen && v.Ship != nil {
		v.shipChoose(u, wt, r, double)
		chosen = false
	}
	switch {
	case fileEyed && hasRead:
		u.shipSetReviewed(wt, []uiview.ShipReadFile{read}, read.Mark != core.Reviewed)
	case eyed && v.Ship != nil:
		files := v.Ship.read.filesUnder(r)
		u.shipSetReviewed(wt, files, v.headerMarks(u, wt, r.Files, r) != uiview.MarksAll)
	case fileEyed:
		if !r.autoReviewed {
			on := r.mark != core.Reviewed
			v.markRows(u, wt, []gitdiff.File{r.File}, on)
			if on && r.Path == wt.Changes.Selected {
				v.moveOnFrom(u, wt, r.Path)
			}
		}
	case eyed:
		files := r.Files
		v.markRows(u, wt, files, v.headerMarks(u, wt, files, r) != uiview.MarksAll)
	case ticked:
		if v.Ship != nil {
			u.tickStepRow(v.Ship.card, r, !r.ticked || r.partial)
		} else {
			u.tickRow(wt, r, !r.ticked || r.partial)
		}
	case folded:
		v.foldRow(wt.ID, r, !r.folded)
	case clicked && r.Kind == rowMore:
		v.setFolded(wt.ID, "all:"+r.copiesOf, true)
	case chosen:
		u.FocusToolWindow(gtx, uiview.TwCommit)
		switch {
		case r.Kind == RowFile:
			u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: double || !u.State().Settings.ChangesPreviewOff})
		case double:
			v.foldRow(wt.ID, r, !r.folded)
		default:
			u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Id})
		}
	}
	selected := (r.Kind == RowFile && wt.Changes.Selected == r.Path) || (r.Kind != RowFile && wt.Changes.Selected == r.Id)
	if v.Ship != nil {
		selected = r.Id == v.Ship.litID
	}
	multi := v.Sel.Has(owner, r.Id)
	st.cursor = selected && !v.Sel.Active(owner) && u.FocusArea() == uiview.AreaCommit
	id := r.Id
	hot := selected || st.click.Hovered() || st.eye.Hovered() || st.dirEye.Hovered()
	bars := v.RoomForBars(u, gtx)
	spare := !bars && !hot
	content := func(gtx layout.Context) layout.Dimensions {
		quiet := kit.Colour{}
		if r.Kind == RowFile {
			quiet = RowTint(r.score.Kind)
		}
		return u.TreeRowQuietAt(gtx, &st.click, "change:"+id, selected, multi, u.FocusArea() == uiview.AreaCommit, quiet, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			indent := theme.PadSmall + unit.Dp(r.depth)*theme.Indent
			return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{}
				chevron := func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(theme.IconChevron)
					if r.Kind == RowFile || r.Kind == rowMore || v.Ship != nil && strings.HasPrefix(r.Id, "ship:srow:") {
						return layout.Dimensions{Size: image.Pt(px, px)}
					}
					ic := u.Icons().Expanded
					if r.folded {
						ic = u.Icons().Collapsed
					}
					if v.Ship == nil {
						u.RowFold(&st.fold)
					}
					return u.Ringed(gtx, &st.fold, kit.ButtonRadius(gtx)/2, func(gtx layout.Context) layout.Dimensions {
						return st.fold.Layout(gtx, kit.Labelled("change-fold:"+id, func(gtx layout.Context) layout.Dimensions {
							return uiview.SmallIcon(gtx, ic, theme.IconChevron)
						}))
					})
				}
				children = append(children, layout.Rigid(chevron), kit.Hspace(theme.PadSmall))
				if r.Kind != rowMore && (v.Ship == nil && !u.State().Settings.ChangesStaged || v.Ship != nil && !v.shipOf(&r).noTick) {
					children = append(children,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							v.rowButton(u, st, &st.tick, "Include in Commit")
							tick := u.TickBox(&st.tick, "change-tick:"+id, r.ticked && !r.partial, kit.NoWords("a press on the row opens the file"))
							tick.Some = r.partial
							return tick.Layout(gtx)
						}),
						kit.Hspace(theme.PadSmall),
					)
				}
				var ic *widget.Icon
				switch {
				case r.icon != nil:
					ic = r.icon
				case r.Kind == RowFile && r.copyRow:
					ic = u.Icons().Copies
				case r.Kind == RowFile:
					ic = nil
				case r.reason != "":
					ic = u.RuleIcon(r.reason)
				case r.Kind == rowDir && !r.tier && r.copiesOf == "":
					ic = u.Icons().Folder
				}
				if r.Kind == RowFile && u.Busy(core.PathBusyKey(wt.ID, r.Path)) {
					children = append(children,
						layout.Rigid(kit.LabelledBox("change-busy:"+r.Path, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(theme.IconInline)
							return u.Spinner(theme.Accent)(gtx)
						})),
						kit.Hspace(theme.PadSmall),
					)
				} else if r.Kind == RowFile && !r.copyRow {
					children = append(children,
						layout.Rigid(u.FileIcon(r.Path, r.Path, theme.IconInline)),
						kit.Hspace(theme.PadSmall),
					)
					if hasRead && read.Unread {
						children = append(children, layout.Rigid(u.unreadDot("change-unread:"+id)), kit.Hspace(theme.PadSmall))
					}
					if u.ShipDiffTabUnseen(wt.ID, r.Path) {
						children = append(children, layout.Rigid(u.UnseenDot("change-unseen:"+r.Path)), kit.Hspace(theme.PadSmall))
					}
				} else if ic != nil {
					iconColour := theme.TextDim
					if r.dim || r.copyRow {
						iconColour = theme.TextFaint
					}
					children = append(children,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, ic, theme.IconInline, iconColour)
						}),
						kit.Hspace(theme.PadSmall),
					)
				}
				if v.Ship != nil && r.Kind != RowFile && (r.folded || shipCommitGroup(r)) && v.Ship.read.rowUnread(r) {
					children = append(children, layout.Rigid(u.unreadDot("change-unread:"+id)), kit.Hspace(theme.PadSmall))
				}
				labelFont, labelSize, labelColour := theme.FontUI, theme.TextSize, theme.Text
				switch {
				case r.Kind == rowMore:
					labelSize, labelColour = theme.TextSizeSmall, theme.Accent
				case r.copiesOf != "":
					labelSize, labelColour = theme.TextSizeSmall, theme.TextDim
				case r.dim || r.copyRow:
					labelColour = theme.TextFaint
				case r.tier:
					labelFont = theme.FontUIBold
					labelColour = map[string]kit.Colour{"Review first": theme.Accent, "Normal": theme.TextDim, "Low": theme.TextDim}[r.label]
					if r.noReview || r.label == "Low" {
						labelFont, labelColour = theme.FontUIMedium, theme.TextDim
					}
				case r.Kind == rowGroup:
					labelFont = theme.FontUIBold
				case r.Kind == RowFile && r.File.Kind == gitdiff.Untracked && r.group == groupUnversioned:
					labelColour = theme.TextDim
				case r.Kind == RowFile && (r.File.Kind == gitdiff.Added || r.File.Kind == gitdiff.Untracked):
					labelColour = theme.StatusColor(core.Done)
				case r.Kind == RowFile && r.File.Kind == gitdiff.Deleted:
					labelColour = theme.Danger
				}
				if labelColour == (kit.Colour{}) {
					labelColour = theme.TextDim
				}
				tag := uiview.ShortTag(r.tag, !bars)
				children = append(children,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								name := func(gtx layout.Context) layout.Dimensions {
									l := u.Label(labelFont, labelSize, kit.RowInk(gtx, labelColour), r.label)
									l.MaxLines = 1
									return uiview.DrawMarked(gtx, l, v.nameMarks(r))
								}
								if info := v.shipOf(&r); info.tip != "" {
									text := r.label
									name = func(gtx layout.Context) layout.Dimensions {
										return u.titleTip(gtx, "change-title:"+id, info.tip, u.Area("change-title:"+id, func(gtx layout.Context) layout.Dimensions {
											l := u.Label(labelFont, labelSize, kit.RowInk(gtx, labelColour), u.keepEnd(gtx, labelFont, labelSize, text, info.short, info.lead))
											l.MaxLines = 1
											return l.Layout(gtx)
										}))
									}
								}
								after := func(gtx layout.Context) layout.Dimensions {
									switch {
									case r.Kind == RowFile && r.flat && path.Dir(r.Path) != ".":
										dirColour := theme.TextDim
										if labelColour == theme.TextFaint {
											dirColour = theme.TextFaint
										}
										return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, dirColour), path.Dir(r.Path)).Layout)
									case r.Kind == RowFile, r.Kind == rowMore, r.copiesOf != "":
										return layout.Dimensions{}
									case r.count != "":
										ink := theme.TextDim
										if v.Ship != nil && v.shipOf(&r).warn {
											ink = theme.Batch
										}
										return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, ink), r.count).Layout)
									}
									return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), kit.Plural(len(r.Files), "file", "files")).Layout)
								}
								tagged := func(gtx layout.Context) layout.Dimensions {
									return u.TreeTag(gtx, "change-tag:"+id+":"+r.tag, tag, r.tagAccent)
								}
								if v.Ship == nil {
									return uiview.LabelThen(gtx, name, after, tagged)
								}
								return uiview.LabelThen(gtx, name, after, tagged, func(gtx layout.Context) layout.Dimensions {
									if v.shipOf(&r).who == "" {
										return layout.Dimensions{}
									}
									return u.TreeTag(gtx, "change-who:"+id, v.shipOf(&r).who, false)
								}, func(gtx layout.Context) layout.Dimensions {
									if v.shipOf(&r).note == "" {
										return layout.Dimensions{}
									}
									ink := theme.TextDim
									if v.shipOf(&r).warn {
										ink = theme.Batch
									}
									note := v.shipOf(&r).note
									l := u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, ink), note)
									l.MaxLines = 1
									return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.TextTip(gtx, "change-note:"+id, note, u.Area("change-note:"+id, l.Layout))
									})
								})
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if r.madeOf == "" {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), r.madeOf)
									l.MaxLines = 1
									return layout.Inset{Left: theme.PadSmall}.Layout(gtx, l.Layout)
								})
							}),
						)
					}),
					kit.Hspace(theme.PadSmall),
				)
				shelf := r.group == groupLeftOut
				switch {
				case v.shipOf(&r).noMarks && r.Kind == RowFile:
					wtID, p := wt.ID, r.Path
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.FileComments(gtx, wtID, core.ThreadContext{}, p)
						})
					}))
				case v.shipOf(&r).noMarks:
				case r.Kind == RowFile && !shelf:
					children = append(children, layout.Rigid(v.rowMarks(u, wt, st, r, spare, bars)))
				case r.Kind != RowFile && len(r.Files) > 0 && !shelf:
					marks := v.headerMarks(u, wt, r.Files, r)
					if !spare {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.HiddenHint(gtx, "change-hidden:"+id, r.hiddenUnder)
						}))
					}
					if !spare || marks != uiview.MarksNone {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								v.rowButton(u, st, &st.dirEye, "Reviewed")
								return u.HeaderEye(gtx, &st.dirEye, "change-reviewed-dir:"+id, marks, st.click.Hovered() || st.dirEye.Hovered())
							})
						}))
					}
				}
				if (r.added > 0 || r.deleted > 0) && (!spare || r.Kind == rowGroup) && !shelf {
					children = append(children, layout.Rigid(u.Stats(r.added, r.deleted)))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		})
	}
	if st.cursor && r.Kind == RowFile && r.hasScore {
		row := content
		content = func(gtx layout.Context) layout.Dimensions {
			return u.scoreUnderKeys(gtx, &st.keyTip, &st.tip, r.Path, r.score, r.mark, row)
		}
	}
	switch {
	case v.Ship != nil && (v.shipOf(&r).noTick || v.shipOf(&r).commit != ""):
		return st.menu.LayoutLazy(u.MenusOf(), gtx, content, func() []menus.MenuItem { return v.shipRowMenu(u, wt, r) })
	case multi:
		return st.menu.LayoutLazy(u.MenusOf(), gtx, content, func() []menus.MenuItem { return v.selectionMenu(u, wt) })
	case r.Kind == RowFile && v.Ship != nil:
		return st.menu.LayoutLazy(u.MenusOf(), gtx, content, func() []menus.MenuItem { return v.shipDraftMenu(u, wt, r) })
	case r.Kind == RowFile:
		return st.menu.LayoutLazy(u.MenusOf(), gtx, content, func() []menus.MenuItem { return v.fileMenu(u, wt, r) })
	}
	return st.menu.LayoutLazy(u.MenusOf(), gtx, content, func() []menus.MenuItem { return v.headerMenu(u, gtx, wt, r) })
}

func (v *CommitView) rowIDs() []string {
	ids := make([]string, len(v.Rows))
	for i, r := range v.Rows {
		ids[i] = r.Id
	}
	return ids
}

func (v *CommitView) firstSelected() (changeRow, bool) {
	for _, r := range v.Rows {
		if v.Sel.Rows[r.Id] {
			return r, true
		}
	}
	return changeRow{}, false
}

func (r changeRow) selectKey() string {
	if r.Kind == RowFile {
		return r.Path
	}
	return r.Id
}

func (v *CommitView) leadID(wt core.Worktree) string {
	if i, ok := v.selectedRow(wt); ok {
		return v.Rows[i].Id
	}
	return ""
}

func (v *CommitView) SelectedRows(wt core.Worktree) []changeRow {
	owner := string(wt.ID)
	var out []changeRow
	if v.Sel.Active(owner) {
		for _, r := range v.Rows {
			if v.Sel.Rows[r.Id] {
				out = append(out, r)
			}
		}
		return out
	}
	if i, ok := v.selectedRow(wt); ok {
		out = append(out, v.Rows[i])
	}
	return out
}

func FilesOf(rows []changeRow) []gitdiff.File {
	seen := map[string]bool{}
	var out []gitdiff.File
	add := func(f gitdiff.File) {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f)
		}
	}
	for _, r := range rows {
		if r.Kind == RowFile {
			add(r.File)
			continue
		}
		for _, f := range r.Files {
			add(f)
		}
	}
	return out
}

func (v *CommitView) headerMarks(u *ShipView, wt core.Worktree, files []gitdiff.File, r changeRow) uiview.MarkState {
	n, of := 0, len(files)
	if v.Ship != nil {
		under := v.Ship.read.filesUnder(r)
		for _, f := range under {
			if f.Mark == core.Reviewed {
				n++
			}
		}
		of = len(under)
	} else {
		for _, f := range files {
			if v.markOf(u, wt, f.Path) == core.Reviewed {
				n++
			}
		}
	}
	switch {
	case n == 0:
		return uiview.MarksNone
	case n == of:
		return uiview.MarksAll
	}
	return uiview.MarksSome
}

func (v *CommitView) markRows(u *ShipView, wt core.Worktree, files []gitdiff.File, on bool) {
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	var targets []uiview.MarkTarget
	for _, p := range v.plan.WithCopies(paths) {
		targets = append(targets, uiview.MarkTarget{Key: p, Hash: v.Insights.Hashes[p]})
	}
	u.MarkMany(wt, targets, on)
}

func (v *CommitView) staleTip(u *ShipView, wt core.Worktree, path string) string {
	const plain = "Changed since you reviewed it"
	m, ok := wt.Review.MarkFor(path)
	if !ok || len(m.Hunks) == 0 || u.Changes() == nil {
		return plain
	}
	d, ok := u.Changes().Diff(wt.ID, path)
	if !ok || len(d.Hunks) == 0 {
		return plain
	}
	fresh := 0
	for _, h := range d.Hunks {
		if !slices.Contains(m.Hunks, h.ID) {
			fresh++
		}
	}
	return fmt.Sprintf("%d of %d hunks are new since you reviewed", fresh, len(d.Hunks))
}

func (v *CommitView) selectionMenu(u *ShipView, wt core.Worktree) []menus.MenuItem {
	rows := v.SelectedRows(wt)
	files := FilesOf(rows)
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	items := []menus.MenuItem{
		{Id: "selection-head", Label: kit.Plural(len(files), "file", "files") + " selected", Disabled: true},
		menus.Separator(),
		{Id: "selection-mark-reviewed", Label: "Mark as Reviewed", Hint: u.Hint(keymap.MarkReviewed), Of: keymap.MarkReviewed, Action: func() { v.markRows(u, wt, files, true) }},
		{Id: "selection-mark-not-reviewed", Label: "Mark as Not Reviewed", Action: func() { v.markRows(u, wt, files, false) }},
		u.MarkSelectionItem(paths, v.markChange),
		menus.Separator(),
	}
	if !u.State().Settings.ChangesStaged {
		items = append(items, menus.MenuItem{Id: "selection-include", Label: "Include in Commit", Hint: u.Hint(keymap.ToggleTicked), Of: keymap.ToggleTicked, Action: func() { u.ToggleSelectedTick() }})
	}
	items = append(items, u.MoveFilesItem("selection-move", wt, paths), u.MoveIntoFilesItem("selection-move-into", wt, paths))
	items = append(items, u.GitItems(wt, "selection", files)...)
	return append(items, menus.MenuItem{Id: "selection-copy-paths", Label: "Copy Paths", Action: func() { u.SetPendingCopy(uiview.JoinPaths(paths)) }})
}

func (v *CommitView) headerMenu(u *ShipView, gtx layout.Context, wt core.Worktree, r changeRow) []menus.MenuItem {
	if v.Ship != nil {
		return append(v.shipSeenItems(u, wt, r), v.commitHeaderMenu(u, gtx, wt, r)...)
	}
	return v.commitHeaderMenu(u, gtx, wt, r)
}

func (v *CommitView) commitHeaderMenu(u *ShipView, gtx layout.Context, wt core.Worktree, r changeRow) []menus.MenuItem {
	files := r.Files
	state := v.headerMarks(u, wt, files, r)
	mark := func() { v.markRows(u, wt, files, true) }
	unmark := func() { v.markRows(u, wt, files, false) }
	git := func(prefix string) []menus.MenuItem {
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		return append(u.GitItems(wt, prefix, files), u.MoveFilesItem(prefix+"-move-to-worktree", wt, paths), u.MoveIntoFilesItem(prefix+"-move-into-worktree", wt, paths), menus.Separator())
	}
	rest := v.TreeMenu(u, wt)
	switch {
	case len(files) == 0:
		return rest
	case r.tier:
		return uiview.HeaderMenu("tier", fmt.Sprintf("All in “%s”", r.label), len(files), state != uiview.MarksNone, mark, unmark, append(git("tier"), rest...)...)
	case r.reason != "":
		return u.RuleMenu(gtx, r.reason, uiview.HeaderMenu("group", "All", len(files), state != uiview.MarksNone, mark, unmark)...)
	case r.Kind == rowGroup || r.copiesOf != "":
		return uiview.HeaderMenu("group", "All", len(files), state != uiview.MarksNone, mark, unmark, append(git("group"), rest...)...)
	}
	return uiview.HeaderMenu("dir", "Directory", len(files), state != uiview.MarksNone, mark, unmark,
		append(append(git("dir"), u.ShellHereItem(wt, r.Path), u.FinderItem(wt, r.Path), menus.MenuItem{Id: "dir-copy-path", Label: "Copy Path", Action: func() { u.SetPendingCopy(strings.TrimSuffix(r.Path, "/")) }},
			u.MarkDirectoryItem(r.Path, v.markChange), menus.Separator()), rest...)...)
}

func (v *CommitView) rowMarks(u *ShipView, wt core.Worktree, st *changeRowState, r changeRow, spare, bars bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		marks := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !r.hasScore {
						return layout.Dimensions{}
					}
					c := kindColour(r.score.Kind)
					if r.dim {
						c = theme.TextFaint
					}
					px := gtx.Dp(theme.DotSmall)
					kit.FillRoundRect(gtx, image.Pt(px, px), c, px/2)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !r.hasScore || r.score.Fold != "" || !v.byImp || !bars {
						return layout.Dimensions{}
					}
					if _, show := BarCells(r.score); !show {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.importanceBar(gtx, r.score)
					})
				}),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.FileComments(gtx, wt.ID, core.ThreadContext{}, r.Path)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !r.hasScore || spare {
					return layout.Dimensions{}
				}
				return u.scoreHover(gtx, &st.tip, &st.links, r.Path, r.score, r.mark, v.markChange, marks)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if spare && r.mark == core.NotReviewed {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					eye := func(gtx layout.Context) layout.Dimensions {
						v.rowButton(u, st, &st.eye, "Reviewed")
						return u.Ringed(gtx, &st.eye, kit.ButtonRadius(gtx)/2, func(gtx layout.Context) layout.Dimensions {
							return st.eye.Layout(gtx, kit.Labelled("change-reviewed:"+r.Path, func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().Eye, theme.IconInline, u.markColour(r.mark, st.click.Hovered() || st.eye.Hovered()))
							}))
						})
					}
					if r.mark != core.Stale {
						return eye(gtx)
					}
					return u.Tipped(gtx, "tip:stale:"+r.Path, v.staleTip(u, wt, r.Path), eye)
				})
			}),
			kit.Hspace(theme.PadSmall),
		)
	}
}

func (u *ShipView) RoomForBars() bool { return u.ShipSideWidth(uiview.TwCommit) >= barsFrom }

const barsFrom unit.Dp = 340

func (v *CommitView) RoomForBars(u *ShipView, gtx layout.Context) bool {
	if v.Ship != nil {
		return gtx.Metric.PxToDp(gtx.Constraints.Max.X) >= barsFrom
	}
	return u.RoomForBars()
}

func (u *ShipView) markColour(mark core.MarkState, hovered bool) kit.Colour {
	switch mark {
	case core.Reviewed:
		return theme.StatusColor(core.Done)
	case core.Stale:
		return theme.StatusColor(core.Working)
	}
	if hovered {
		return theme.TextDim
	}
	return theme.TextFaint
}

func kindColour(k review.Kind) kit.Colour {
	switch k {
	case review.KindSource:
		return theme.Accent
	case review.KindTest:
		return theme.StatusColor(core.Done)
	}
	return theme.TextFaint
}

func RowTint(k review.Kind) kit.Colour {
	switch k {
	case review.KindTest:
		return theme.RowQuietTest
	case review.KindGenerated:
		return theme.RowQuiet
	}
	return kit.Colour{}
}

func (u *ShipView) FileKind(wt core.Worktree, src uiview.FileSource, path string) review.Kind {
	var ins review.Insights
	switch {
	case src.Commit != "":
		if u.Commits() != nil {
			ins, _ = u.Commits().CommitInsights(wt.ID, src.Commit)
		}
	case src.Branch && u.Branches() != nil:
		ins, _ = u.Branches().BranchInsights(wt.ID, src.List)
	case src.Number > 0 && u.Pulls() != nil:
		ins, _ = u.Pulls().PRInsights(wt.ID, src.Number)
	case u.Changes() != nil:
		ins, _ = u.Changes().Insights(wt.ID)
	}
	if sc, ok := ins.Scores[path]; ok {
		return sc.Kind
	}
	return review.KindOf(path)
}

type hoverLinks struct {
	always, rules, notGenerated widget.Clickable
}

func (u *ShipView) scoreUnderKeys(gtx layout.Context, tip, pointer *kit.Tooltip, path string, sc review.Score, mark core.MarkState, row layout.Widget) layout.Dimensions {
	dims := u.KeyRowArea(gtx, tip, u.Modal() == "", row)
	if !tip.RingShowing(gtx.Now) || pointer.Showing(gtx.Now) || u.Modal() != "" {
		return dims
	}
	u.TooltipBox(gtx, "tooltip:score:"+path, dims.Size, kit.TipRight, 320, func(gtx layout.Context) layout.Dimensions {
		return u.scoreTooltip(gtx, path, sc, mark)
	})
	return dims
}

func (u *ShipView) scoreHover(gtx layout.Context, tip *kit.Tooltip, links *hoverLinks, path string, sc review.Score, mark core.MarkState, change func() uiview.MarkChange, w layout.Widget) layout.Dimensions {
	if links.always.Clicked(gtx) {
		u.AlwaysReview(path)
	}
	if links.notGenerated.Clicked(gtx) {
		u.MarkNotGenerated(path, change())
	}
	if links.rules.Clicked(gtx) {
		u.OpenReviewSettings()
	}
	dims := u.HoverArea(gtx, tip, kit.LabelledBox("score:"+path, w))
	if !tip.Showing(gtx.Now) || u.Modal() != "" {
		return dims
	}
	box := func(gtx layout.Context) layout.Dimensions {
		return u.scoreTooltip(gtx, path, sc, mark)
	}
	if sc.Fold == "" && len(sc.Lowered) == 0 {
		u.TooltipBox(gtx, "tooltip:score:"+path, dims.Size, kit.TipRight, 320, box)
		return dims
	}
	u.StickyTooltipBox(gtx, tip, "tooltip:score:"+path, dims.Size, kit.TipRight, 340, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(box),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if sc.Kind == review.KindGenerated {
							return u.Link(gtx, &links.notGenerated, "hover-not-generated:"+path, "Mark as not generated…")
						}
						return u.Link(gtx, &links.always, "hover-always:"+path, "Always review this file")
					}),
					kit.Hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &links.rules, "hover-rules:"+path, "Review rules…")
					}),
				)
			}),
		)
	})
	return dims
}

func (u *ShipView) importanceBar(gtx layout.Context, sc review.Score) layout.Dimensions {
	lit, show := BarCells(sc)
	if !show {
		return layout.Dimensions{}
	}
	colour := theme.TextDim
	if sc.Tier == review.TierFirst {
		colour = theme.Accent
	}
	w, h, gap := gtx.Dp(5), gtx.Dp(9), gtx.Dp(2)
	for i := 0; i < 5; i++ {
		c := theme.Border
		if i < lit {
			c = colour
		}
		kit.FillRectAt(gtx, image.Rect(i*(w+gap), 0, i*(w+gap)+w, h), c)
	}
	return layout.Dimensions{Size: image.Pt(5*w+4*gap, h)}
}

func (u *ShipView) rankedTooltip(gtx layout.Context, title string, sc review.Score, lines []string, mark core.MarkState) layout.Dimensions {
	small := func(c kit.Colour, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, c, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout),
		kit.Vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(theme.DotSmall)
					kit.FillRoundRect(gtx, image.Pt(px, px), kindColour(sc.Kind), px/2)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kindText(sc.Kind)).Layout),
			)
		}),
		kit.Vspace(theme.PadSmall),
	}
	for i, l := range lines {
		c := theme.TextDim
		if i == 0 && sc.Mark.Level.Known() {
			c = theme.Text
		}
		if i > 0 {
			children = append(children, kit.Vspace(theme.PadSmall))
		}
		children = append(children, small(c, l))
	}
	switch mark {
	case core.Reviewed:
		children = append(children, kit.Vspace(theme.PadSmall), small(theme.StatusColor(core.Done), "Reviewed"))
	case core.Stale:
		children = append(children, kit.Vspace(theme.PadSmall), small(theme.StatusColor(core.Working), "Changed since you reviewed it"))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) scoreTooltip(gtx layout.Context, p string, sc review.Score, mark core.MarkState) layout.Dimensions {
	if title, lines, ok := RankedTip(p, sc); ok {
		return u.rankedTooltip(gtx, title, sc, lines, mark)
	}
	title := fmt.Sprintf("%s · score %d · %s", path.Base(p), sc.Points, sc.Tier)
	if sc.Fold != "" {
		title = path.Base(p) + " · " + review.TierNoReview.String()
	}
	small := func(c kit.Colour, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Label(theme.FontUI, theme.TextSizeSmall, c, text).Layout(gtx)
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout),
		kit.Vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(theme.DotSmall)
					kit.FillRoundRect(gtx, image.Pt(px, px), kindColour(sc.Kind), px/2)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kindText(sc.Kind)).Layout),
			)
		}),
		kit.Vspace(theme.PadSmall),
	}
	switch {
	case sc.Fold == review.RuleIdentical:
		children = append(children, small(theme.TextDim, "Identical to "+sc.CopyOf+": the same hunks, line numbers aside. Reviewed with it."))
	case sc.Fold != "":
		children = append(children, small(theme.TextDim, sc.Fold.Label()+": "+sc.Why))
	case sc.Copies > 0:
		children = append(children,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Accent, fmt.Sprintf("Identical change in %d files.", sc.Copies+1)).Layout),
			small(theme.TextDim, fmt.Sprintf("Same hunks, line numbers aside. The first file by path stands for the group; marking it reviewed marks all %d. The size rank counts the change once.", sc.Copies+1)),
			kit.Vspace(theme.PadSmall),
		)
	}
	if sc.Always != "" {
		children = append(children, small(theme.StatusColor(core.Done), "Always reviewed: "+sc.Always), kit.Vspace(theme.PadSmall))
	}
	if sc.Fold == "" {
		if len(sc.Reasons) == 0 {
			children = append(children, small(theme.TextDim, "No signals: an ordinary change."))
		}
		for _, reason := range sc.Reasons {
			c := theme.TextDim
			if reason.Points < 0 {
				c = theme.Danger
			}
			children = append(children, small(c, uiview.Signed(reason.Points)+" "+reason.Text))
		}
		if len(sc.Lowered) > 0 && sc.Why != "" {
			children = append(children, kit.Vspace(theme.PadSmall), small(theme.TextDim, sc.Why))
		}
	}
	switch mark {
	case core.Reviewed:
		text := "Reviewed"
		if sc.Fold != "" {
			text = "Counts as reviewed"
		}
		children = append(children, kit.Vspace(theme.PadSmall), small(theme.StatusColor(core.Done), text))
	case core.Stale:
		children = append(children, kit.Vspace(theme.PadSmall), small(theme.StatusColor(core.Working), "Changed since you reviewed it"))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func kindText(k review.Kind) string {
	switch k {
	case review.KindSource:
		return "Source code"
	case review.KindTest:
		return "Test"
	case review.KindDocs:
		return "Documentation"
	case review.KindConfig:
		return "Configuration"
	case review.KindGenerated:
		return "Generated"
	}
	return "Other file"
}

const NoFileInChanges = "No file selected in a list of changes"

func reviewedAlready(p string) string { return p + " counts as reviewed already" }

func (u *ShipView) MarkReviewedWhy(wt core.Worktree) string {
	if v := u.Review(); InReview(u.FocusArea()) && v.TreeShown() {
		files := v.SelectedFiles(wt)
		switch {
		case len(files) == 0:
			return NoFileInChanges
		case len(files) == 1 && files[0].AutoReviewed:
			return reviewedAlready(files[0].Path)
		}
		return ""
	}
	if src, sel, tree := u.TreeSourceFor(wt); tree && u.FocusArea() != uiview.AreaCommit {
		if sel == "" {
			return NoFileInChanges
		}
		if v := u.ReviewOf(src); v.Src == src && v.byPath[sel].AutoReviewed {
			return reviewedAlready(sel)
		}
		return ""
	}
	wt, ok := u.DockWorktree()
	v := &u.Commit
	switch sel := wt.Changes.Selected; {
	case !ok || sel == "":
		return NoFileInChanges
	case v.Sel.Active(string(wt.ID)):
	case !core.SelectedFile(sel):
		return NoFileInChanges
	case v.autoReviewed(u, wt, sel):
		return reviewedAlready(sel)
	}
	return ""
}

func (v *CommitView) autoReviewed(u *ShipView, wt core.Worktree, p string) bool {
	return uiview.AutoReviewed(v.Insights.Scores[p], u.State().Settings.Review) && wt.Review.Mark(p, v.Insights.Hashes[p]) == core.NotReviewed
}

func (u *ShipView) MarkSelectedReviewed() {
	if u.ShipOverviewFilesAction(keymap.MarkReviewed) {
		return
	}
	if v, wt, card, ok := u.ShipTabView(); ok && v == core.ShipViewChanges && uiview.ShipTabOpen(card) && u.ShipChangesAction(keymap.MarkReviewed, wt) {
		return
	}
	wt, ok := u.DockWorktree()
	if !ok || wt.Changes.Selected == "" {
		return
	}
	v := &u.Commit
	if v.Sel.Active(string(wt.ID)) {
		v.markSelectionAndMoveOn(u, wt)
		return
	}
	sel := wt.Changes.Selected
	if !core.SelectedFile(sel) {
		return
	}
	if v.autoReviewed(u, wt, sel) {
		return
	}
	on := wt.Review.Mark(sel, v.Insights.Hashes[sel]) != core.Reviewed
	v.markRows(u, wt, []gitdiff.File{{Path: sel}}, on)
	if !on {
		return
	}
	v.moveOnFrom(u, wt, sel)
}

func (v *CommitView) moveOnFrom(u *ShipView, wt core.Worktree, path string) {
	after := false
	for _, r := range v.Rows {
		if r.Kind != RowFile {
			continue
		}
		if r.Path == path {
			after = true
			continue
		}
		if after && r.mark != core.Reviewed {
			u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: !u.State().Settings.ChangesPreviewOff})
			return
		}
	}
}

func (v *CommitView) markSelectionAndMoveOn(u *ShipView, wt core.Worktree) {
	rows := v.SelectedRows(wt)
	files := FilesOf(rows)
	v.markRows(u, wt, files, true)
	marked := map[string]bool{}
	for _, f := range files {
		marked[f.Path] = true
	}
	last := -1
	for i, r := range v.Rows {
		if v.Sel.Rows[r.Id] {
			last = i
		}
	}
	v.Sel.Clear()
	for _, r := range v.Rows[last+1:] {
		if r.Kind == RowFile && r.mark != core.Reviewed && !marked[r.Path] {
			u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: !u.State().Settings.ChangesPreviewOff})
			return
		}
	}
}

func (u *ShipView) Stats(added, deleted int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if added == 0 {
					return layout.Dimensions{}
				}
				return u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Done), "+"+Thousands(added)).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if deleted == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, "−"+Thousands(deleted)).Layout)
			}),
		)
	}
}

func (u *ShipView) Chip(gtx layout.Context, c *widget.Clickable, id, label string, on bool) layout.Dimensions {
	return u.ChipBox(gtx, c, id, on, func(gtx layout.Context, colour color.NRGBA) layout.Dimensions {
		return u.Label(theme.FontUI, theme.TextSizeSmall, colour, label).Layout(gtx)
	})
}

func (u *ShipView) ChipBox(gtx layout.Context, c *widget.Clickable, id string, on bool, content func(layout.Context, color.NRGBA) layout.Dimensions) layout.Dimensions {
	return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
		return u.chipFace(gtx, c, id, on, content)
	})
}

func (u *ShipView) chipFace(gtx layout.Context, c *widget.Clickable, id string, on bool, content func(layout.Context, color.NRGBA) layout.Dimensions) layout.Dimensions {
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(on).Add(gtx.Ops)
		colour := theme.TextDim
		if on {
			colour = theme.Text
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.ChipFace(gtx, gtx.Constraints.Min, on, c.Hovered(), u.Held(c, id))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return content(gtx, colour)
				})
			},
		)
	}))
}

func (u *ShipView) tickRow(wt core.Worktree, r changeRow, on bool) {
	cmd := core.TickChanges{WorktreeID: wt.ID, On: on}
	files := r.Files
	if r.Kind == RowFile {
		files = []gitdiff.File{r.File}
	}
	for _, f := range files {
		if review.LeftOut(wt.Changes, f) != "" {
			cmd.LeftOut = append(cmd.LeftOut, f.Path)
		} else {
			cmd.Paths = append(cmd.Paths, f.Path)
		}
	}
	u.Sink().Push(cmd)
}

func (u *ShipView) tickStepRow(card core.ApprovalCard, r changeRow, on bool) {
	step, ok := shipStepForRow(card, r.Id)
	if !ok || !card.Open() {
		return
	}
	files := r.Files
	if r.Kind == RowFile {
		files = []gitdiff.File{r.File}
	}
	cmd := core.TickStepFiles{CardID: card.ID, ItemID: step.ID, On: on}
	for _, f := range files {
		cmd.Paths = append(cmd.Paths, f.Path)
	}
	u.Sink().Push(cmd)
}

func (v *CommitView) messageBox(u *ShipView, gtx layout.Context, content layout.Widget) layout.Dimensions {
	edge := theme.BorderLight
	if gtx.Source.Focused(&v.Message) {
		edge = theme.Accent
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.AreaFace(gtx, gtx.Constraints.Min, edge)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return content(gtx)
			})
		},
	)
}

func (v *CommitView) form(u *ShipView, wt core.Worktree, ch gitdiff.Changes) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		committing := wt.Changes.Committing()
		if v.commit.Clicked(gtx) {
			u.ShareClick(keymap.CommitNow)
			v.request(u, wt, ch, false)
		}
		if v.commitPush.Clicked(gtx) {
			u.ShareClick(keymap.CommitAndPush)
			v.request(u, wt, ch, true)
		}
		if v.push.Clicked(gtx) {
			if why, _, _ := v.pushState(u, wt, ch); why == "" {
				u.ShareClick(keymap.Push)
				u.Sink().Push(core.RequestPush{WorktreeID: wt.ID})
			}
		}
		v.handleRun(u, gtx, wt)
		v.Message.ReadOnly = committing
		if v.amend.Update(gtx) {
			if committing {
				v.amend.Value = v.amendValue
			} else if v.amend.Value && strings.TrimSpace(v.Message.Text()) == "" && u.Changes() != nil {
				v.Message.SetText(u.Changes().HeadMessage(wt.ID))
			}
			v.pushMessage(u, wt)
		}
		for {
			if _, ok := v.Message.Update(gtx); !ok {
				break
			}
			v.pushMessage(u, wt)
		}
		added, deleted := 0, 0
		for _, f := range ch.Files {
			if review.Ticked(wt.Changes, f) {
				added += max(f.Added, 0)
				deleted += max(f.Deleted, 0)
			}
		}
		hidden := u.State().Settings.CommitFormHidden
		if v.formFold.Clicked(gtx) {
			u.Sink().Push(core.SetCommitFormHidden{Hidden: !hidden})
		}
		summary := func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(v.foldButton(u, hidden)), kit.Hspace(theme.PadSmall)}
			if hidden {
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Commit").Layout))
			} else {
				children = append(children,
					layout.Rigid(u.Checkbox("commit:amend", &v.amend, "Amend")),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						v.historyMenu.Area.Activation = pointer.ButtonPrimary
						v.historyMenu.Area.AbsolutePosition = true
						v.history.Clicked(gtx)
						return v.historyMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
							return u.ActionTip(gtx, "commit:history", "Commit Message History", "", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.IconButton(gtx, &v.history, "commit:history", u.Icons().History, v.historyMenu.Area.Active(), 22)
							})
						}, func() []menus.MenuItem { return v.historyItems(u) })
					}),
				)
			}
			if u.State().Settings.ChangesStaged {
				n := stagedFiles(ch)
				children = append(children, kit.Hspace(theme.PadSmall), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, stagedSummary(n))
						l.MaxLines = 1
						return kit.LabelledBox(fmt.Sprintf("commit:staged:%d", n), l.Layout)(gtx)
					})
				}))
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			}
			children = append(children, kit.Hspace(theme.PadSmall), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.tickedLine(gtx, TickedForms(tickedCount(wt, ch), len(ch.Files), tickedNew(wt, ch), v.hiddenTicked), v.hiddenTicked, added, deleted)
				})
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}
		if hidden {
			return layout.Inset{Left: theme.PadSmall, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, summary)
		}
		return layout.Inset{Left: theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(summary),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(120)
					gtx.Constraints.Max.Y = gtx.Dp(120)
					return v.messageBox(u, gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(theme.PadSmall+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = gtx.Constraints.Max
							if v.FocusMessage {
								if gtx.Source.Focused(&v.Message) {
									v.FocusMessage = false
								} else {
									gtx.Execute(key.FocusCmd{Tag: &v.Message})
								}
							}
							u.TextField(&v.Message, uiview.AreaCommit)
							es := u.Editor(&v.Message, "Commit message")
							es.Font = theme.FontUI
							es.TextSize = theme.TextSize
							es.Color = theme.Text
							es.HintColor = theme.TextFaint
							es.SelectionColor = theme.TextSelection
							return u.Area("field:commit-message", es.Layout)(gtx)
						})
					})
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.runRows(u, gtx, wt)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.buttons(u, gtx, wt, ch)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.commitNote(gtx, wt.ID)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.draftNote(gtx, wt)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.notFinishedNote(gtx, wt)
				}),
			)
		})
	}
}

func (u *ShipView) draftNote(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	ch := wt.Changes
	if !ch.FromAgent() {
		return layout.Dimensions{}
	}
	if _, ok := u.State().ShipCardOf(wt.ID); !ok {
		return layout.Dimensions{}
	}
	who := ch.By
	if who == "" {
		who = "the agent"
	}
	text := "The draft is " + who + "'s proposal, on its Ship tab: a commit made here is that step done."
	if ch.EditedByUser() {
		text = "The draft is " + who + "'s proposal with your changes, on its Ship tab: a commit made here is that step done."
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 0
		return u.Area("commit-draft-note", l.Layout)(gtx)
	})
}

func (v *CommitView) foldButton(u *ShipView, hidden bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ic, tip := u.Icons().Expanded, "Hide Commit Message"
		if hidden {
			ic, tip = u.Icons().Collapsed, "Show Commit Message"
		}
		return u.Tipped(gtx, "tip:commit:form-fold", tip, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.formFold, "commit:form-fold", ic, false, 22)
		})
	}
}

type commitNoter interface {
	CommitNote(worktreeID core.ID) (text string, amber bool)
}

func (u *ShipView) commitNote(gtx layout.Context, wt core.ID) layout.Dimensions {
	n, ok := u.Changes().(commitNoter)
	if !ok {
		return layout.Dimensions{}
	}
	text, amber := n.CommitNote(wt)
	if text == "" {
		return layout.Dimensions{}
	}
	col := theme.TextDim
	if amber {
		col = uiview.SbAmber()
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, col, text)
		l.MaxLines = 0
		return u.Area("commit-note", l.Layout)(gtx)
	})
}

func (u *ShipView) notFinishedNote(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	text := u.State().NotFinished(wt, gtx.Now, "")
	if text == "" {
		return layout.Dimensions{}
	}
	inTurn := slices.ContainsFunc(u.State().Agents, func(ag core.Agent) bool { return ag.WorktreeID == wt.ID && ag.InTurn() })
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Area("commit:not-finished", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						d := gtx.Dp(theme.DotSmall)
						pt := image.Pt(d, d)
						if inTurn {
							kit.FillEllipse(gtx, image.Rectangle{Max: pt}, theme.StatusColor(core.Working))
						} else {
							u.Strokes.Ellipse(gtx, pt, 1.5, theme.StatusColor(core.Working))
						}
						return layout.Dimensions{Size: pt}
					})
				}),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
			)
		})(gtx)
	})
}

func (u *ShipView) tickedLine(gtx layout.Context, forms []string, hidden, added, deleted int) layout.Dimensions {
	id := fmt.Sprintf("commit:ticked-hidden:%d", hidden)
	room := gtx.Constraints.Max.X
	label := func(text string) layout.Widget {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 1
		return kit.LabelledBox(id, l.Layout)
	}
	full := forms[0] + " ·"
	rec := op.Record(gtx.Ops)
	stats := u.Stats(added, deleted)(gtx)
	rec.Stop()
	if u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, full)+gtx.Dp(theme.PadSmall)+stats.Size.X <= room {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(label(full)),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Stats(added, deleted)),
		)
	}
	for _, form := range forms {
		if u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, form) <= room {
			return label(form)(gtx)
		}
	}
	return layout.Dimensions{}
}

func TickedForms(n, total, fresh, hidden int) []string {
	files, count := fmt.Sprintf("%d of %d files", n, total), kit.Plural(n, "file", "files")
	var news, hid string
	if fresh > 0 {
		news = fmt.Sprintf(", %d new", fresh)
	}
	if hidden > 0 {
		hid = fmt.Sprintf(", %d hidden", hidden)
	}
	var forms []string
	for _, f := range []string{files + news + hid, files + hid, files, count} {
		if !slices.Contains(forms, f) {
			forms = append(forms, f)
		}
	}
	return forms
}

func stagedFiles(ch gitdiff.Changes) int {
	n := 0
	for _, f := range ch.Files {
		if f.Staged {
			n++
		}
	}
	return n
}

func stagedSummary(n int) string {
	if n == 0 {
		return "Nothing is staged"
	}
	return "Commit takes the " + kit.Plural(n, "staged file", "staged files")
}

func (v *CommitView) historyItems(u *ShipView) []menus.MenuItem {
	msgs := u.State().Settings.CommitMessages
	if len(msgs) == 0 {
		return []menus.MenuItem{{Id: "no-history", Label: "No previous messages", Disabled: true}}
	}
	items := make([]menus.MenuItem, 0, len(msgs))
	for i, m := range msgs {
		m := m
		first, _, _ := strings.Cut(m, "\n")
		items = append(items, menus.MenuItem{Id: fmt.Sprintf("history-%d", i), Label: uiview.Truncate(first, 60), Action: func() {
			v.Message.SetText(m)
		}})
	}
	return items
}

func (v *CommitView) syncForm(u *ShipView, wt core.Worktree, ok bool) {
	if !ok {
		return
	}
	if v.messageWT != wt.ID || (wt.Changes.Message != v.messageText && v.Message.Text() == v.messageText) {
		v.messageWT, v.messageText = wt.ID, wt.Changes.Message
		v.Message.SetText(wt.Changes.Message)
	}
	if v.amendWT != wt.ID || (wt.Changes.Amend != v.amendValue && v.amend.Value == v.amendValue) {
		v.amendWT, v.amendValue = wt.ID, wt.Changes.Amend
		v.amend.Value = wt.Changes.Amend
	}
}

func (v *CommitView) pushMessage(u *ShipView, wt core.Worktree) {
	text := v.Message.Text()
	if text == v.messageText && v.amend.Value == v.amendValue {
		return
	}
	v.messageText, v.amendValue = text, v.amend.Value
	u.Sink().Push(core.SetCommitMessage{WorktreeID: wt.ID, Message: text, Amend: v.amend.Value})
}

func (v *CommitView) fileMenu(u *ShipView, wt core.Worktree, r changeRow) []menus.MenuItem {
	untracked := r.File.Kind == gitdiff.Untracked
	items := []menus.MenuItem{
		{Id: "show-diff", Label: "Show Diff", Hint: u.Hint(keymap.ShowDiff), Of: keymap.ShowDiff, Action: func() {
			u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: true})
		}},
		{Id: "open-in-editor", Label: "Jump to Source", Action: func() {
			u.OpenSource(wt.ID, r.Path, 0, 0)
		}},
		{Id: "copy-path", Label: "Copy Path", Action: func() { u.SetPendingCopy(r.Path) }},
		menus.Separator(),
	}
	items = append(items, u.GitItems(wt, "", []gitdiff.File{r.File})...)
	if untracked {
		items = append(items, u.IgnoreItems(wt, []string{r.Path})...)
	}
	items = append(items, u.MoveFilesItem("move-to-worktree", wt, []string{r.Path}), u.MoveIntoFilesItem("move-into-worktree", wt, []string{r.Path}))
	items = append(items, menus.Separator())
	items = append(items, u.MarkItems(r.Path, r.score, v.markChange)...)
	items = append(items, menus.Separator(), menus.MenuItem{Id: "refresh", Label: "Refresh", Hint: u.Hint(keymap.RefreshChanges), Of: keymap.RefreshChanges, Action: func() {
		u.Sink().Push(core.RefreshChanges{WorktreeID: wt.ID})
	}})
	return items
}

func (v *CommitView) markChange() uiview.MarkChange {
	files := make([]gitdiff.File, 0, len(v.files))
	for _, f := range v.files {
		files = append(files, f)
	}
	return uiview.MarkChange{Files: files, Scores: v.Insights.Scores}
}

func (v *CommitView) TreeMenu(u *ShipView, wt core.Worktree) []menus.MenuItem {
	if !u.State().GitOf(wt.ID) {
		return NeedsGitAll(core.Space{NoGit: true}, v.gitTreeMenu(u, wt))
	}
	return v.gitTreeMenu(u, wt)
}

func (v *CommitView) gitTreeMenu(u *ShipView, wt core.Worktree) []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "expand-all", Label: "Expand All", Hint: u.Hint(keymap.ExpandAll), Of: keymap.ExpandAll, Action: func() { v.FoldAll(wt.ID, false) }},
		{Id: "collapse-all", Label: "Collapse All", Hint: u.Hint(keymap.CollapseAll), Of: keymap.CollapseAll, Action: func() { v.FoldAll(wt.ID, true) }},
		menus.Separator(),
		{Id: "refresh", Label: "Refresh", Hint: u.Hint(keymap.RefreshChanges), Of: keymap.RefreshChanges, Action: func() {
			u.Sink().Push(core.RefreshChanges{WorktreeID: wt.ID})
		}},
	}
}

func (u *ShipView) Rollback(wt core.Worktree, files []gitdiff.File) {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	if len(paths) == 0 {
		return
	}
	u.Sink().Push(core.ChangesAction{WorktreeID: wt.ID, Action: core.ActionRollback, Paths: paths, DeleteUntracked: true})
}

func (u *ShipView) RollbackSelected(wt core.Worktree) {
	if files := u.SelectedCommitFiles(wt); len(files) > 0 {
		u.Rollback(wt, files)
	}
}

func (u *ShipView) SelectedCommitFiles(wt core.Worktree) []gitdiff.File {
	if u.Commit.Sel.Active(string(wt.ID)) {
		return FilesOf(u.Commit.SelectedRows(wt))
	}
	for _, r := range u.Commit.Rows {
		if r.Kind == RowFile && r.Path == wt.Changes.Selected {
			return []gitdiff.File{r.File}
		}
		if r.Kind != RowFile && r.Id == wt.Changes.Selected {
			return r.Files
		}
	}
	return nil
}

func (u *ShipView) IgnoreItems(wt core.Worktree, paths []string) []menus.MenuItem {
	push := func(action core.ChangesActionKind) func() {
		return func() { u.Sink().Push(core.ChangesAction{WorktreeID: wt.ID, Action: action, Paths: paths}) }
	}
	none := ""
	if len(paths) == 0 {
		none = "no unversioned file"
	}
	return []menus.MenuItem{
		menus.MenuItem{Id: "add-to-gitignore", Label: "Add to .gitignore", Hint: u.Hint(keymap.AddToGitignore), Of: keymap.AddToGitignore, Action: push(core.ActionIgnore)}.Unless(none),
		menus.MenuItem{Id: "ignore-for-me", Label: "Ignore for Me", Hint: u.Hint(keymap.IgnoreForMe), Of: keymap.IgnoreForMe, Action: push(core.ActionExclude)}.Unless(none),
	}
}

func (v *CommitView) selectedRow(wt core.Worktree) (int, bool) {
	for i, r := range v.Rows {
		if (r.Kind == RowFile && r.Path == wt.Changes.Selected) || (r.Kind != RowFile && r.Id == wt.Changes.Selected) {
			return i, true
		}
	}
	return 0, false
}

const CommitList = "commit"

func (v *CommitView) rowButton(u *ShipView, st *changeRowState, c *widget.Clickable, name string) {
	if v.Ship != nil {
		return
	}
	u.ListRowButton(CommitList, c, name, st.cursor)
}

func (v *CommitView) parentRow(i int) (int, bool) {
	for j := i - 1; j >= 0; j-- {
		if v.Rows[j].depth < v.Rows[i].depth {
			return j, true
		}
	}
	return 0, false
}

func (v *CommitView) goFrom(u *ShipView, wt core.Worktree, cur int, has bool, step int, shift bool) {
	owner := string(wt.ID)
	next := cur + step
	if !has {
		next = 0
		if step < 0 {
			next = len(v.Rows) - 1
		}
	}
	next = min(max(next, 0), len(v.Rows)-1)
	r := v.Rows[next]
	if shift {
		lead := ""
		if has {
			lead = v.Rows[cur].Id
		}
		v.Sel.Extend(owner, lead, v.rowIDs(), r.Id)
	} else {
		v.Sel.Reset(owner, r.Id)
	}
	if r.Kind == RowFile {
		u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: !u.State().Settings.ChangesPreviewOff, Browse: true})
	} else {
		u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Id})
	}
	v.List.List.ScrollTo(next)
}

func (u *ShipView) StepCommit(step int) bool {
	wt, ok := u.DockWorktree()
	if !ok || len(u.Commit.Rows) == 0 {
		return false
	}
	v := &u.Commit
	cur, has := v.selectedRow(wt)
	if has && (step < 0 && cur == 0 || step > 0 && cur == len(v.Rows)-1) {
		return true
	}
	v.goFrom(u, wt, cur, has, step, false)
	return true
}

func (u *ShipView) NavigateCommit(e key.Event, buttons bool) bool {
	wt, ok := u.DockWorktree()
	if !ok || len(u.Commit.Rows) == 0 {
		return false
	}
	v := &u.Commit
	cur, has := v.selectedRow(wt)
	owner := string(wt.ID)
	if e.Name == "A" && e.Modifiers.Contain(keymap.Shortcut()) {
		v.Sel.All(owner, v.rowIDs())
		return true
	}
	shift := e.Modifiers.Contain(key.ModShift)
	if !shift && e.Modifiers != 0 {
		return false
	}
	move := func(step int) { v.goFrom(u, wt, cur, has, step, shift) }
	switch e.Name {
	case key.NameUpArrow:
		move(-1)
	case key.NameDownArrow:
		move(1)
	case key.NameLeftArrow, key.NameRightArrow:
		if shift || !has {
			return false
		}
		r := v.Rows[cur]
		group := r.Kind != RowFile && r.Kind != rowMore
		switch {
		case e.Name == key.NameRightArrow && group && r.folded, e.Name == key.NameRightArrow && r.Kind == rowMore:
			v.foldRow(wt.ID, r, false)
		case e.Name == key.NameRightArrow:
			return buttons && u.EnterRowButtons(CommitList)
		case group && !r.folded:
			v.foldRow(wt.ID, r, true)
		default:
			up, ok := v.parentRow(cur)
			if !ok {
				return false
			}
			cur = up - 1
			move(1)
		}
	case key.NameReturn:
		if !has {
			return false
		}
		if r := v.Rows[cur]; r.Kind == RowFile {
			u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: true})
			u.SetFocusArea(uiview.AreaPane)
			u.SetFocusedTab("")
		} else {
			v.foldRow(wt.ID, r, !r.folded && r.Kind != rowMore)
		}
	default:
		return false
	}
	return true
}

const NoFileInCommit = "No file selected in the Commit tree"

func (u *ShipView) ToggleTickWhy() string {
	wt, ok := u.DockWorktree()
	if u.State().Settings.ChangesStaged {
		return "The Commit window shows what is staged: its files have no boxes to tick"
	}
	if _, has := u.Commit.selectedRow(wt); !ok || !has && !u.Commit.Sel.Active(string(wt.ID)) {
		return NoFileInCommit
	}
	return ""
}

func (u *ShipView) ToggleSelectedTick() {
	wt, ok := u.DockWorktree()
	if !ok || u.State().Settings.ChangesStaged {
		return
	}
	if v := &u.Commit; v.Sel.Active(string(wt.ID)) {
		files := FilesOf(v.SelectedRows(wt))
		all := true
		for _, f := range files {
			if !review.Ticked(wt.Changes, f) {
				all = false
			}
		}
		u.tickRow(wt, changeRow{Kind: rowDir, Files: files}, !all)
		return
	}
	if i, has := u.Commit.selectedRow(wt); has {
		r := u.Commit.Rows[i]
		u.tickRow(wt, r, !r.ticked || r.partial)
	}
}

func (v *CommitView) nameMarks(r changeRow) []int {
	switch r.Kind {
	case RowFile:
		return v.filter.Marks(r.Path, r.label)
	case rowDir:
		if r.Path != "" && !r.tier {
			return v.filter.Marks(strings.TrimSuffix(r.Path, "/"), r.label)
		}
	}
	return nil
}

func (u *ShipView) stepCommitMatch(step int, open bool) {
	wt, ok := u.DockWorktree()
	if !ok {
		return
	}
	v := &u.Commit
	var at []int
	cur := -1
	for i, r := range v.Rows {
		if r.Kind != RowFile {
			continue
		}
		if r.Path == wt.Changes.Selected {
			cur = len(at)
		}
		at = append(at, i)
	}
	if len(at) == 0 {
		return
	}
	next := cur + step
	if cur == -1 {
		next = 0
		if step < 0 {
			next = len(at) - 1
		}
	}
	next = min(max(next, 0), len(at)-1)
	r := v.Rows[at[next]]
	v.Sel.Reset(string(wt.ID), r.Id)
	v.List.List.ScrollTo(at[next])
	if open {
		u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: true})
		u.SetFocusArea(uiview.AreaPane)
		u.SetFocusedTab("")
		return
	}
	u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: r.Path, Open: !u.State().Settings.ChangesPreviewOff, Browse: true})
}

func (u *ShipView) StepFile(step int) {
	wt, ok := u.State().ActiveWorktree()
	if !ok {
		return
	}
	var files []changeRow
	for _, r := range u.Commit.Rows {
		if r.Kind == RowFile {
			files = append(files, r)
		}
	}
	if len(files) == 0 {
		return
	}
	cur := -1
	for i, r := range files {
		if r.Path == wt.Changes.Selected {
			cur = i
		}
	}
	next := min(max(cur+step, 0), len(files)-1)
	if cur == -1 {
		next = 0
	}
	u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: files[next].Path, Open: true})
}

func (u *ShipView) HasFilesToStep(wt core.Worktree) bool {
	if src, _, ok := u.TreeSourceFor(wt); ok {
		v := u.ReviewOf(src)
		return len(v.Files) > 0 && v.Src == src
	}
	return slices.ContainsFunc(u.Commit.Rows, func(r changeRow) bool { return r.Kind == RowFile })
}

func (v *CommitView) fileToolsInput(u *ShipView, gtx layout.Context, ft *FileTools, at fileToolsAt) {
	if ft.refresh.Clicked(gtx) && at.ok && !at.step {
		u.ShareClick(keymap.RefreshChanges)
		u.Sink().Push(core.RefreshChanges{WorktreeID: at.wt.ID})
	}
	if ft.rollback.Clicked(gtx) && at.ok && !at.step {
		u.ShareClick(keymap.RollbackSelected)
		u.RollbackSelected(at.wt)
	}
	if ft.expandAll.Clicked(gtx) && at.ok {
		u.ShareClick(keymap.ExpandAll)
		at.fold(false)
	}
	if ft.collapseAll.Clicked(gtx) && at.ok {
		u.ShareClick(keymap.CollapseAll)
		at.fold(true)
	}
	if ft.search.Clicked(gtx) && at.ok && at.filter != nil {
		u.ShareClick(keymap.FilterFiles)
		if !at.step {
			u.SetFocusArea(uiview.AreaCommit)
			u.SetLastToolWindow(uiview.TwCommit)
		}
		at.filter.Show()
	}
	if ft.sortPath.Clicked(gtx) {
		u.Sink().Push(core.SetChangesSort{Sort: core.ChangesByPath})
	}
	if ft.sortImportance.Clicked(gtx) {
		u.Sink().Push(core.SetChangesSort{Sort: core.ChangesByImportance})
	}
	if ft.backToChanges.Clicked(gtx) {
		u.Sink().Push(core.SetChangesView{Staged: false})
	}
}
