package shipview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func ShipContent(wt core.Worktree, f gitdiff.File, src uiview.ShipSource, scope core.CommitScope, base, hashes map[string]string) string {
	if src == SrcScope {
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

func shipMarkKeys(src uiview.ShipSource, p string) []string {
	if src == SrcScope {
		return []string{uiview.BranchFileKey(p), p}
	}
	return []string{p, uiview.BranchFileKey(p)}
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
	files            []uiview.ShipReadFile
	bySeg            map[string]int
	unread, reviewed int
	groups           map[string]int
	total            int
	folded           map[review.Rule]int
	pending          []int
	told             map[string]bool
	reported         int
	sent             bool
	scores           ShipScores
	scopes           map[string]gitdiff.Changes
	under            map[string]bool
	underGen         int
	rowFiles         map[string][]uiview.ShipReadFile
	rowFilesGen      int
	stepGroup        map[string]string
	stepUnread       map[string]bool
	commitGroups     map[string]string
	lines            []gitdiff.File
	lineAt           map[string]int
	lineScores       map[string]review.Score
	lineGroups       []string
}

func (r *shipReadState) scopeOf(oid string) (gitdiff.Changes, bool) {
	if r == nil {
		return gitdiff.Changes{}, false
	}
	ch, ok := r.scopes[oid]
	return ch, ok
}

func (u *ShipView) shipRead(c *ShipCtx) *shipReadState {
	r := &c.St.Read
	wt, card := c.Wt, c.Card
	var ins, branch review.Insights
	if u.Changes() != nil {
		ins, _ = u.Changes().Insights(wt.ID)
	}
	commits := card.ShipCommits()
	if u.Branches() != nil && len(commits) > 0 {
		branch, _ = u.Branches().BranchInsights(wt.ID, core.BranchCommitted)
	}
	if r.scopes == nil {
		r.scopes = map[string]gitdiff.Changes{}
	}
	scopes := r.scopes
	clear(scopes)
	sig := 0
	if u.History() != nil {
		for _, cm := range commits {
			if cm.Pushed {
				continue
			}
			if ch, ok := u.History().ScopeChanges(wt.ID, 0, shipScopeOf(cm)); ok {
				scopes[cm.OID] = ch
				sig += len(cm.OID) + 7*len(ch.Files)
			}
		}
		if scope, n := shipOriginScope(card); n > 0 {
			if ch, ok := u.History().ScopeChanges(wt.ID, 0, scope); ok {
				scopes["origin"] = ch
				sig += 1 + 7*len(ch.Files)
			}
		}
	}
	ch := wt.Changes
	k := shipReadKey{card: card.ID, proposal: card.Proposal, files: len(c.changes.Files), filesAt: SliceAt(c.changes.Files), base: mapAt(c.changes.Base),
		pinned: len(ch.Pinned), pinnedAt: SliceAt(ch.Pinned), unticked: len(ch.Unticked), untickedAt: SliceAt(ch.Unticked), included: len(ch.Included),
		leftOut: len(ch.LeftOut), marks: len(wt.Review.Marks), marksAt: SliceAt(wt.Review.Marks), seen: mapAt(wt.Review.Seen),
		hashes: mapAt(ins.Hashes), scores: mapAt(ins.Scores), branchScores: mapAt(branch.Scores), scopes: sig, open: uiview.ShipTabOpen(card)}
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
	scores := r.scores.Of(ins.Scores, branch.Scores, card, u.State().Regen[card.ID], u.CardCallee(card))
	r.lines, r.lineGroups, r.lineScores = r.lines[:0], r.lineGroups[:0], scores
	if r.lineAt == nil {
		r.lineAt = map[string]int{}
	}
	clear(r.lineAt)
	add := func(wt core.Worktree, group string, fs []gitdiff.File, src uiview.ShipSource, scope core.CommitScope, base map[string]string) {
		r.total += len(fs)
		if len(fs) > 0 {
			r.lineGroups = append(r.lineGroups, group)
		}
		for _, f := range fs {
			if i, ok := r.lineAt[f.Path]; ok {
				r.lines[i].Added += max(f.Added, 0)
				r.lines[i].Deleted += max(f.Deleted, 0)
				continue
			}
			r.lineAt[f.Path] = len(r.lines)
			r.lines = append(r.lines, f)
		}
		for _, f := range shipOrder(fs, scores) {
			if rule := scores[f.Path].Fold; rule != "" {
				r.folded[rule]++
				continue
			}
			rf := uiview.ShipReadFile{Seg: group + "\x00" + f.Path, Group: group, Path: f.Path, File: f, Src: src, Scope: scope,
				Content: ShipContent(wt, f, src, scope, base, ins.Hashes)}
			if src == SrcDraft {
				rf.Hash = ins.Hashes[f.Path]
			}
			rf.Mark = wt.Review.MarkIn(shipMarkKeys(src, f.Path), rf.Hash, rf.Content)
			rf.Reviewed = rf.Mark == core.Reviewed
			r.bySeg[rf.Seg] = len(r.files)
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
		add(sw, gid, draft, SrcDraft, core.CommitScope{}, c.changes.Base)
	}
	for _, it := range card.Items {
		if it.Kind != core.KindCommit && !it.StepSeen() && !it.Off && !it.LeavesOpen() && it.Result != core.ResultDone {
			r.stepUnread["ship:srow:"+string(it.ID)] = true
		}
	}
	for _, cm := range commits {
		if s, ok := scopes[cm.OID]; ok && !cm.Pushed && cm.Approved.IsZero() {
			add(wt, "ship:commit:"+cm.OID, s.Files, SrcScope, shipScopeOf(cm), s.Base)
		}
	}
	for i := range r.files {
		f := &r.files[i]
		f.Unread = !u.shipFileRead(c, r, f, i)
		if f.Reviewed {
			r.reviewed++
		}
		if f.Unread {
			r.unread++
			r.groups[f.Group]++
		}
	}
	u.shipReadReport(c, r)
	return r
}

func (u *ShipView) shipFileRead(c *ShipCtx, r *shipReadState, f *uiview.ShipReadFile, i int) bool {
	seen := c.Wt.Review.Seen
	switch {
	case f.Reviewed, seen.Has(f.Path, f.Content):
		return true
	case len(seen[f.Path].Changes) == 0:
		return false
	}
	d, ok := u.shipDiffOf(c.Wt.ID, &uiview.ShipFile{File: f.File, Src: f.Src, Scope: f.Scope})
	if !ok {
		r.pending = append(r.pending, i)
		return false
	}
	keys := gitdiff.ChangeKeys(d)
	if len(keys) == 0 {
		return false
	}
	for _, k := range keys {
		if !seen.HasChange(f.Path, k) {
			return false
		}
	}
	if told := f.Path + "\x00" + f.Content; f.Content != "" && !r.told[told] {
		if r.told == nil {
			r.told = map[string]bool{}
		}
		r.told[told] = true
		u.Sink().Push(core.SeeChanges{WorktreeID: c.Wt.ID, Path: f.Path, Content: f.Content})
	}
	return true
}

func (u *ShipView) shipReadLanded(c *ShipCtx, r *shipReadState) bool {
	for _, i := range r.pending {
		f := &r.files[i]
		if _, ok := u.shipDiffOf(c.Wt.ID, &uiview.ShipFile{File: f.File, Src: f.Src, Scope: f.Scope}); ok {
			return true
		}
	}
	return false
}

func (u *ShipView) shipReadReport(c *ShipCtx, r *shipReadState) {
	if r.sent && r.reported == r.unread {
		return
	}
	r.sent, r.reported = true, r.unread
	if u.ShipUnreadOut == nil {
		u.ShipUnreadOut = map[core.ID]int{}
	}
	u.ShipUnreadOut[c.Card.ID] = r.unread
}

func (u *ShipView) TakeShipUnread() map[core.ID]int {
	out := u.ShipUnreadOut
	u.ShipUnreadOut = nil
	return out
}

type ShipScores struct {
	from     [4]any
	by       string
	card     core.ID
	proposal int
	scores   map[string]review.Score
}

func (c *ShipScores) Of(own, branch map[string]review.Score, card core.ApprovalCard, regen []core.RegenResult, by string) map[string]review.Score {
	from := [4]any{mapAt(own), mapAt(branch), SliceAt(regen), SliceAt(card.Items)}
	if c.scores != nil && from == c.from && c.card == card.ID && c.proposal == card.Proposal && c.by == by {
		return c.scores
	}
	c.from, c.card, c.proposal, c.by = from, card.ID, card.Proposal, by
	labels := card.ShipGenerated()
	marks := shipMarks(card)
	if len(branch) == 0 && len(labels) == 0 {
		c.scores = withNotTheirs(review.WithMarks(own, marks, by), card, by)
		return c.scores
	}
	m := make(map[string]review.Score, len(own)+len(branch))
	maps.Copy(m, branch)
	maps.Copy(m, own)
	var checked []string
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
				checked = append(checked, f.Path)
			case f.Confirmed():
				sc.Fold, sc.Tier, sc.Kind, sc.Lowered, sc.Made = review.RuleGenerated, review.TierNoReview, review.KindGenerated, nil, review.RuleGenerated
				sc.Why = generatedWhy(by, l, f)
			default:
				sc.Fold, sc.Tier = "", review.TierFirst
				sc.Why = unconfirmedWords(by)
				checked = append(checked, f.Path)
			}
			m[f.Path] = sc
		}
	}
	c.scores = review.WithMarks(m, marks, by)
	for _, p := range checked {
		if sc, ok := c.scores[p]; ok && sc.Tier == review.TierNormal {
			sc.Tier = review.TierFirst
			c.scores[p] = sc
		}
	}
	c.scores = withNotTheirs(c.scores, card, by)
	return c.scores
}

func withNotTheirs(scores map[string]review.Score, card core.ApprovalCard, by string) map[string]review.Score {
	var paths []string
	for _, it := range card.Items {
		for _, f := range it.Facts {
			if f.Kind == core.FactNotTheirs && f.Path != "" {
				paths = append(paths, f.Path)
			}
		}
	}
	if len(paths) == 0 {
		return scores
	}
	out := maps.Clone(scores)
	if out == nil {
		out = map[string]review.Score{}
	}
	for _, p := range paths {
		sc, ok := out[p]
		if !ok {
			sc = review.Score{Kind: review.KindOf(p)}
		}
		sc.NotWrittenBy = by
		out[p] = sc
	}
	return out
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

func generatedWhy(by string, l core.GeneratedLabel, f core.GeneratedFile) string {
	checked := "header checked"
	if f.Header == "" {
		checked = ".gitattributes checked"
	}
	return by + ": ran " + l.Command + " · " + checked
}

func unconfirmedWords(by string) string {
	return by + " calls this generated, but it has no header"
}

func calleeOf(card core.ApprovalCard) string {
	if card.CallerName != "" {
		return card.CallerName
	}
	return "the agent"
}

func (u *ShipView) shipDiffOf(wt core.ID, f *uiview.ShipFile) (gitdiff.FileDiff, bool) {
	switch f.Src {
	case SrcScope:
		if u.History() == nil {
			return gitdiff.FileDiff{}, false
		}
		return u.History().ScopeDiff(wt, 0, f.Scope, f.File.Path)
	}
	if u.Changes() == nil {
		return gitdiff.FileDiff{}, false
	}
	return u.Changes().Diff(wt, f.File.Path)
}

func (r *shipReadState) file(seg string) (uiview.ShipReadFile, bool) {
	if r == nil {
		return uiview.ShipReadFile{}, false
	}
	i, ok := r.bySeg[seg]
	if !ok {
		return uiview.ShipReadFile{}, false
	}
	return r.files[i], true
}

func (r *shipReadState) segUnread(seg string) bool {
	f, ok := r.file(seg)
	return ok && f.Unread
}

func (r *shipReadState) rowUnread(row changeRow) bool {
	if r != nil && strings.HasPrefix(row.Id, "ship:srow:") {
		return r.stepUnread[row.Id]
	}
	if r == nil || r.unread == 0 {
		return false
	}
	group := shipGroupOf(row.Id)
	if row.Kind == rowGroup && strings.HasPrefix(group, "ship:") {
		return r.groups[group] > 0
	}
	if r.under == nil || r.underGen != r.gen {
		r.under, r.underGen = map[string]bool{}, r.gen
	}
	if v, ok := r.under[row.Id]; ok {
		return v
	}
	v := slices.ContainsFunc(row.Files, func(f gitdiff.File) bool { return r.segUnread(group + "\x00" + f.Path) })
	r.under[row.Id] = v
	return v
}

func (r *shipReadState) unreadPaths(n int) []string {
	var out []string
	for _, f := range r.files {
		if f.Unread && !slices.Contains(out, f.Path) {
			out = append(out, f.Path)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

func (r *shipReadState) filesUnder(row changeRow) []uiview.ShipReadFile {
	if r == nil {
		return nil
	}
	if r.rowFiles == nil || r.rowFilesGen != r.gen {
		r.rowFiles, r.rowFilesGen = map[string][]uiview.ShipReadFile{}, r.gen
	}
	if fs, ok := r.rowFiles[row.Id]; ok {
		return fs
	}
	group := shipGroupOf(row.Id)
	var out []uiview.ShipReadFile
	if row.Kind == rowGroup && group == row.Id {
		for _, f := range r.files {
			if f.Group == group {
				out = append(out, f)
			}
		}
	} else {
		for _, f := range row.Files {
			if rf, ok := r.file(group + "\x00" + f.Path); ok {
				out = append(out, rf)
			}
		}
	}
	r.rowFiles[row.Id] = out
	return out
}

func shipCommitGroup(r changeRow) bool {
	return r.Kind == rowGroup && strings.HasPrefix(r.Id, "ship:commit:") && shipGroupOf(r.Id) == r.Id
}

func (u *ShipView) unreadDot(id string) layout.Widget {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(theme.DotSmall)
		kit.FillRoundRect(gtx, image.Pt(px, px), theme.Accent, px/2)
		return layout.Dimensions{Size: image.Pt(px, px)}
	})
}

func (u *ShipView) shipSetReviewed(wt core.Worktree, files []uiview.ShipReadFile, on bool) {
	var targets []uiview.MarkTarget
	for _, f := range files {
		keys := shipMarkKeys(f.Src, f.Path)
		t := uiview.MarkTarget{Key: keys[0], Hash: f.Hash, Content: f.Content}
		if !on {
			t.Also = keys[1:]
		}
		targets = append(targets, t)
	}
	if len(targets) > 0 {
		u.MarkMany(wt, targets, on)
	}
}

func (u *ShipView) shipMarkSeen(wt core.Worktree, files []uiview.ShipReadFile, on bool) {
	cmd := core.MarkSeen{WorktreeID: wt.ID, On: on}
	undo := core.SetSeen{WorktreeID: wt.ID, Marks: core.SeenMarks{}}
	n := 0
	for _, f := range files {
		if on == !f.Unread || slices.ContainsFunc(cmd.Files, func(t core.SeenTarget) bool { return t.Path == f.Path }) {
			continue
		}
		n++
		cmd.Files = append(cmd.Files, core.SeenTarget{Path: f.Path, Content: f.Content})
		undo.Paths = append(undo.Paths, f.Path)
		if m, ok := wt.Review.Seen[f.Path]; ok {
			undo.Marks[f.Path] = m
		}
		if !on && f.Mark != core.NotReviewed {
			keys := shipMarkKeys(f.Src, f.Path)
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
	u.Sink().Push(cmd)
	if n < 2 {
		return
	}
	what := "seen"
	if !on {
		what = "new"
	}
	u.Sink().Push(core.AddNotice{Notice: core.Notice{
		Title:     "Marked " + kit.Plural(n, "file", "files") + " as " + what,
		Info:      true,
		Open:      undo,
		OpenLabel: "Undo",
	}})
}

func (u *ShipView) seenItems(wt core.Worktree, r *shipReadState, files []uiview.ShipReadFile, idPrefix string) []menus.MenuItem {
	if r == nil {
		return nil
	}
	var items []menus.MenuItem
	unread := slices.ContainsFunc(files, func(f uiview.ShipReadFile) bool { return f.Unread })
	read := slices.ContainsFunc(files, func(f uiview.ShipReadFile) bool { return !f.Unread })
	if unread {
		items = append(items, menus.MenuItem{Id: idPrefix + "mark-seen", Label: "Mark as Seen", Action: func() { u.shipMarkSeen(wt, files, true) }})
	}
	if read {
		items = append(items, menus.MenuItem{Id: idPrefix + "mark-new", Label: "Mark as New", Action: func() { u.shipMarkSeen(wt, files, false) }})
	}
	if r.unread > 0 {
		all := slices.Clone(r.files)
		items = append(items, menus.MenuItem{Id: idPrefix + "mark-all-seen", Label: "Mark All as Seen", Action: func() { u.shipMarkSeen(wt, all, true) }})
	}
	if len(items) == 0 {
		return nil
	}
	return append(items, menus.Separator())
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
		list = strings.Join(names, ", ") + " and " + uiview.Itoa(r.unread-len(names)) + " more"
	case len(names) > 1:
		list = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	case len(names) == 1:
		list = names[0]
	}
	s := uiview.Itoa(r.unread) + " unread: " + list
	if r.reviewed > 0 {
		s += " · " + uiview.Itoa(r.reviewed) + " of " + kit.Plural(len(r.files), "file", "files") + " reviewed"
	}
	return s
}

func (u *ShipView) seenAll(gtx layout.Context, r *shipReadState) layout.Dimensions {
	words, id := "You've seen all of it", "ship:seen-all"
	if r.reviewed == len(r.files) {
		words, id = "You've reviewed all of it", "ship:reviewed-all"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().CheckOK, 14, theme.StatusColor(core.Done))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Spacer{Width: theme.PadSmall}.Layout(gtx) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
			l.MaxLines = 1
			return u.Area(id, l.Layout)(gtx)
		}),
	)
}
