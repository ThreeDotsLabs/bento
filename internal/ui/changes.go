package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ChangesSource interface {
	Changes(worktreeID core.ID) (gitdiff.Changes, bool)
	Diff(worktreeID core.ID, path string) (gitdiff.FileDiff, bool)
	HeadMessage(worktreeID core.ID) string
	Insights(worktreeID core.ID) (review.Insights, bool)
}

type changesLoader interface {
	ChangesLoading(worktreeID core.ID) bool
}

func (u *UI) changesLoading(wt core.ID) bool {
	l, ok := u.changes.(changesLoader)
	return ok && l.ChangesLoading(wt)
}

func (u *UI) SetChangesSource(s ChangesSource) { u.changes = s }

type changeRowKind int

const (
	rowGroup changeRowKind = iota
	rowDir
	rowFile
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
	id           string
	kind         changeRowKind
	group        changeGroup
	depth        int
	label        string
	path         string
	file         gitdiff.File
	files        []gitdiff.File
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

func (v *commitView) shipOf(r *changeRow) shipRowInfo {
	if v.ship == nil || v.ship.info == nil {
		return shipRowInfo{}
	}
	if in := v.ship.info[r.id]; in != nil {
		return *in
	}
	return shipRowInfo{}
}

func (v *commitView) shipSet(r *changeRow) *shipRowInfo {
	t := v.ship
	if t.info == nil {
		t.info = map[string]*shipRowInfo{}
	}
	in := t.info[r.id]
	if in == nil {
		in = &shipRowInfo{}
		t.info[r.id] = in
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
	menu   menu
	tip    tooltip
	seen   int
}

type commitView struct {
	list   widget.List
	rows   []changeRow
	states map[string]*changeRowState
	frame  int
	folded map[core.ID]map[string]bool

	tools               fileTools
	stepTools           map[string]*fileTools
	reveal              string
	locating            string
	insights            review.Insights
	hasInsight          bool
	amend               widget.Bool
	history             widget.Clickable
	historyMenu         menu
	message             widget.Editor
	commit, commitPush  widget.Clickable
	run                 commitRunView
	formFold            widget.Clickable
	emptyMenu           menu
	messageWT           core.ID
	messageText         string
	amendWT             core.ID
	amendValue          bool
	sel                 treeSelection
	focusMessage        bool
	guard               hideGuard
	byImp               bool
	inPlace             bool
	plan                foldPlan
	files               map[string]gitdiff.File
	buf                 commitBuild
	filter              *treeFilter
	shown, total        int
	hiddenKind          map[string]hideKind
	under               hiddenUnder
	hidden, hiddenMatch hiddenFiles
	hideOf              hiddenFiles
	hiddenTicked        int
	search              widget.Clickable
	ship                *shipTree
	gid                 string
	foldsGen, shipGen   int
}

func (v *commitView) state(id string) *changeRowState {
	if v.states == nil {
		v.states = map[string]*changeRowState{}
	}
	st, ok := v.states[id]
	if !ok {
		st = &changeRowState{}
		v.states[id] = st
	}
	st.seen = v.frame
	return st
}

func (v *commitView) isFolded(wt core.ID, dir string) bool {
	return v.folded[wt][dir] && !v.filter.active()
}

func (v *commitView) opened(wt core.ID, key string) bool {
	return v.folded[wt][key] || v.filter.active()
}

func (u *UI) commitFilter(wt core.ID) *treeFilter {
	return u.treeFilterFor("commit:" + string(wt))
}

func (v *commitView) setFolded(wt core.ID, dir string, folded bool) {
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

func (v *commitView) foldRow(wt core.ID, r changeRow, fold bool) {
	switch {
	case r.kind == rowMore:
		if !fold {
			v.setFolded(wt, "all:"+r.copiesOf, true)
		}
	case r.openKey != "":
		v.setFolded(wt, r.openKey, !fold)
		if !fold && strings.HasPrefix(r.id, "hidden") {
			v.reveal = r.id
		}
		if strings.HasPrefix(r.id, "ship:noreview:in:") {
			v.reveal = "ship:noreview"
		}
	default:
		v.setFolded(wt, r.id, fold)
	}
}

func (v *commitView) byImportance(u *UI, n int) bool {
	switch u.state.Settings.ChangesSort {
	case core.ChangesByPath:
		return false
	case core.ChangesByImportance:
		return true
	}
	return u.state.Settings.Review.GroupsByImportance(n)
}

func (v *commitView) markOf(u *UI, wt core.Worktree, p string) core.MarkState {
	return effectiveMark(wt.Review.Mark(p, v.insights.Hashes[p]), v.insights.Scores[p], u.state.Settings.Review)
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

func (v *commitView) buildRows(u *UI, wt core.Worktree, ch gitdiff.Changes) []changeRow {
	staged := u.state.Settings.ChangesStaged
	v.insights, v.hasInsight = review.Insights{}, false
	if u.changes != nil {
		v.insights, v.hasInsight = u.changes.Insights(wt.ID)
	}
	v.byImp = v.byImportance(u, len(ch.Files))
	v.filter = u.commitFilter(wt.ID)
	v.inPlace = !v.byImp || u.state.Settings.Review.KeepInPlace || v.filter.active()
	v.shown, v.total, v.hiddenTicked = 0, 0, 0
	v.hidden, v.hiddenMatch, v.hideOf = hiddenFiles{}, hiddenFiles{}, hiddenFiles{}
	if v.hiddenKind == nil {
		v.hiddenKind, v.under = map[string]hideKind{}, hiddenUnder{}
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
	v.plan = planFolds(paths, v.insights.Scores)
	hide := u.state.Settings.ChangesHide()
	v.guard.begin()
	groups := &v.buf.groups
	for g := range groups {
		groups[g] = groups[g][:0]
	}
	for _, f := range ch.Files {
		if !staged && review.LeftOut(wt.Changes, f) != "" {
			v.total++
			if v.filter.match(f.Path) {
				v.shown++
				groups[groupLeftOut] = append(groups[groupLeftOut], f)
			}
			continue
		}
		mark, sc := wt.Review.Mark(f.Path, v.insights.Hashes[f.Path]), v.insights.Scores[f.Path]
		v.hideOf.add(kindOf(mark, false, sc))
		if k := hiddenAs(hide, mark, false, sc, 0); k != hideNone {
			v.guard.hid(f.Path)
			v.hiddenKind[f.Path] = k
			v.under.add(f.Path)
			v.hidden.add(k)
			if review.Ticked(wt.Changes, f) {
				v.hiddenTicked++
			}
			if v.filter.active() && v.filter.match(f.Path) {
				v.hiddenMatch.add(k)
			}
			continue
		}
		v.total++
		if !v.filter.match(f.Path) {
			continue
		}
		v.shown++
		if !v.inPlace && v.plan.out[f.Path] {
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
		head := changeRow{id: "group:" + g.title(), kind: rowGroup, group: g, label: g.title(), files: files}
		head.ticked, head.partial = v.tickOf(wt, files)
		if g == groupLeftOut {
			head.count = plural(len(files), "file", "files")
			head.openKey = "open:" + head.id
			head.folded = !v.opened(wt.ID, head.openKey) && !v.filter.active()
		} else {
			head.folded = v.isFolded(wt.ID, head.id)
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

func (v *commitView) hiddenRows(u *UI, wt core.Worktree, ch gitdiff.Changes, staged bool) []changeRow {
	if v.hidden.total() == 0 {
		return nil
	}
	filtering := v.filter.active()
	var byKind [hideKinds][]gitdiff.File
	var all []gitdiff.File
	for _, f := range ch.Files {
		if k := v.hiddenKind[f.Path]; k != hideNone && v.filter.match(f.Path) {
			byKind[k] = append(byKind[k], f)
		}
	}
	for _, k := range hideChipKinds {
		all = append(all, byKind[k.kind]...)
	}
	if len(all) == 0 {
		return nil
	}
	header := func(id, label string, depth int, files []gitdiff.File) changeRow {
		r := changeRow{id: id, kind: rowDir, group: groupChanges, depth: depth, label: label, files: files, openKey: "open:" + id}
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
	head.count = hiddenLabel(len(all), v.hidden.total(), filtering, "file", "files")
	head.folded = head.folded && v.shown > 0
	rows := []changeRow{head}
	if head.folded {
		return rows
	}
	reason := func(r changeRow, files []gitdiff.File, total int) {
		if len(files) == 0 {
			return
		}
		r.count = hiddenLabel(len(files), total, filtering, "file", "files")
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
	for _, k := range hideChipKinds {
		files := byKind[k.kind]
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		label, rule, made := hiddenReason(k.kind, paths, v.insights.Scores)
		r := header("hidden:"+k.id, label, 1, files)
		r.reason, r.madeOf = rule, made
		if rule == "" {
			r.icon = u.icons.eye
		}
		reason(r, files, v.hidden[k.kind])
	}
	return rows
}

func (v *commitView) noReviewFiles() []gitdiff.File {
	var out []gitdiff.File
	for _, p := range v.plan.foldedPaths() {
		if v.hiddenKind[p] != hideNone {
			continue
		}
		out = append(out, v.files[p])
	}
	return out
}

func (v *commitView) noReviewRows(u *UI, wt core.Worktree, g changeGroup, files []gitdiff.File) []changeRow {
	if len(files) == 0 {
		return nil
	}
	head := changeRow{id: "noreview:" + g.title(), kind: rowDir, group: g, depth: 1, label: review.TierNoReview.String(), files: files, tier: true, noReview: true}
	head.openKey = "open:" + head.id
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
		for _, p := range v.plan.folded[rule] {
			if in[p] {
				fs, ps = append(fs, v.files[p]), append(ps, p)
			}
		}
		if len(fs) == 0 {
			continue
		}
		r := changeRow{id: fmt.Sprintf("reason:%s:%s", g.title(), rule), kind: rowDir, group: g, depth: 2, label: rule.Label(), files: fs, reason: rule, madeOf: madeOf(rule, ps, v.insights.Scores)}
		r.openKey = "open:" + r.id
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

func (v *commitView) withCopyRows(u *UI, wt core.Worktree, rows []changeRow) []changeRow {
	if v.inPlace || len(v.plan.copies) == 0 {
		return rows
	}
	var out []changeRow
	for _, r := range rows {
		out = append(out, r)
		var copies []string
		for _, c := range v.plan.copies[r.path] {
			if v.hiddenKind[c] == hideNone {
				copies = append(copies, c)
			}
		}
		if r.kind != rowFile || len(copies) == 0 {
			continue
		}
		head := changeRow{id: "copies:" + r.path, kind: rowDir, group: r.group, depth: r.depth + 1, label: copiesLabel(len(copies), r.path), copiesOf: r.path}
		head.openKey = "open:" + head.id
		for _, c := range copies {
			head.files = append(head.files, v.files[c])
		}
		head.ticked, head.partial = v.tickOf(wt, head.files)
		head.folded = !v.opened(wt.ID, head.openKey)
		out = append(out, head)
		if head.folded {
			continue
		}
		shown := copies
		if !v.folded[wt.ID]["all:"+head.id] && len(copies) > copyRows+1 {
			shown = copies[:copyRows]
		}
		for _, c := range shown {
			cr := v.fileRow(u, wt, r.group, v.files[c], r.depth+2, distinctPath(c, r.path))
			cr.copyRow = true
			out = append(out, cr)
		}
		if len(shown) < len(copies) {
			out = append(out, changeRow{id: "more:" + r.path, kind: rowMore, group: r.group, depth: r.depth + 2, label: fmt.Sprintf("%d more copies…", len(copies)-len(shown)), copiesOf: head.id})
		}
	}
	return out
}

func (v *commitView) fileRow(u *UI, wt core.Worktree, g changeGroup, f gitdiff.File, depth int, label string) changeRow {
	r := changeRow{id: v.gid + "file:" + f.Path, kind: rowFile, group: g, depth: depth, label: label, path: f.Path, file: f, added: f.Added, deleted: f.Deleted}
	r.ticked, r.partial = v.tickOf(wt, []gitdiff.File{f})
	r.score, r.hasScore = v.insights.Scores[f.Path]
	r.mark = wt.Review.Mark(f.Path, v.insights.Hashes[f.Path])
	if r.mark == core.NotReviewed && autoReviewed(r.score, u.state.Settings.Review) {
		r.mark, r.autoReviewed = core.Reviewed, true
	}
	r.tag, r.tagAccent = fileTag(r.score, v.inPlace)
	r.dim = r.score.Fold != ""
	switch {
	case g == groupLeftOut:
		r.tag, r.tagAccent, r.dim = leftOutTag(review.LeftOut(wt.Changes, f), f.Size), false, true
	case f.Kind == gitdiff.Untracked && u.notCommitted(wt.ID, f.Path):
		r.tag, r.tagAccent = notCommittedTag, true
	}
	return r
}

func (v *commitView) tierRows(rows []changeRow, u *UI, wt core.Worktree, g changeGroup, files []gitdiff.File) []changeRow {
	tierOf := func(f gitdiff.File) review.Tier {
		t := review.TierNormal
		if sc, ok := v.insights.Scores[f.Path]; ok {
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
			if pa, pb := v.insights.Scores[a.Path].Points, v.insights.Scores[b.Path].Points; pa != pb {
				return cmp.Compare(pb, pa)
			}
			return strings.Compare(a.Path, b.Path)
		})
		head := changeRow{id: v.gid + fmt.Sprintf("tier:%s:%d", g.title(), t), kind: rowDir, group: g, depth: 1, label: t.String(), files: fs, tier: true}
		head.ticked, head.partial = v.tickOf(wt, fs)
		head.folded = v.isFolded(wt.ID, head.id)
		rows = append(rows, head)
		if head.folded {
			continue
		}
		paths, points := v.buf.tierPaths[:0], v.buf.tierPoints[:0]
		for _, f := range fs {
			paths, points = append(paths, f.Path), append(points, v.insights.Scores[f.Path].Points)
		}
		v.buf.tierPaths, v.buf.tierPoints = paths, points
		for _, dg := range groupByDir(paths, points, true) {
			depth := 2
			if dg.dir != "" {
				files := v.buf.cut(len(dg.files))
				for _, i := range dg.files {
					files = append(files, fs[i])
				}
				dir := changeRow{id: v.gid + fmt.Sprintf("tierdir:%s:%d:%s/", g.title(), t, dg.dir), kind: rowDir, group: g, depth: 2, label: shortDir(dg.dir), path: dg.dir + "/", files: files}
				dir.ticked, dir.partial = v.tickOf(wt, files)
				dir.added, dir.deleted = lineCounts(files)
				dir.folded = v.isFolded(wt.ID, dir.id)
				if v.ship != nil && len(files) >= shipFoldFrom {
					dir.openKey = "open:" + dir.id
					dir.folded = !v.opened(wt.ID, dir.openKey)
				}
				rows = append(rows, dir)
				if dir.folded {
					continue
				}
				depth = 3
			}
			for _, i := range dg.files {
				rows = append(rows, v.fileRow(u, wt, g, fs[i], depth, path.Base(fs[i].Path)))
			}
		}
	}
	return rows
}

func (v *commitView) dirRows(u *UI, wt core.Worktree, g changeGroup, files []gitdiff.File, prefix string, depth int) []changeRow {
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
		r := changeRow{id: v.gid + "dir:" + dir, kind: rowDir, group: g, depth: depth, label: label, path: dir, files: n.files, hiddenUnder: v.under.of(dir)}
		r.ticked, r.partial = v.tickOf(wt, n.files)
		r.added, r.deleted = lineCounts(n.files)
		r.folded = v.isFolded(wt.ID, r.id)
		if tag, ok := v.allFolded(n.files); ok {
			r.dim, r.tag, r.openKey = true, tag, "open:"+r.id
			r.folded = !v.opened(wt.ID, r.openKey)
		} else if v.ship != nil && len(n.files) >= shipFoldFrom {
			r.openKey = "open:" + r.id
			r.folded = !v.opened(wt.ID, r.openKey)
		}
		rows = append(rows, r)
		if !r.folded {
			rows = append(rows, v.dirRows(u, wt, g, n.files, dir, depth+1)...)
		}
	}
	return rows
}

func (v *commitView) allFolded(files []gitdiff.File) (string, bool) {
	if len(files) == 0 {
		return "", false
	}
	tag := ""
	for i, f := range files {
		sc := v.insights.Scores[f.Path]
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

func (v *commitView) tickOf(wt core.Worktree, files []gitdiff.File) (ticked, partial bool) {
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

func (v *commitView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.frame++
		sweepRowStates(v.states, v.frame)
		wt, hasWorktree := u.dockWorktree()
		v.syncForm(u, wt, hasWorktree)
		at := v.windowTools(u, wt, hasWorktree)
		v.fileToolsInput(u, gtx, &v.tools, at)
		toolbar := func(gtx layout.Context) layout.Dimensions {
			return v.toolIcons(u, gtx, &v.tools, at)
		}
		if sp, ok := u.activeNoGit(); ok && hasWorktree {
			return u.toolWindow(gtx, "Commit", areaCommit, toolbar, func(gtx layout.Context) layout.Dimensions {
				return u.noGitWindow(gtx, "commit:no-git", sp)
			})
		}
		return u.toolWindow(gtx, "Commit", areaCommit, toolbar, func(gtx layout.Context) layout.Dimensions {
			if !hasWorktree {
				return u.emptyHint(gtx, "Open a worktree to see its changes.")
			}
			var ch gitdiff.Changes
			loaded := false
			if u.changes != nil {
				ch, loaded = u.changes.Changes(wt.ID)
			}
			flt := u.commitFilter(wt.ID)
			u.treeFilterInput(gtx, flt, treeFilterNav{step: func(n int) { u.stepCommitMatch(n, false) }, open: func() { u.stepCommitMatch(0, true) }})
			v.rows = v.buildRows(u, wt, ch)
			if v.locating != "" {
				v.unfoldTo(u, wt, ch, v.locating)
				v.locating = ""
			}
			if v.reveal != "" {
				for i, r := range v.rows {
					if r.id == v.reveal {
						v.list.List.ScrollTo(i)
					}
				}
				v.reveal = ""
			}
			v.guard.end(string(wt.ID), gtx.Now)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(v.sortRow(u, &v.tools, v.windowTools(u, wt, hasWorktree), nil)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutTreeFilter(gtx, flt, "commit", areaCommit, filterCount(v.shown, v.total, "files"), flt.active() && v.shown == 0)
				}),
				layout.Flexed(1, labelledBox("commit:tree-area", func(gtx layout.Context) layout.Dimensions {
					switch {
					case !loaded:
						return u.loadingHint(gtx, "Reading changes…")
					case len(ch.Files) == 0:
						return v.emptyMenu.layout(u, gtx, u.area("commit:tree", func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = gtx.Constraints.Max
							return u.emptyHint(gtx, "No changes.")
						}), v.treeMenu(u, wt))
					case flt.active() && v.shown == 0 && v.hiddenMatch.total() == 0:
						return u.treeFilterEmpty(gtx, flt, "commit")
					}
					return layoutList(gtx, &v.list.List, len(v.rows), func(gtx layout.Context, i int) layout.Dimensions {
						return v.layoutRow(u, gtx, wt, v.rows[i])
					})
				})),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.treeFilterFoot(gtx, flt, "commit")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.batchRow(gtx, wt, &u.review.batch.commitRow, "commit:batch")
				}),
				layout.Rigid(hline(theme.Border)),
				layout.Rigid(v.form(u, wt, ch)),
			)
		})
	}
}

func (u *UI) setCommitHide(k hideKind, on bool) {
	switch k {
	case hideReviewed:
		u.sink.Push(core.SetHideReviewed{On: on})
	case hideGenerated:
		u.sink.Push(core.SetHideGenerated{On: on})
	case hideIdentical:
		u.sink.Push(core.SetHideIdentical{On: on})
	}
}

func (u *UI) frontChange(wt core.Worktree) string {
	if tab, ok := u.state.ActiveTab(); ok {
		if pane := tab.Active(); pane.Kind == core.PaneEditor && !pane.Scratch {
			return pane.Path
		}
	}
	if core.SelectedFile(wt.Changes.Selected) {
		return wt.Changes.Selected
	}
	return ""
}

func (v *commitView) selectOpened(u *UI, gtx layout.Context, wt core.Worktree) {
	u.focusToolWindow(gtx, twCommit)
	p := u.frontChange(wt)
	if _, changed := v.files[p]; !changed {
		return
	}
	if f := u.commitFilter(wt.ID); f.open {
		f.close()
	}
	if wt.Changes.Selected != p {
		u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: p})
	}
	v.sel.reset(string(wt.ID), "file:"+p)
	v.locating = p
}

func (v *commitView) unfoldTo(u *UI, wt core.Worktree, ch gitdiff.Changes, p string) {
	for range 64 {
		over := -1
		for i, r := range v.rows {
			if r.kind == rowFile && r.path == p {
				pos := v.list.List.Position
				if i < pos.First || i >= pos.First+pos.Count-1 {
					v.list.List.ScrollTo(max(i-3, 0))
				}
				return
			}
			if over < 0 && r.folded && slices.ContainsFunc(r.files, func(f gitdiff.File) bool { return f.Path == p }) {
				over = i
			}
		}
		if over < 0 {
			return
		}
		if r := v.rows[over]; r.openKey != "" {
			v.setFolded(wt.ID, r.openKey, true)
		} else {
			v.setFolded(wt.ID, r.id, false)
		}
		v.rows = v.buildRows(u, wt, ch)
	}
}

func (v *commitView) foldAll(wt core.ID, fold bool) { v.foldAllUnder(wt, "", fold) }

func (v *commitView) layoutRow(u *UI, gtx layout.Context, wt core.Worktree, r changeRow) layout.Dimensions {
	st := v.state(r.id)
	read, hasRead := shipReadFile{}, false
	if v.ship != nil && r.kind == rowFile {
		read, hasRead = v.ship.read.file(v.shipOf(&r).seg)
		if hasRead {
			r.mark = read.mark
		}
	}
	ticked := st.tick.Clicked(gtx)
	folded := st.fold.Clicked(gtx)
	eyed := st.dirEye.Clicked(gtx)
	fileEyed := st.eye.Clicked(gtx)
	_, clicked := st.click.Update(gtx)
	mods, pressed := u.pressedNow(gtx, &st.click)
	inner := ticked || folded || eyed || fileEyed || st.tick.Hovered() || st.fold.Hovered() || st.eye.Hovered() || st.dirEye.Hovered()
	chosen := (pressed || clicked && !endedPress(gtx, &st.click)) && !inner && r.kind != rowMore
	double := chosen && pressed && mods == 0 && u.pressCount(gtx, "change:"+r.id) == 2
	if (ticked || eyed || fileEyed) && v.guard.holds(gtx.Now) {
		ticked, eyed, fileEyed, chosen = false, false, false, false
	}
	owner := string(wt.ID)
	if chosen {
		switch {
		case mods.Contain(key.ModShortcut):
			v.sel.toggle(owner, v.leadID(wt), r.id)
			if !v.sel.rows[r.id] {
				chosen = false
				if next, ok := v.firstSelected(); ok && v.leadID(wt) == r.id {
					u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: next.selectKey()})
				}
			}
		case mods.Contain(key.ModShift):
			v.sel.extend(owner, v.leadID(wt), v.rowIDs(), r.id)
		default:
			v.sel.reset(owner, r.id)
		}
	}
	if chosen && v.ship != nil {
		v.shipChoose(u, wt, r, double)
		chosen = false
	}
	switch {
	case fileEyed && hasRead:
		u.shipSetReviewed(wt, []shipReadFile{read}, read.mark != core.Reviewed)
	case eyed && v.ship != nil:
		files := v.ship.read.filesUnder(r)
		u.shipSetReviewed(wt, files, v.headerMarks(u, wt, r.files, r) != marksAll)
	case fileEyed:
		if !r.autoReviewed {
			on := r.mark != core.Reviewed
			v.markRows(u, wt, []gitdiff.File{r.file}, on)
			if on && r.path == wt.Changes.Selected {
				v.moveOnFrom(u, wt, r.path)
			}
		}
	case eyed:
		files := r.files
		v.markRows(u, wt, files, v.headerMarks(u, wt, files, r) != marksAll)
	case ticked:
		if v.ship != nil {
			u.tickStepRow(v.ship.card, r, !r.ticked || r.partial)
		} else {
			u.tickRow(wt, r, !r.ticked || r.partial)
		}
	case folded:
		v.foldRow(wt.ID, r, !r.folded)
	case clicked && r.kind == rowMore:
		v.setFolded(wt.ID, "all:"+r.copiesOf, true)
	case chosen:
		u.focusToolWindow(gtx, twCommit)
		switch {
		case r.kind == rowFile:
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: double || !u.state.Settings.ChangesPreviewOff})
		case double:
			v.foldRow(wt.ID, r, !r.folded)
		default:
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.id})
		}
	}
	selected := (r.kind == rowFile && wt.Changes.Selected == r.path) || (r.kind != rowFile && wt.Changes.Selected == r.id)
	if v.ship != nil {
		selected = r.id == v.ship.litID
	}
	multi := v.sel.has(owner, r.id)
	id := r.id
	hot := selected || st.click.Hovered() || st.eye.Hovered() || st.dirEye.Hovered()
	bars := v.roomForBars(u, gtx)
	spare := !bars && !hot
	content := func(gtx layout.Context) layout.Dimensions {
		quiet := colour{}
		if r.kind == rowFile {
			quiet = rowTint(r.score.Kind)
		}
		return u.treeRowQuiet(gtx, &st.click, "change:"+id, selected, multi, areaCommit, quiet, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			indent := theme.PadSmall + unit.Dp(r.depth)*theme.Indent
			return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{}
				chevron := func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(theme.IconChevron)
					if r.kind == rowFile || r.kind == rowMore || v.ship != nil && strings.HasPrefix(r.id, "ship:srow:") {
						return layout.Dimensions{Size: image.Pt(px, px)}
					}
					ic := u.icons.expanded
					if r.folded {
						ic = u.icons.collapsed
					}
					return st.fold.Layout(gtx, labelled("change-fold:"+id, func(gtx layout.Context) layout.Dimensions {
						return smallIcon(gtx, ic, theme.IconChevron)
					}))
				}
				children = append(children, layout.Rigid(chevron), hspace(theme.PadSmall))
				if r.kind != rowMore && (v.ship == nil && !u.state.Settings.ChangesStaged || v.ship != nil && !v.shipOf(&r).noTick) {
					children = append(children,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							ic := u.icons.unchecked
							colour := theme.TextFaint
							switch {
							case r.partial:
								ic, colour = u.icons.mixed, theme.Accent
							case r.ticked:
								ic, colour = u.icons.checked, theme.Accent
							}
							return st.tick.Layout(gtx, labelled("change-tick:"+id, func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, ic, 16, colour)
							}))
						}),
						hspace(theme.PadSmall),
					)
				}
				var ic *widget.Icon
				switch {
				case r.icon != nil:
					ic = r.icon
				case r.kind == rowFile && r.copyRow:
					ic = u.icons.copies
				case r.kind == rowFile:
					ic = nil
				case r.reason != "":
					ic = u.ruleIcon(r.reason)
				case r.kind == rowDir && !r.tier && r.copiesOf == "":
					ic = u.icons.folder
				}
				if r.kind == rowFile && u.busy(core.PathBusyKey(wt.ID, r.path)) {
					children = append(children,
						layout.Rigid(labelledBox("change-busy:"+r.path, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(theme.IconInline)
							return u.spinner(theme.Accent)(gtx)
						})),
						hspace(theme.PadSmall),
					)
				} else if r.kind == rowFile && !r.copyRow {
					children = append(children,
						layout.Rigid(u.fileIcon(r.path, r.path, theme.IconInline)),
						hspace(theme.PadSmall),
					)
					if hasRead && read.unread {
						children = append(children, layout.Rigid(u.unreadDot("change-unread:"+id)), hspace(theme.PadSmall))
					}
					if d := &u.diff; d.wt == wt.ID && d.path == r.path && d.pr == 0 && !d.branch && d.hasUnseen() {
						children = append(children, layout.Rigid(u.unseenDot("change-unseen:"+r.path)), hspace(theme.PadSmall))
					}
				} else if ic != nil {
					iconColour := theme.TextDim
					if r.dim || r.copyRow {
						iconColour = theme.TextFaint
					}
					children = append(children,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, ic, theme.IconInline, iconColour)
						}),
						hspace(theme.PadSmall),
					)
				}
				if v.ship != nil && r.kind != rowFile && (r.folded || shipCommitGroup(r)) && v.ship.read.rowUnread(r) {
					children = append(children, layout.Rigid(u.unreadDot("change-unread:"+id)), hspace(theme.PadSmall))
				}
				labelFont, labelSize, labelColour := theme.FontUI, theme.TextSize, theme.Text
				switch {
				case r.kind == rowMore:
					labelSize, labelColour = theme.TextSizeSmall, theme.Accent
				case r.copiesOf != "":
					labelSize, labelColour = theme.TextSizeSmall, theme.TextDim
				case r.dim || r.copyRow:
					labelColour = theme.TextFaint
				case r.tier:
					labelFont = theme.FontUIBold
					labelColour = map[string]colour{"Review first": theme.Accent, "Normal": theme.TextDim, "Low": theme.TextDim}[r.label]
					if r.noReview || r.label == "Low" {
						labelFont, labelColour = theme.FontUIMedium, theme.TextDim
					}
				case r.kind == rowGroup:
					labelFont = theme.FontUIBold
				case r.kind == rowFile && r.file.Kind == gitdiff.Untracked && r.group == groupUnversioned:
					labelColour = theme.TextDim
				case r.kind == rowFile && (r.file.Kind == gitdiff.Added || r.file.Kind == gitdiff.Untracked):
					labelColour = theme.StatusColor(core.Done)
				case r.kind == rowFile && r.file.Kind == gitdiff.Deleted:
					labelColour = theme.Danger
				}
				if labelColour == (colour{}) {
					labelColour = theme.TextDim
				}
				tag := shortTag(r.tag, !bars)
				children = append(children,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								name := func(gtx layout.Context) layout.Dimensions {
									l := u.label(labelFont, labelSize, labelColour, r.label)
									l.MaxLines = 1
									return drawMarked(gtx, l, v.nameMarks(r))
								}
								if info := v.shipOf(&r); info.tip != "" {
									text := r.label
									name = func(gtx layout.Context) layout.Dimensions {
										return u.titleTip(gtx, "change-title:"+id, info.tip, u.area("change-title:"+id, func(gtx layout.Context) layout.Dimensions {
											l := u.label(labelFont, labelSize, labelColour, u.keepEnd(gtx, labelFont, labelSize, text, info.short, info.lead))
											l.MaxLines = 1
											return l.Layout(gtx)
										}))
									}
								}
								after := func(gtx layout.Context) layout.Dimensions {
									switch {
									case r.kind == rowFile && r.flat && path.Dir(r.path) != ".":
										dirColour := theme.TextDim
										if labelColour == theme.TextFaint {
											dirColour = theme.TextFaint
										}
										return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, dirColour, path.Dir(r.path)).Layout)
									case r.kind == rowFile, r.kind == rowMore, r.copiesOf != "":
										return layout.Dimensions{}
									case r.count != "":
										ink := theme.TextDim
										if v.ship != nil && v.shipOf(&r).warn {
											ink = theme.Batch
										}
										return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, ink, r.count).Layout)
									}
									return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, plural(len(r.files), "file", "files")).Layout)
								}
								tagged := func(gtx layout.Context) layout.Dimensions {
									return u.treeTag(gtx, "change-tag:"+id+":"+r.tag, tag, r.tagAccent)
								}
								if v.ship == nil {
									return labelThen(gtx, name, after, tagged)
								}
								return labelThen(gtx, name, after, tagged, func(gtx layout.Context) layout.Dimensions {
									if v.shipOf(&r).who == "" {
										return layout.Dimensions{}
									}
									return u.treeTag(gtx, "change-who:"+id, v.shipOf(&r).who, false)
								}, func(gtx layout.Context) layout.Dimensions {
									if v.shipOf(&r).note == "" {
										return layout.Dimensions{}
									}
									ink := theme.TextDim
									if v.shipOf(&r).warn {
										ink = theme.Batch
									}
									note := v.shipOf(&r).note
									l := u.label(theme.FontUI, theme.TextSizeSmall, ink, note)
									l.MaxLines = 1
									return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.textTip(gtx, "change-note:"+id, note, u.area("change-note:"+id, l.Layout))
									})
								})
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if r.madeOf == "" {
									return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
								}
								return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.madeOf)
									l.MaxLines = 1
									return layout.Inset{Left: theme.PadSmall}.Layout(gtx, l.Layout)
								})
							}),
						)
					}),
					hspace(theme.PadSmall),
				)
				shelf := r.group == groupLeftOut
				switch {
				case v.shipOf(&r).noMarks && r.kind == rowFile:
					wtID, p := wt.ID, r.path
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.fileComments(gtx, wtID, core.ThreadContext{}, p)
						})
					}))
				case v.shipOf(&r).noMarks:
				case r.kind == rowFile && !shelf:
					children = append(children, layout.Rigid(v.rowMarks(u, wt, st, r, spare, bars)))
				case r.kind != rowFile && len(r.files) > 0 && !shelf:
					marks := v.headerMarks(u, wt, r.files, r)
					if !spare {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.hiddenHint(gtx, "change-hidden:"+id, r.hiddenUnder)
						}))
					}
					if !spare || marks != marksNone {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.headerEye(gtx, &st.dirEye, "change-reviewed-dir:"+id, marks, st.click.Hovered() || st.dirEye.Hovered())
							})
						}))
					}
				}
				if (r.added > 0 || r.deleted > 0) && (!spare || r.kind == rowGroup) && !shelf {
					children = append(children, layout.Rigid(u.stats(r.added, r.deleted)))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		})
	}
	switch {
	case v.ship != nil && (v.shipOf(&r).noTick || v.shipOf(&r).commit != ""):
		return st.menu.layoutLazy(u, gtx, content, func() []menuItem { return v.shipRowMenu(u, wt, r) })
	case multi:
		return st.menu.layoutLazy(u, gtx, content, func() []menuItem { return v.selectionMenu(u, wt) })
	case r.kind == rowFile && v.ship != nil:
		return st.menu.layoutLazy(u, gtx, content, func() []menuItem { return v.shipDraftMenu(u, wt, r) })
	case r.kind == rowFile:
		return st.menu.layoutLazy(u, gtx, content, func() []menuItem { return v.fileMenu(u, wt, r) })
	}
	return st.menu.layoutLazy(u, gtx, content, func() []menuItem { return v.headerMenu(u, gtx, wt, r) })
}

func (v *commitView) rowIDs() []string {
	ids := make([]string, len(v.rows))
	for i, r := range v.rows {
		ids[i] = r.id
	}
	return ids
}

func (v *commitView) firstSelected() (changeRow, bool) {
	for _, r := range v.rows {
		if v.sel.rows[r.id] {
			return r, true
		}
	}
	return changeRow{}, false
}

func (r changeRow) selectKey() string {
	if r.kind == rowFile {
		return r.path
	}
	return r.id
}

func (v *commitView) leadID(wt core.Worktree) string {
	if i, ok := v.selectedRow(wt); ok {
		return v.rows[i].id
	}
	return ""
}

func (v *commitView) selectedRows(wt core.Worktree) []changeRow {
	owner := string(wt.ID)
	var out []changeRow
	if v.sel.active(owner) {
		for _, r := range v.rows {
			if v.sel.rows[r.id] {
				out = append(out, r)
			}
		}
		return out
	}
	if i, ok := v.selectedRow(wt); ok {
		out = append(out, v.rows[i])
	}
	return out
}

func filesOf(rows []changeRow) []gitdiff.File {
	seen := map[string]bool{}
	var out []gitdiff.File
	add := func(f gitdiff.File) {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f)
		}
	}
	for _, r := range rows {
		if r.kind == rowFile {
			add(r.file)
			continue
		}
		for _, f := range r.files {
			add(f)
		}
	}
	return out
}

func (v *commitView) headerMarks(u *UI, wt core.Worktree, files []gitdiff.File, r changeRow) markState {
	n, of := 0, len(files)
	if v.ship != nil {
		under := v.ship.read.filesUnder(r)
		for _, f := range under {
			if f.mark == core.Reviewed {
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
		return marksNone
	case n == of:
		return marksAll
	}
	return marksSome
}

func (v *commitView) markRows(u *UI, wt core.Worktree, files []gitdiff.File, on bool) {
	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	var targets []markTarget
	for _, p := range v.plan.withCopies(paths) {
		targets = append(targets, markTarget{key: p, hash: v.insights.Hashes[p]})
	}
	u.markMany(wt, targets, on)
}

func (v *commitView) staleTip(u *UI, wt core.Worktree, path string) string {
	const plain = "Changed since you reviewed it"
	m, ok := wt.Review.MarkFor(path)
	if !ok || len(m.Hunks) == 0 || u.changes == nil {
		return plain
	}
	d, ok := u.changes.Diff(wt.ID, path)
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

func (v *commitView) selectionMenu(u *UI, wt core.Worktree) []menuItem {
	rows := v.selectedRows(wt)
	files := filesOf(rows)
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	items := []menuItem{
		{id: "selection-head", label: plural(len(files), "file", "files") + " selected", disabled: true},
		separator(),
		{id: "selection-mark-reviewed", label: "Mark as Reviewed", hint: u.hint(keymap.MarkReviewed), action: func() { v.markRows(u, wt, files, true) }},
		{id: "selection-mark-not-reviewed", label: "Mark as Not Reviewed", action: func() { v.markRows(u, wt, files, false) }},
		u.markSelectionItem(paths, v.markChange),
		separator(),
	}
	if !u.state.Settings.ChangesStaged {
		items = append(items, menuItem{id: "selection-include", label: "Include in Commit", hint: u.hint(keymap.ToggleTicked), action: func() { u.toggleSelectedTick() }})
	}
	items = append(items, u.moveFilesItem("selection-move", wt, paths), u.moveIntoFilesItem("selection-move-into", wt, paths))
	items = append(items, u.gitItems(wt, "selection", files)...)
	return append(items, menuItem{id: "selection-copy-paths", label: "Copy Paths", action: func() { u.pendingCopy = joinPaths(paths) }})
}

func (v *commitView) headerMenu(u *UI, gtx layout.Context, wt core.Worktree, r changeRow) []menuItem {
	if v.ship != nil {
		return append(v.shipSeenItems(u, wt, r), v.commitHeaderMenu(u, gtx, wt, r)...)
	}
	return v.commitHeaderMenu(u, gtx, wt, r)
}

func (v *commitView) commitHeaderMenu(u *UI, gtx layout.Context, wt core.Worktree, r changeRow) []menuItem {
	files := r.files
	state := v.headerMarks(u, wt, files, r)
	mark := func() { v.markRows(u, wt, files, true) }
	unmark := func() { v.markRows(u, wt, files, false) }
	git := func(prefix string) []menuItem {
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		return append(u.gitItems(wt, prefix, files), u.moveFilesItem(prefix+"-move-to-worktree", wt, paths), u.moveIntoFilesItem(prefix+"-move-into-worktree", wt, paths), separator())
	}
	rest := v.treeMenu(u, wt)
	switch {
	case len(files) == 0:
		return rest
	case r.tier:
		return headerMenu("tier", fmt.Sprintf("All in “%s”", r.label), len(files), state != marksNone, mark, unmark, append(git("tier"), rest...)...)
	case r.reason != "":
		return u.ruleMenu(gtx, r.reason, headerMenu("group", "All", len(files), state != marksNone, mark, unmark)...)
	case r.kind == rowGroup || r.copiesOf != "":
		return headerMenu("group", "All", len(files), state != marksNone, mark, unmark, append(git("group"), rest...)...)
	}
	return headerMenu("dir", "Directory", len(files), state != marksNone, mark, unmark,
		append(append(git("dir"), u.shellHereItem(wt, r.path), u.finderItem(wt, r.path), menuItem{id: "dir-copy-path", label: "Copy Path", action: func() { u.pendingCopy = strings.TrimSuffix(r.path, "/") }},
			u.markDirectoryItem(r.path, v.markChange), separator()), rest...)...)
}

func (v *commitView) rowMarks(u *UI, wt core.Worktree, st *changeRowState, r changeRow, spare, bars bool) layout.Widget {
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
					fillRoundRect(gtx, image.Pt(px, px), c, px/2)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !r.hasScore || r.score.Fold != "" || !v.byImp || !bars {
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
					return u.fileComments(gtx, wt.ID, core.ThreadContext{}, r.path)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !r.hasScore || spare {
					return layout.Dimensions{}
				}
				return u.scoreHover(gtx, &st.tip, &st.links, r.path, r.score, r.mark, v.markChange, marks)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if spare && r.mark == core.NotReviewed {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					eye := func(gtx layout.Context) layout.Dimensions {
						return st.eye.Layout(gtx, labelled("change-reviewed:"+r.path, func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.eye, theme.IconInline, u.markColour(r.mark, st.click.Hovered() || st.eye.Hovered()))
						}))
					}
					if r.mark != core.Stale {
						return eye(gtx)
					}
					return u.tipped(gtx, "tip:stale:"+r.path, v.staleTip(u, wt, r.path), eye)
				})
			}),
			hspace(theme.PadSmall),
		)
	}
}

func (u *UI) roomForBars() bool { return u.sideOf(twCommit).width(u) >= barsFrom }

const barsFrom unit.Dp = 340

func (v *commitView) roomForBars(u *UI, gtx layout.Context) bool {
	if v.ship != nil {
		return gtx.Metric.PxToDp(gtx.Constraints.Max.X) >= barsFrom
	}
	return u.roomForBars()
}

func (u *UI) markColour(mark core.MarkState, hovered bool) colour {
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

func kindColour(k review.Kind) colour {
	switch k {
	case review.KindSource:
		return theme.Accent
	case review.KindTest:
		return theme.StatusColor(core.Done)
	}
	return theme.TextFaint
}

func rowTint(k review.Kind) colour {
	switch k {
	case review.KindTest:
		return theme.RowQuietTest
	case review.KindGenerated:
		return theme.RowQuiet
	}
	return colour{}
}

func quietKindLabel(k review.Kind) (string, bool) {
	switch k {
	case review.KindTest:
		return "Test", true
	case review.KindGenerated:
		return "Generated", true
	}
	return "", false
}

func (u *UI) fileKind(wt core.Worktree, src fileSource, path string) review.Kind {
	var ins review.Insights
	switch {
	case src.branch && u.branches != nil:
		ins, _ = u.branches.BranchInsights(wt.ID)
	case src.number > 0 && u.pulls != nil:
		ins, _ = u.pulls.PRInsights(wt.ID, src.number)
	case u.changes != nil:
		ins, _ = u.changes.Insights(wt.ID)
	}
	if sc, ok := ins.Scores[path]; ok {
		return sc.Kind
	}
	return review.KindOf(path)
}

type hoverLinks struct {
	always, rules, notGenerated widget.Clickable
}

func (u *UI) scoreHover(gtx layout.Context, tip *tooltip, links *hoverLinks, path string, sc review.Score, mark core.MarkState, change func() markChange, w layout.Widget) layout.Dimensions {
	if links.always.Clicked(gtx) {
		u.alwaysReview(path)
	}
	if links.notGenerated.Clicked(gtx) {
		u.markNotGenerated(path, change())
	}
	if links.rules.Clicked(gtx) {
		u.openReviewSettings()
	}
	dims := u.hoverArea(gtx, tip, labelledBox("score:"+path, w))
	if !tip.showing(gtx.Now) || u.modal() != "" {
		return dims
	}
	box := func(gtx layout.Context) layout.Dimensions {
		return u.scoreTooltip(gtx, path, sc, mark)
	}
	if sc.Fold == "" && len(sc.Lowered) == 0 {
		u.tooltipBox(gtx, "tooltip:score:"+path, dims.Size, tipRight, 320, box)
		return dims
	}
	u.stickyTooltipBox(gtx, tip, "tooltip:score:"+path, dims.Size, tipRight, 340, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(box),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if sc.Kind == review.KindGenerated {
							return u.link(gtx, &links.notGenerated, "hover-not-generated:"+path, "Mark as not generated…")
						}
						return u.link(gtx, &links.always, "hover-always:"+path, "Always review this file")
					}),
					hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &links.rules, "hover-rules:"+path, "Review rules…")
					}),
				)
			}),
		)
	})
	return dims
}

func (u *UI) importanceBar(gtx layout.Context, sc review.Score) layout.Dimensions {
	lit := min(5, (sc.Points+1)/2)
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
		fillRectAt(gtx, image.Rect(i*(w+gap), 0, i*(w+gap)+w, h), c)
	}
	return layout.Dimensions{Size: image.Pt(5*w+4*gap, h)}
}

func (u *UI) scoreTooltip(gtx layout.Context, p string, sc review.Score, mark core.MarkState) layout.Dimensions {
	title := fmt.Sprintf("%s · score %d · %s", path.Base(p), sc.Points, sc.Tier)
	if sc.Fold != "" {
		title = path.Base(p) + " · " + review.TierNoReview.String()
	}
	small := func(c colour, text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.label(theme.FontUI, theme.TextSizeSmall, c, text).Layout(gtx)
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout),
		vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(theme.DotSmall)
					fillRoundRect(gtx, image.Pt(px, px), kindColour(sc.Kind), px/2)
					return layout.Dimensions{Size: image.Pt(px, px)}
				}),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, kindText(sc.Kind)).Layout),
			)
		}),
		vspace(theme.PadSmall),
	}
	switch {
	case sc.Fold == review.RuleIdentical:
		children = append(children, small(theme.TextDim, "Identical to "+sc.CopyOf+": the same hunks, line numbers aside. Reviewed with it."))
	case sc.Fold != "":
		children = append(children, small(theme.TextDim, sc.Fold.Label()+": "+sc.Why))
	case sc.Copies > 0:
		children = append(children,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Accent, fmt.Sprintf("Identical change in %d files.", sc.Copies+1)).Layout),
			small(theme.TextDim, fmt.Sprintf("Same hunks, line numbers aside. The first file by path stands for the group; marking it reviewed marks all %d. The size rank counts the change once.", sc.Copies+1)),
			vspace(theme.PadSmall),
		)
	}
	if sc.Always != "" {
		children = append(children, small(theme.StatusColor(core.Done), "Always reviewed: "+sc.Always), vspace(theme.PadSmall))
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
			children = append(children, small(c, signed(reason.Points)+" "+reason.Text))
		}
		if len(sc.Lowered) > 0 && sc.Why != "" {
			children = append(children, vspace(theme.PadSmall), small(theme.TextDim, sc.Why))
		}
	}
	switch mark {
	case core.Reviewed:
		text := "Reviewed"
		if sc.Fold != "" {
			text = "Counts as reviewed"
		}
		children = append(children, vspace(theme.PadSmall), small(theme.StatusColor(core.Done), text))
	case core.Stale:
		children = append(children, vspace(theme.PadSmall), small(theme.StatusColor(core.Working), "Changed since you reviewed it"))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func signed(n int) string {
	if n < 0 {
		return fmt.Sprintf("−%d", -n)
	}
	return fmt.Sprintf("+%d", n)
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

func (u *UI) markSelectedReviewed() {
	if u.overview.filesAction(u, keymap.MarkReviewed) {
		return
	}
	if v, wt, card, ok := u.shipTabView(); ok && v == core.ShipViewChanges && shipTabOpen(card) && u.shipChangesAction(keymap.MarkReviewed, wt) {
		return
	}
	wt, ok := u.dockWorktree()
	if !ok || wt.Changes.Selected == "" {
		return
	}
	v := &u.commit
	if v.sel.active(string(wt.ID)) {
		v.markSelectionAndMoveOn(u, wt)
		return
	}
	sel := wt.Changes.Selected
	if !core.SelectedFile(sel) {
		return
	}
	if autoReviewed(v.insights.Scores[sel], u.state.Settings.Review) && wt.Review.Mark(sel, v.insights.Hashes[sel]) == core.NotReviewed {
		return
	}
	on := wt.Review.Mark(sel, v.insights.Hashes[sel]) != core.Reviewed
	v.markRows(u, wt, []gitdiff.File{{Path: sel}}, on)
	if !on {
		return
	}
	v.moveOnFrom(u, wt, sel)
}

func (v *commitView) moveOnFrom(u *UI, wt core.Worktree, path string) {
	after := false
	for _, r := range v.rows {
		if r.kind != rowFile {
			continue
		}
		if r.path == path {
			after = true
			continue
		}
		if after && r.mark != core.Reviewed {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: !u.state.Settings.ChangesPreviewOff})
			return
		}
	}
}

func (v *commitView) markSelectionAndMoveOn(u *UI, wt core.Worktree) {
	rows := v.selectedRows(wt)
	files := filesOf(rows)
	v.markRows(u, wt, files, true)
	marked := map[string]bool{}
	for _, f := range files {
		marked[f.Path] = true
	}
	last := -1
	for i, r := range v.rows {
		if v.sel.rows[r.id] {
			last = i
		}
	}
	v.sel.clear()
	for _, r := range v.rows[last+1:] {
		if r.kind == rowFile && r.mark != core.Reviewed && !marked[r.path] {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: !u.state.Settings.ChangesPreviewOff})
			return
		}
	}
}

func (u *UI) stats(added, deleted int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if added == 0 {
					return layout.Dimensions{}
				}
				return u.label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Done), fmt.Sprintf("+%d", added)).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if deleted == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, fmt.Sprintf("−%d", deleted)).Layout)
			}),
		)
	}
}

func (u *UI) chip(gtx layout.Context, c *widget.Clickable, id, label string, on bool) layout.Dimensions {
	return u.chipBox(gtx, c, id, on, func(gtx layout.Context, colour color.NRGBA) layout.Dimensions {
		return u.label(theme.FontUI, theme.TextSizeSmall, colour, label).Layout(gtx)
	})
}

func (u *UI) chipBox(gtx layout.Context, c *widget.Clickable, id string, on bool, content func(layout.Context, color.NRGBA) layout.Dimensions) layout.Dimensions {
	return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(on).Add(gtx.Ops)
		colour := theme.TextDim
		if on {
			colour = theme.Text
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				switch held := u.held(c, id); {
				case on:
					fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(10))
				default:
					if held || c.Hovered() {
						fillRoundRect(gtx, gtx.Constraints.Min, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, true), gtx.Dp(10))
					}
					u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.BorderLight, gtx.Dp(10))
				}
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

func (u *UI) tickRow(wt core.Worktree, r changeRow, on bool) {
	cmd := core.TickChanges{WorktreeID: wt.ID, On: on}
	files := r.files
	if r.kind == rowFile {
		files = []gitdiff.File{r.file}
	}
	for _, f := range files {
		if review.LeftOut(wt.Changes, f) != "" {
			cmd.LeftOut = append(cmd.LeftOut, f.Path)
		} else {
			cmd.Paths = append(cmd.Paths, f.Path)
		}
	}
	u.sink.Push(cmd)
}

func (u *UI) tickStepRow(card core.ApprovalCard, r changeRow, on bool) {
	step, ok := shipStepForRow(card, r.id)
	if !ok || !card.Open() {
		return
	}
	files := r.files
	if r.kind == rowFile {
		files = []gitdiff.File{r.file}
	}
	cmd := core.TickStepFiles{CardID: card.ID, ItemID: step.ID, On: on}
	for _, f := range files {
		cmd.Paths = append(cmd.Paths, f.Path)
	}
	u.sink.Push(cmd)
}

func (v *commitView) form(u *UI, wt core.Worktree, ch gitdiff.Changes) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		committing := wt.Changes.Committing()
		if v.commit.Clicked(gtx) {
			v.request(u, wt, ch, false)
		}
		if v.commitPush.Clicked(gtx) {
			v.request(u, wt, ch, true)
		}
		v.handleRun(u, gtx, wt)
		v.message.ReadOnly = committing
		if v.amend.Update(gtx) {
			if committing {
				v.amend.Value = v.amendValue
			} else if v.amend.Value && strings.TrimSpace(v.message.Text()) == "" && u.changes != nil {
				v.message.SetText(u.changes.HeadMessage(wt.ID))
			}
			v.pushMessage(u, wt)
		}
		for {
			if _, ok := v.message.Update(gtx); !ok {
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
		hidden := u.state.Settings.CommitFormHidden
		if v.formFold.Clicked(gtx) {
			u.sink.Push(core.SetCommitFormHidden{Hidden: !hidden})
		}
		summary := func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(v.foldButton(u, hidden)), hspace(theme.PadSmall)}
			if hidden {
				children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Commit").Layout))
			} else {
				children = append(children,
					layout.Rigid(u.checkbox("commit:amend", &v.amend, "Amend")),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						v.historyMenu.area.Activation = pointer.ButtonPrimary
						v.historyMenu.area.AbsolutePosition = true
						v.history.Clicked(gtx)
						return v.historyMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
							return u.actionTip(gtx, "commit:history", "Commit Message History", "", tipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.iconButton(gtx, &v.history, "commit:history", u.icons.history, v.historyMenu.area.Active(), 22)
							})
						}, func() []menuItem { return v.historyItems(u) })
					}),
				)
			}
			if u.state.Settings.ChangesStaged {
				n := stagedFiles(ch)
				children = append(children, hspace(theme.PadSmall), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, stagedSummary(n))
						l.MaxLines = 1
						return labelledBox(fmt.Sprintf("commit:staged:%d", n), l.Layout)(gtx)
					})
				}))
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			}
			children = append(children, hspace(theme.PadSmall), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.tickedLine(gtx, tickedForms(tickedCount(wt, ch), len(ch.Files), tickedNew(wt, ch), v.hiddenTicked), v.hiddenTicked, added, deleted)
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
				vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(120)
					gtx.Constraints.Max.Y = gtx.Dp(120)
					return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						return layout.UniformInset(theme.PadSmall+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = gtx.Constraints.Max
							if v.focusMessage {
								if gtx.Source.Focused(&v.message) {
									v.focusMessage = false
								} else {
									gtx.Execute(key.FocusCmd{Tag: &v.message})
								}
							}
							u.textField(&v.message, areaCommit)
							es := u.editor(&v.message, "Commit message")
							es.Font = theme.FontMono
							es.TextSize = theme.TextSizeMono
							es.Color = theme.Text
							es.HintColor = theme.TextFaint
							es.SelectionColor = theme.TextSelection
							return u.area("field:commit-message", es.Layout)(gtx)
						})
					})
				}),
				vspace(theme.Pad),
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

func (u *UI) draftNote(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	ch := wt.Changes
	if !ch.FromAgent() {
		return layout.Dimensions{}
	}
	if _, ok := u.state.ShipCardOf(wt.ID); !ok {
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
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 0
		return u.area("commit-draft-note", l.Layout)(gtx)
	})
}

const commitFormHeight unit.Dp = 220

func (v *commitView) foldButton(u *UI, hidden bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ic, tip := u.icons.expanded, "Hide Commit Message"
		if hidden {
			ic, tip = u.icons.collapsed, "Show Commit Message"
		}
		return u.tipped(gtx, "tip:commit:form-fold", tip, func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &v.formFold, "commit:form-fold", ic, false, 22)
		})
	}
}

type commitNoter interface {
	CommitNote(worktreeID core.ID) (text string, amber bool)
}

func (u *UI) commitNote(gtx layout.Context, wt core.ID) layout.Dimensions {
	n, ok := u.changes.(commitNoter)
	if !ok {
		return layout.Dimensions{}
	}
	text, amber := n.CommitNote(wt)
	if text == "" {
		return layout.Dimensions{}
	}
	col := theme.TextDim
	if amber {
		col = sbAmber()
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, col, text)
		l.MaxLines = 0
		return u.area("commit-note", l.Layout)(gtx)
	})
}

func (u *UI) notFinishedNote(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	text := u.state.NotFinished(wt, gtx.Now, "")
	if text == "" {
		return layout.Dimensions{}
	}
	inTurn := slices.ContainsFunc(u.state.Agents, func(ag core.Agent) bool { return ag.WorktreeID == wt.ID && ag.InTurn() })
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.area("commit:not-finished", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						d := gtx.Dp(theme.DotSmall)
						pt := image.Pt(d, d)
						if inTurn {
							fillEllipse(gtx, image.Rectangle{Max: pt}, theme.StatusColor(core.Working))
						} else {
							u.strokes.ellipse(gtx, pt, 1.5, theme.StatusColor(core.Working))
						}
						return layout.Dimensions{Size: pt}
					})
				}),
				hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
			)
		})(gtx)
	})
}

func (u *UI) tickedLine(gtx layout.Context, forms []string, hidden, added, deleted int) layout.Dimensions {
	id := fmt.Sprintf("commit:ticked-hidden:%d", hidden)
	room := gtx.Constraints.Max.X
	label := func(text string) layout.Widget {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 1
		return labelledBox(id, l.Layout)
	}
	full := forms[0] + " ·"
	rec := op.Record(gtx.Ops)
	stats := u.stats(added, deleted)(gtx)
	rec.Stop()
	if u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, full)+gtx.Dp(theme.PadSmall)+stats.Size.X <= room {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(label(full)),
			hspace(theme.PadSmall),
			layout.Rigid(u.stats(added, deleted)),
		)
	}
	for _, form := range forms {
		if u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, form) <= room {
			return label(form)(gtx)
		}
	}
	return layout.Dimensions{}
}

func tickedForms(n, total, fresh, hidden int) []string {
	files, count := fmt.Sprintf("%d of %d files", n, total), plural(n, "file", "files")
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
	return "Commit takes the " + plural(n, "staged file", "staged files")
}

func (v *commitView) historyItems(u *UI) []menuItem {
	msgs := u.state.Settings.CommitMessages
	if len(msgs) == 0 {
		return []menuItem{{id: "no-history", label: "No previous messages", disabled: true}}
	}
	items := make([]menuItem, 0, len(msgs))
	for i, m := range msgs {
		m := m
		first, _, _ := strings.Cut(m, "\n")
		items = append(items, menuItem{id: fmt.Sprintf("history-%d", i), label: truncate(first, 60), action: func() {
			v.message.SetText(m)
		}})
	}
	return items
}

func (v *commitView) syncForm(u *UI, wt core.Worktree, ok bool) {
	if !ok {
		return
	}
	if v.messageWT != wt.ID || (wt.Changes.Message != v.messageText && v.message.Text() == v.messageText) {
		v.messageWT, v.messageText = wt.ID, wt.Changes.Message
		v.message.SetText(wt.Changes.Message)
	}
	if v.amendWT != wt.ID || (wt.Changes.Amend != v.amendValue && v.amend.Value == v.amendValue) {
		v.amendWT, v.amendValue = wt.ID, wt.Changes.Amend
		v.amend.Value = wt.Changes.Amend
	}
}

func (v *commitView) pushMessage(u *UI, wt core.Worktree) {
	text := v.message.Text()
	if text == v.messageText && v.amend.Value == v.amendValue {
		return
	}
	v.messageText, v.amendValue = text, v.amend.Value
	u.sink.Push(core.SetCommitMessage{WorktreeID: wt.ID, Message: text, Amend: v.amend.Value})
}

func (v *commitView) fileMenu(u *UI, wt core.Worktree, r changeRow) []menuItem {
	untracked := r.file.Kind == gitdiff.Untracked
	items := []menuItem{
		{id: "show-diff", label: "Show Diff", hint: u.hint(keymap.ShowDiff), action: func() {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: true})
		}},
		{id: "open-in-editor", label: "Jump to Source", action: func() {
			u.openSource(wt.ID, r.path, 0, 0)
		}},
		{id: "copy-path", label: "Copy Path", action: func() { u.pendingCopy = r.path }},
		separator(),
	}
	items = append(items, u.gitItems(wt, "", []gitdiff.File{r.file})...)
	if untracked {
		items = append(items,
			menuItem{id: "add-to-gitignore", label: "Add to .gitignore", action: func() {
				u.sink.Push(core.ChangesAction{WorktreeID: wt.ID, Action: core.ActionIgnore, Paths: []string{r.path}})
			}},
			menuItem{id: "ignore-for-me", label: "Ignore for Me", action: func() {
				u.sink.Push(core.ChangesAction{WorktreeID: wt.ID, Action: core.ActionExclude, Paths: []string{r.path}})
			}},
		)
	}
	items = append(items, u.moveFilesItem("move-to-worktree", wt, []string{r.path}), u.moveIntoFilesItem("move-into-worktree", wt, []string{r.path}))
	items = append(items, separator())
	items = append(items, u.markItems(r.path, r.score, v.markChange)...)
	items = append(items, separator(), menuItem{id: "refresh", label: "Refresh", hint: u.hint(keymap.RefreshChanges), action: func() {
		u.sink.Push(core.RefreshChanges{WorktreeID: wt.ID})
	}})
	return items
}

func (v *commitView) markChange() markChange {
	files := make([]gitdiff.File, 0, len(v.files))
	for _, f := range v.files {
		files = append(files, f)
	}
	return markChange{files: files, scores: v.insights.Scores}
}

func (v *commitView) treeMenu(u *UI, wt core.Worktree) []menuItem {
	if !u.state.GitOf(wt.ID) {
		return needsGitAll(core.Space{NoGit: true}, v.gitTreeMenu(u, wt))
	}
	return v.gitTreeMenu(u, wt)
}

func (v *commitView) gitTreeMenu(u *UI, wt core.Worktree) []menuItem {
	return []menuItem{
		{id: "expand-all", label: "Expand All", hint: u.hint(keymap.ExpandAll), action: func() { v.foldAll(wt.ID, false) }},
		{id: "collapse-all", label: "Collapse All", hint: u.hint(keymap.CollapseAll), action: func() { v.foldAll(wt.ID, true) }},
		separator(),
		{id: "refresh", label: "Refresh", hint: u.hint(keymap.RefreshChanges), action: func() {
			u.sink.Push(core.RefreshChanges{WorktreeID: wt.ID})
		}},
	}
}

func (u *UI) rollback(wt core.Worktree, files []gitdiff.File) {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	if len(paths) == 0 {
		return
	}
	u.sink.Push(core.ChangesAction{WorktreeID: wt.ID, Action: core.ActionRollback, Paths: paths, DeleteUntracked: true})
}

func (u *UI) rollbackSelected(wt core.Worktree) {
	if u.commit.sel.active(string(wt.ID)) {
		u.rollback(wt, filesOf(u.commit.selectedRows(wt)))
		return
	}
	for _, r := range u.commit.rows {
		if r.kind == rowFile && r.path == wt.Changes.Selected {
			u.rollback(wt, []gitdiff.File{r.file})
			return
		}
		if r.kind != rowFile && r.id == wt.Changes.Selected {
			u.rollback(wt, r.files)
			return
		}
	}
}

func (v *commitView) selectedRow(wt core.Worktree) (int, bool) {
	for i, r := range v.rows {
		if (r.kind == rowFile && r.path == wt.Changes.Selected) || (r.kind != rowFile && r.id == wt.Changes.Selected) {
			return i, true
		}
	}
	return 0, false
}

func (u *UI) navigateCommit(e key.Event) bool {
	wt, ok := u.dockWorktree()
	if !ok || len(u.commit.rows) == 0 {
		return false
	}
	v := &u.commit
	cur, has := v.selectedRow(wt)
	preview := !u.state.Settings.ChangesPreviewOff
	owner := string(wt.ID)
	if e.Name == "A" && e.Modifiers.Contain(key.ModShortcut) {
		v.sel.all(owner, v.rowIDs())
		return true
	}
	shift := e.Modifiers.Contain(key.ModShift)
	if !shift && e.Modifiers != 0 {
		return false
	}
	move := func(step int) {
		next := cur + step
		if !has {
			next = 0
			if step < 0 {
				next = len(v.rows) - 1
			}
		}
		next = min(max(next, 0), len(v.rows)-1)
		r := v.rows[next]
		if shift {
			lead := ""
			if has {
				lead = v.rows[cur].id
			}
			v.sel.extend(owner, lead, v.rowIDs(), r.id)
		} else {
			v.sel.reset(owner, r.id)
		}
		if r.kind == rowFile {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: preview, Browse: true})
		} else {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.id})
		}
		v.list.List.ScrollTo(next)
	}
	switch e.Name {
	case key.NameUpArrow:
		move(-1)
	case key.NameDownArrow:
		move(1)
	case key.NameLeftArrow, key.NameRightArrow:
		if shift || !has || v.rows[cur].kind == rowFile {
			return false
		}
		v.foldRow(wt.ID, v.rows[cur], e.Name == key.NameLeftArrow)
	case key.NameReturn:
		if !has {
			return false
		}
		if r := v.rows[cur]; r.kind == rowFile {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: true})
			u.focusArea = areaPane
			u.focusedTab = ""
		} else {
			v.foldRow(wt.ID, r, !r.folded && r.kind != rowMore)
		}
	default:
		return false
	}
	return true
}

func (u *UI) toggleSelectedTick() {
	wt, ok := u.dockWorktree()
	if !ok || u.state.Settings.ChangesStaged {
		return
	}
	if v := &u.commit; v.sel.active(string(wt.ID)) {
		files := filesOf(v.selectedRows(wt))
		all := true
		for _, f := range files {
			if !review.Ticked(wt.Changes, f) {
				all = false
			}
		}
		u.tickRow(wt, changeRow{kind: rowDir, files: files}, !all)
		return
	}
	if i, has := u.commit.selectedRow(wt); has {
		r := u.commit.rows[i]
		u.tickRow(wt, r, !r.ticked || r.partial)
	}
}

func (v *commitView) nameMarks(r changeRow) []int {
	switch r.kind {
	case rowFile:
		return v.filter.marks(r.path, r.label)
	case rowDir:
		if r.path != "" && !r.tier {
			return v.filter.marks(strings.TrimSuffix(r.path, "/"), r.label)
		}
	}
	return nil
}

func (u *UI) stepCommitMatch(step int, open bool) {
	wt, ok := u.dockWorktree()
	if !ok {
		return
	}
	v := &u.commit
	var at []int
	cur := -1
	for i, r := range v.rows {
		if r.kind != rowFile {
			continue
		}
		if r.path == wt.Changes.Selected {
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
	r := v.rows[at[next]]
	v.sel.reset(string(wt.ID), r.id)
	v.list.List.ScrollTo(at[next])
	if open {
		u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: true})
		u.focusArea, u.focusedTab = areaPane, ""
		return
	}
	u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: r.path, Open: !u.state.Settings.ChangesPreviewOff, Browse: true})
}

func (u *UI) stepFile(step int) {
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return
	}
	var files []changeRow
	for _, r := range u.commit.rows {
		if r.kind == rowFile {
			files = append(files, r)
		}
	}
	if len(files) == 0 {
		return
	}
	cur := -1
	for i, r := range files {
		if r.path == wt.Changes.Selected {
			cur = i
		}
	}
	next := min(max(cur+step, 0), len(files)-1)
	if cur == -1 {
		next = 0
	}
	u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: files[next].path, Open: true})
}
