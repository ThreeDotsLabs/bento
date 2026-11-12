package ui

import (
	"image"
	"maps"
	"path"
	"slices"
	"strings"
	"unsafe"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func shipContent(wt core.Worktree, f gitdiff.File, src shipSource, scope core.CommitScope, base, hashes map[string]string) string {
	if src == srcScope {
		if k := gitdiff.ContentKey(base[f.Path], f.Blob); k != "" {
			return k
		}
		return gitdiff.RangeKey(scope.From, scope.To, f.Path)
	}
	if pin, ok := wt.Changes.Pin(f.Path); ok {
		blob := pin.Blob
		switch {
		case pin.Newer():
			blob = pin.Disk
		case pin.Gone:
			blob = ""
		}
		return gitdiff.ContentKey(base[f.Path], blob)
	}
	return gitdiff.DiffKey(hashes[f.Path])
}

func shipMarkKeys(src shipSource, p string) []string {
	if src == srcScope {
		return []string{branchFileKey(p), p}
	}
	return []string{p, branchFileKey(p)}
}

type shipReadFile struct {
	seg, group, path string
	content, hash    string
	file             gitdiff.File
	src              shipSource
	scope            core.CommitScope
	mark             core.MarkState
	reviewed, unread bool
}

type shipReadKey struct {
	card                         core.ID
	proposal                     int
	files                        int
	filesAt, base                unsafe.Pointer
	pinned, unticked, included   int
	pinnedAt, untickedAt         unsafe.Pointer
	leftOut                      int
	marks                        int
	marksAt, seen                unsafe.Pointer
	hashes, scores, branchScores unsafe.Pointer
	scopes                       int
	open                         bool
}

type shipReadState struct {
	key              shipReadKey
	ok               bool
	gen              int
	files            []shipReadFile
	bySeg            map[string]int
	unread, reviewed int
	groups           map[string]int
	total            int
	folded           map[review.Rule]int
	pending          []int
	told             map[string]bool
	reported         int
	sent             bool
	scores           shipScores
	scopes           map[string]gitdiff.Changes
	under            map[string]bool
	underGen         int
	rowFiles         map[string][]shipReadFile
	rowFilesGen      int
	stepGroup        map[string]string
	stepUnread       map[string]bool
	commitGroups     map[string]string
}

func (r *shipReadState) scopeOf(oid string) (gitdiff.Changes, bool) {
	if r == nil {
		return gitdiff.Changes{}, false
	}
	ch, ok := r.scopes[oid]
	return ch, ok
}

func (u *UI) shipRead(c *shipCtx) *shipReadState {
	r := &c.st.read
	wt, card := c.wt, c.card
	var ins, branch review.Insights
	if u.changes != nil {
		ins, _ = u.changes.Insights(wt.ID)
	}
	commits := card.ShipCommits()
	if u.branches != nil && len(commits) > 0 {
		branch, _ = u.branches.BranchInsights(wt.ID)
	}
	if r.scopes == nil {
		r.scopes = map[string]gitdiff.Changes{}
	}
	scopes := r.scopes
	clear(scopes)
	sig := 0
	if u.history != nil {
		for _, cm := range commits {
			if cm.Pushed {
				continue
			}
			if ch, ok := u.history.ScopeChanges(wt.ID, 0, shipScopeOf(cm)); ok {
				scopes[cm.OID] = ch
				sig += len(cm.OID) + 7*len(ch.Files)
			}
		}
		if scope, n := shipOriginScope(card); n > 0 {
			if ch, ok := u.history.ScopeChanges(wt.ID, 0, scope); ok {
				scopes["origin"] = ch
				sig += 1 + 7*len(ch.Files)
			}
		}
	}
	ch := wt.Changes
	k := shipReadKey{card: card.ID, proposal: card.Proposal, files: len(c.changes.Files), filesAt: sliceAt(c.changes.Files), base: mapAt(c.changes.Base),
		pinned: len(ch.Pinned), pinnedAt: sliceAt(ch.Pinned), unticked: len(ch.Unticked), untickedAt: sliceAt(ch.Unticked), included: len(ch.Included),
		leftOut: len(ch.LeftOut), marks: len(wt.Review.Marks), marksAt: sliceAt(wt.Review.Marks), seen: mapAt(wt.Review.Seen),
		hashes: mapAt(ins.Hashes), scores: mapAt(ins.Scores), branchScores: mapAt(branch.Scores), scopes: sig, open: shipTabOpen(card)}
	if r.ok && r.key == k && !u.shipReadLanded(c, r) {
		u.shipReadReport(c, r)
		return r
	}
	r.key, r.ok = k, true
	r.gen++
	r.files, r.pending = r.files[:0], r.pending[:0]
	if r.bySeg == nil {
		r.bySeg, r.groups, r.folded = map[string]int{}, map[string]int{}, map[review.Rule]int{}
	}
	clear(r.bySeg)
	clear(r.groups)
	clear(r.folded)
	r.unread, r.reviewed, r.total = 0, 0, 0
	scores := r.scores.of(ins.Scores, branch.Scores, card, u.state.Regen[card.ID])
	add := func(wt core.Worktree, group string, fs []gitdiff.File, src shipSource, scope core.CommitScope, base map[string]string) {
		r.total += len(fs)
		for _, f := range shipOrder(fs, scores) {
			if rule := scores[f.Path].Fold; rule != "" {
				r.folded[rule]++
				continue
			}
			rf := shipReadFile{seg: group + "\x00" + f.Path, group: group, path: f.Path, file: f, src: src, scope: scope,
				content: shipContent(wt, f, src, scope, base, ins.Hashes)}
			if src == srcDraft {
				rf.hash = ins.Hashes[f.Path]
			}
			rf.mark = wt.Review.MarkIn(shipMarkKeys(src, f.Path), rf.hash, rf.content)
			rf.reviewed = rf.mark == core.Reviewed
			r.bySeg[rf.seg] = len(r.files)
			r.files = append(r.files, rf)
		}
	}
	if r.stepGroup == nil {
		r.stepGroup, r.stepUnread = map[string]string{}, map[string]bool{}
	}
	clear(r.stepGroup)
	clear(r.stepUnread)
	for _, it := range card.CommitSteps() {
		gid := shipStepGroup(card, it)
		r.stepGroup[string(it.ID)] = gid
		if it.Result == core.ResultDone {
			continue
		}
		d := it.CommitDraft()
		var draft []gitdiff.File
		for _, f := range c.changes.Files {
			if review.Ticked(d, f) {
				draft = append(draft, f)
			}
		}
		sw := wt
		sw.Changes = stepChanges(wt.Changes, card, it)
		add(sw, gid, draft, srcDraft, core.CommitScope{}, c.changes.Base)
	}
	for _, it := range card.Items {
		if it.Kind != core.KindCommit && !it.StepSeen() && !it.Off && it.Result != core.ResultDone {
			r.stepUnread["ship:srow:"+string(it.ID)] = true
		}
	}
	for _, cm := range commits {
		if s, ok := scopes[cm.OID]; ok && !cm.Pushed && cm.Approved.IsZero() {
			add(wt, "ship:commit:"+cm.OID, s.Files, srcScope, shipScopeOf(cm), s.Base)
		}
	}
	for i := range r.files {
		f := &r.files[i]
		f.unread = !u.shipFileRead(c, r, f, i)
		if f.reviewed {
			r.reviewed++
		}
		if f.unread {
			r.unread++
			r.groups[f.group]++
		}
	}
	u.shipReadReport(c, r)
	return r
}

func (u *UI) shipFileRead(c *shipCtx, r *shipReadState, f *shipReadFile, i int) bool {
	seen := c.wt.Review.Seen
	switch {
	case f.reviewed, seen.Has(f.path, f.content):
		return true
	case len(seen[f.path].Changes) == 0:
		return false
	}
	d, ok := u.shipDiffOf(c.wt.ID, &shipFile{file: f.file, src: f.src, scope: f.scope})
	if !ok {
		r.pending = append(r.pending, i)
		return false
	}
	keys := gitdiff.ChangeKeys(d)
	if len(keys) == 0 {
		return false
	}
	for _, k := range keys {
		if !seen.HasChange(f.path, k) {
			return false
		}
	}
	if told := f.path + "\x00" + f.content; f.content != "" && !r.told[told] {
		if r.told == nil {
			r.told = map[string]bool{}
		}
		r.told[told] = true
		u.sink.Push(core.SeeChanges{WorktreeID: c.wt.ID, Path: f.path, Content: f.content})
	}
	return true
}

func (u *UI) shipReadLanded(c *shipCtx, r *shipReadState) bool {
	for _, i := range r.pending {
		f := &r.files[i]
		if _, ok := u.shipDiffOf(c.wt.ID, &shipFile{file: f.file, src: f.src, scope: f.scope}); ok {
			return true
		}
	}
	return false
}

func (u *UI) shipReadReport(c *shipCtx, r *shipReadState) {
	if r.sent && r.reported == r.unread {
		return
	}
	r.sent, r.reported = true, r.unread
	if u.shipUnreadOut == nil {
		u.shipUnreadOut = map[core.ID]int{}
	}
	u.shipUnreadOut[c.card.ID] = r.unread
}

func (u *UI) TakeShipUnread() map[core.ID]int {
	out := u.shipUnreadOut
	u.shipUnreadOut = nil
	return out
}

type shipScores struct {
	from     [4]any
	card     core.ID
	proposal int
	scores   map[string]review.Score
}

func (c *shipScores) of(own, branch map[string]review.Score, card core.ApprovalCard, regen []core.RegenResult) map[string]review.Score {
	from := [4]any{mapAt(own), mapAt(branch), sliceAt(regen), sliceAt(card.Items)}
	if c.scores != nil && from == c.from && c.card == card.ID && c.proposal == card.Proposal {
		return c.scores
	}
	c.from, c.card, c.proposal = from, card.ID, card.Proposal
	labels := card.ShipGenerated()
	marks := shipMarks(card)
	if len(branch) == 0 && len(labels) == 0 {
		c.scores = review.WithMarks(own, marks, calleeOf(card))
		return c.scores
	}
	m := make(map[string]review.Score, len(own)+len(branch))
	maps.Copy(m, branch)
	maps.Copy(m, own)
	for i, l := range labels {
		differ := map[string]string{}
		if i < len(regen) && regen[i].Proposal == card.Proposal && !regen[i].Running && regen[i].Err == "" {
			for _, p := range regen[i].Differ {
				differ[p] = l.Command + " makes it otherwise: read it"
			}
			for _, p := range regen[i].Missing {
				differ[p] = l.Command + " does not make it: read it"
			}
		}
		for _, f := range l.Files {
			sc := m[f.Path]
			switch why, ok := differ[f.Path]; {
			case ok:
				sc.Fold, sc.Tier, sc.Why = "", review.TierFirst, why
			case f.Confirmed():
				sc.Fold, sc.Tier, sc.Kind, sc.Lowered = review.RuleGenerated, review.TierNoReview, review.KindGenerated, nil
				sc.Why = generatedWhy(card, l, f)
			default:
				sc.Fold, sc.Tier = "", review.TierFirst
				sc.Why = unconfirmedWords(card)
			}
			m[f.Path] = sc
		}
	}
	c.scores = review.WithMarks(m, marks, calleeOf(card))
	return c.scores
}

func shipMarks(card core.ApprovalCard) map[string]review.Mark {
	files := card.ShipImportant()
	if len(files) == 0 {
		return nil
	}
	out := make(map[string]review.Mark, len(files))
	for p, f := range files {
		out[p] = review.Mark{Level: review.MarkLevel(f.Level), Why: f.Why}
	}
	return out
}

func generatedWhy(card core.ApprovalCard, l core.GeneratedLabel, f core.GeneratedFile) string {
	checked := "header checked"
	if f.Header == "" {
		checked = ".gitattributes checked"
	}
	return calleeOf(card) + ": ran " + l.Command + " · " + checked
}

func unconfirmedWords(card core.ApprovalCard) string {
	return calleeOf(card) + " calls this generated, but it has no header"
}

func calleeOf(card core.ApprovalCard) string {
	if card.CallerName != "" {
		return card.CallerName
	}
	return "the agent"
}

func (u *UI) shipDiffOf(wt core.ID, f *shipFile) (gitdiff.FileDiff, bool) {
	switch f.src {
	case srcScope:
		if u.history == nil {
			return gitdiff.FileDiff{}, false
		}
		return u.history.ScopeDiff(wt, 0, f.scope, f.file.Path)
	}
	if u.changes == nil {
		return gitdiff.FileDiff{}, false
	}
	return u.changes.Diff(wt, f.file.Path)
}

func (r *shipReadState) file(seg string) (shipReadFile, bool) {
	if r == nil {
		return shipReadFile{}, false
	}
	i, ok := r.bySeg[seg]
	if !ok {
		return shipReadFile{}, false
	}
	return r.files[i], true
}

func (r *shipReadState) segUnread(seg string) bool {
	f, ok := r.file(seg)
	return ok && f.unread
}

func (r *shipReadState) rowUnread(row changeRow) bool {
	if r != nil && strings.HasPrefix(row.id, "ship:srow:") {
		return r.stepUnread[row.id]
	}
	if r == nil || r.unread == 0 {
		return false
	}
	group := shipGroupOf(row.id)
	if row.kind == rowGroup && strings.HasPrefix(group, "ship:") {
		return r.groups[group] > 0
	}
	if r.under == nil || r.underGen != r.gen {
		r.under, r.underGen = map[string]bool{}, r.gen
	}
	if v, ok := r.under[row.id]; ok {
		return v
	}
	v := slices.ContainsFunc(row.files, func(f gitdiff.File) bool { return r.segUnread(group + "\x00" + f.Path) })
	r.under[row.id] = v
	return v
}

func (r *shipReadState) unreadPaths(n int) []string {
	var out []string
	for _, f := range r.files {
		if f.unread && !slices.Contains(out, f.path) {
			out = append(out, f.path)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

func (r *shipReadState) filesUnder(row changeRow) []shipReadFile {
	if r == nil {
		return nil
	}
	if r.rowFiles == nil || r.rowFilesGen != r.gen {
		r.rowFiles, r.rowFilesGen = map[string][]shipReadFile{}, r.gen
	}
	if fs, ok := r.rowFiles[row.id]; ok {
		return fs
	}
	group := shipGroupOf(row.id)
	var out []shipReadFile
	if row.kind == rowGroup && group == row.id {
		for _, f := range r.files {
			if f.group == group {
				out = append(out, f)
			}
		}
	} else {
		for _, f := range row.files {
			if rf, ok := r.file(group + "\x00" + f.Path); ok {
				out = append(out, rf)
			}
		}
	}
	r.rowFiles[row.id] = out
	return out
}

func shipCommitGroup(r changeRow) bool {
	return r.kind == rowGroup && strings.HasPrefix(r.id, "ship:commit:") && shipGroupOf(r.id) == r.id
}

func (u *UI) unreadDot(id string) layout.Widget {
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(theme.DotSmall)
		fillRoundRect(gtx, image.Pt(px, px), theme.Accent, px/2)
		return layout.Dimensions{Size: image.Pt(px, px)}
	})
}

func (u *UI) shipSetReviewed(wt core.Worktree, files []shipReadFile, on bool) {
	var targets []markTarget
	for _, f := range files {
		keys := shipMarkKeys(f.src, f.path)
		t := markTarget{key: keys[0], hash: f.hash, content: f.content}
		if !on {
			t.also = keys[1:]
		}
		targets = append(targets, t)
	}
	if len(targets) > 0 {
		u.markMany(wt, targets, on)
	}
}

func (u *UI) shipMarkSeen(wt core.Worktree, files []shipReadFile, on bool) {
	cmd := core.MarkSeen{WorktreeID: wt.ID, On: on}
	undo := core.SetSeen{WorktreeID: wt.ID, Marks: core.SeenMarks{}}
	n := 0
	for _, f := range files {
		if on == !f.unread || slices.ContainsFunc(cmd.Files, func(t core.SeenTarget) bool { return t.Path == f.path }) {
			continue
		}
		n++
		cmd.Files = append(cmd.Files, core.SeenTarget{Path: f.path, Content: f.content})
		undo.Paths = append(undo.Paths, f.path)
		if m, ok := wt.Review.Seen[f.path]; ok {
			undo.Marks[f.path] = m
		}
		if !on && f.mark != core.NotReviewed {
			keys := shipMarkKeys(f.src, f.path)
			cmd.Unmark = append(cmd.Unmark, keys...)
			undo.MarkPaths = append(undo.MarkPaths, keys...)
		}
	}
	if n == 0 {
		return
	}
	for _, m := range wt.Review.Marks {
		if slices.Contains(undo.MarkPaths, m.Path) {
			undo.Reviewed = append(undo.Reviewed, m)
		}
	}
	u.sink.Push(cmd)
	if n < 2 {
		return
	}
	what := "seen"
	if !on {
		what = "new"
	}
	u.sink.Push(core.AddNotice{Notice: core.Notice{
		Title:     "Marked " + plural(n, "file", "files") + " as " + what,
		Info:      true,
		Open:      undo,
		OpenLabel: "Undo",
	}})
}

func (u *UI) seenItems(wt core.Worktree, r *shipReadState, files []shipReadFile, idPrefix string) []menuItem {
	if r == nil {
		return nil
	}
	var items []menuItem
	unread := slices.ContainsFunc(files, func(f shipReadFile) bool { return f.unread })
	read := slices.ContainsFunc(files, func(f shipReadFile) bool { return !f.unread })
	if unread {
		items = append(items, menuItem{id: idPrefix + "mark-seen", label: "Mark as Seen", action: func() { u.shipMarkSeen(wt, files, true) }})
	}
	if read {
		items = append(items, menuItem{id: idPrefix + "mark-new", label: "Mark as New", action: func() { u.shipMarkSeen(wt, files, false) }})
	}
	if r.unread > 0 {
		all := slices.Clone(r.files)
		items = append(items, menuItem{id: idPrefix + "mark-all-seen", label: "Mark All as Seen", action: func() { u.shipMarkSeen(wt, all, true) }})
	}
	if len(items) == 0 {
		return nil
	}
	return append(items, separator())
}

func unreadWords(r *shipReadState) string {
	paths := r.unreadPaths(3)
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = path.Base(p)
	}
	list := ""
	switch {
	case r.unread > len(names):
		list = strings.Join(names, ", ") + " and " + itoa(r.unread-len(names)) + " more"
	case len(names) > 1:
		list = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	case len(names) == 1:
		list = names[0]
	}
	s := itoa(r.unread) + " unread: " + list
	if r.reviewed > 0 {
		s += " · " + itoa(r.reviewed) + " of " + plural(len(r.files), "file", "files") + " reviewed"
	}
	return s
}

func (u *UI) seenAll(gtx layout.Context, r *shipReadState) layout.Dimensions {
	words, id := "You've seen all of it", "ship:seen-all"
	if r.reviewed == len(r.files) {
		words, id = "You've reviewed all of it", "ship:reviewed-all"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkOK, 14, theme.StatusColor(core.Done))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Spacer{Width: theme.PadSmall}.Layout(gtx) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
			l.MaxLines = 1
			return u.area(id, l.Layout)(gtx)
		}),
	)
}
