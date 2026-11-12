package ui

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"
	"unsafe"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

const (
	groupShipDraft changeGroup = iota + groupLeftOut + 1
	groupShipCommit
	groupShipOrigin
	groupShipLeftOut
	groupShipNoReview
)

const shipFoldFrom = 40

type shipSource uint8

const (
	srcDraft shipSource = iota
	srcScope
)

type shipFile struct {
	seg, group, label string
	file              gitdiff.File
	src               shipSource
	scope             core.CommitScope
	content           string
	quiet             bool
	note              string
	marked            review.Score
	markBy            string
}

type shipFold struct {
	group, words string
	files        int
}

type shipTree struct {
	key                shipTreeKey
	order              []shipFile
	folds              []shipPlace
	cur, litID, litFor string
	jump               func(seg string) bool
	reword             func(oid string)
	commits            map[string]core.ShipCommit
	stepOf             map[string]string
	pick               func(key string)
	newest             string
	gen                int
	card               core.ApprovalCard
	info               map[string]*shipRowInfo
	read               *shipReadState
	reply              core.AgentReply
	replyName          string
	replyAsks, replyOn bool
	area               focusArea
	steps              []stepListRow
	hiddenSegs         map[string]bool
	chosen             string
	leftHome           string
	owners             []string
}

type shipPlace struct {
	file int
	fold shipFold
}

type shipTreeIn struct {
	wt      core.Worktree
	card    core.ApprovalCard
	callee  string
	agent   []string
	changes gitdiff.Changes
	loaded  bool
	scopes  map[string]gitdiff.Changes
	ranges  map[string]core.CommitScope
	scores  map[string]review.Score
	hashes  map[string]string
	commits []core.ShipCommit
	spaces  []core.Space
	reply   core.AgentReply
	asks    bool
	chosen  string
}

type shipTreeKey struct {
	card                         core.ID
	proposal                     int
	files                        int
	filesAt                      unsafe.Pointer
	unticked, leftOut, included  int
	untickedAt, leftAt, inAt     unsafe.Pointer
	pinned                       int
	pinnedAt                     unsafe.Pointer
	hunks                        int
	scopes                       int
	scores                       unsafe.Pointer
	agent, userEdited, foldsGen  int
	changesLoaded, leftOutOfCard int
	newer, secrets               int
	open                         bool
	steps                        uint64
	reply                        int64
	replyRead, asks              bool
	said                         uint64
	chosen                       string
	tools                        uint64
}

func sliceAt[T any](s []T) unsafe.Pointer { return unsafe.Pointer(unsafe.SliceData(s)) }

func mapAt[K comparable, V any](m map[K]V) unsafe.Pointer {
	if m == nil {
		return nil
	}
	return *(*unsafe.Pointer)(unsafe.Pointer(&m))
}

func (in shipTreeIn) key(foldsGen int) shipTreeKey {
	ch := in.wt.Changes
	scopes := 0
	for oid, s := range in.scopes {
		scopes += len(oid) + len(s.Files)*7
	}
	loaded := 0
	if in.loaded {
		loaded = 1
	}
	newer, secrets := 0, 0
	for _, p := range ch.Pinned {
		if p.Newer() {
			newer++
		}
	}
	var steps uint64
	for i, it := range in.card.Items {
		for _, f := range it.Facts {
			if f.SecretWaits() {
				secrets++
			}
		}
		x := uint64(i+1) * 1_000_003
		if it.Off {
			x ^= 1
		}
		if it.Problem != "" {
			x ^= 2
		}
		if it.StepSeen() {
			x ^= 4
		}
		x ^= uint64(len(it.Was))<<3 ^ uint64(len(it.PRNow))<<40 ^ strHash(it.Params[core.ParamMessage])<<1
		x ^= uint64(len(it.Result)) << 8
		if it.Step != nil {
			x ^= uint64(uintptr(sliceAt(it.Step.Pins))) ^ uint64(len(it.Step.Unticked))<<16 ^ uint64(it.Step.Arrived)<<24 ^ uint64(len(it.Step.Commits))<<32
			x ^= uint64(uintptr(sliceAt(it.Step.Commits))) << 5
			if p := it.Step.Pull; p != nil {
				x ^= strHash(fmt.Sprint(p.Verdict, p.InTab, p.Told, p.ByBento)) << 6
			}
		}
		steps += x
	}
	return shipTreeKey{newer: newer, secrets: secrets, card: in.card.ID, proposal: in.card.Proposal, files: len(in.changes.Files), filesAt: sliceAt(in.changes.Files),
		unticked: len(ch.Unticked), leftOut: len(ch.LeftOut), included: len(ch.Included),
		untickedAt: sliceAt(ch.Unticked), leftAt: sliceAt(ch.LeftOut), inAt: sliceAt(ch.Included),
		pinned: len(ch.Pinned), pinnedAt: sliceAt(ch.Pinned), hunks: len(ch.UntickedHunks), scopes: scopes,
		scores: mapAt(in.scores), agent: len(in.agent), userEdited: len(in.wt.UserEdited), foldsGen: foldsGen,
		changesLoaded: loaded, leftOutOfCard: len(in.card.ShipLeftOut()), open: in.card.Open(), steps: steps,
		reply: in.reply.At.UnixNano(), replyRead: in.reply.Read, asks: in.asks,
		said: strHash(in.card.CallerSaid) ^ uint64(in.card.WaitingSince.UnixNano()), chosen: in.chosen}
}

func shipCommitScope(oid string) core.CommitScope {
	return core.CommitScope{From: oid + "^", To: oid, Count: 1}
}

func shipScopeOf(c core.ShipCommit) core.CommitScope {
	s := shipCommitScope(c.OID)
	s.Remerge = c.Merge != nil && c.Merge.Read
	return s
}

func shipBringsGroup(oid string) string { return "ship:brings:" + oid }

func shipOriginScope(card core.ApprovalCard) (core.CommitScope, int) {
	newest, oldest, n := "", "", 0
	for _, c := range card.ShipCommits() {
		if !c.Pushed {
			continue
		}
		if newest == "" {
			newest = c.OID
		}
		oldest = c.OID
		n++
	}
	if n == 0 {
		return core.CommitScope{}, 0
	}
	if base, _ := card.ShipCommitsFrom(); base != "" {
		return core.CommitScope{From: base, To: newest, Count: n}, n
	}
	return core.CommitScope{From: oldest + "^", To: newest, Count: n}, n
}

func shipRemote(card core.ApprovalCard) string {
	if _, remote := card.ShipCommitsFrom(); remote != "" {
		return remote
	}
	if it, ok := shipRow(card, core.RefPush); ok && it.Step != nil && it.Step.Target.Remote != "" {
		return it.Step.Target.Remote
	}
	return "the remote"
}

func (v *commitView) buildShipRows(u *UI, in shipTreeIn) []changeRow {
	t := v.ship
	clear(t.info)
	wt := in.wt
	v.insights = review.Insights{Scores: in.scores, Hashes: in.hashes}
	v.hasInsight = in.scores != nil
	v.byImp, v.inPlace = true, false
	v.filter = nil
	v.shown, v.total, v.hiddenTicked = 0, 0, 0
	v.hidden, v.hiddenMatch, v.hideOf = hiddenFiles{}, hiddenFiles{}, hiddenFiles{}
	if v.hiddenKind == nil {
		v.hiddenKind, v.under = map[string]hideKind{}, hiddenUnder{}
	}
	clear(v.hiddenKind)
	clear(v.under)
	if v.files == nil {
		v.files = make(map[string]gitdiff.File, len(in.changes.Files))
	}
	clear(v.files)
	v.buf.files = v.buf.files[:0]
	t.order, t.folds = t.order[:0], t.folds[:0]
	t.card = in.card
	t.commits = map[string]core.ShipCommit{}
	t.newest = ""
	for _, c := range in.commits {
		t.commits[c.OID] = c
		if !c.Pushed && t.newest == "" {
			t.newest = c.OID
		}
	}
	var noReview []shipFile
	scoreOf := func(p string) review.Score { return in.scores[p] }
	reviewable := func(fs []gitdiff.File, group, label string, src shipSource, scope core.CommitScope, base map[string]string) []gitdiff.File {
		out := v.buf.cut(len(fs))
		for _, f := range fs {
			if sc := scoreOf(f.Path); sc.Fold != "" {
				noReview = append(noReview, shipFile{seg: group + "\x00" + f.Path, group: group, label: label, file: f, src: src, scope: scope,
					content: shipContent(wt, f, src, scope, base, in.hashes), quiet: true})
				continue
			}
			out = append(out, f)
		}
		return out
	}
	rows := v.buf.rows[:0]
	files := 0
	t.stepOf = map[string]string{}
	t.steps, t.owners, t.leftHome = t.steps[:0], t.owners[:0], ""
	if t.hiddenSegs == nil {
		t.hiddenSegs = map[string]bool{}
	}
	clear(t.hiddenSegs)
	own := func(owner string) {
		for len(t.owners) < len(rows) {
			t.owners = append(t.owners, owner)
		}
	}
	t.reply, t.replyName, t.replyAsks = in.reply, cmp.Or(in.callee, "the agent"), in.asks
	if in.reply.Has() {
		t.stepOf[shipReplyRow] = shipReplyRow
		line, at := replyNewest(in.reply, in.card)
		t.steps = append(t.steps, stepListRow{key: shipReplyRow, id: shipReplyRow, disc: discReply, name: t.replyName + "'s reply", tip: line, when: at})
	}
	if scope, n := shipOriginScope(in.card); n > 0 {
		gid := "ship:origin"
		label := "Already on " + shipRemote(in.card)
		count := plural(n, "commit", "commits") + " · not in this approval"
		row := stepListRow{key: shipOriginStep, id: gid, disc: discContext, name: "Already on " + shipOriginRef(in.card, wt), tip: count, dim: true, commits: n}
		if ch, ok := in.scopes["origin"]; ok {
			fs := reviewable(ch.Files, gid, "on "+shipRemote(in.card), srcScope, scope, ch.Base)
			rows = v.shipGroup(u, rows, wt, gid, label, groupShipOrigin, fs, ch.Files, srcScope, scope, "", count, true, ch.Base, nil)
			files += len(ch.Files)
			row.added, row.deleted = lineCounts(ch.Files)
		}
		own(gid)
		t.steps = append(t.steps, row)
	}
	steps := shipListSteps(in.card)
	var left []gitdiff.File
	leftAt := -1
	inSome := map[string]bool{}
	leaves := false
	for _, st := range steps {
		label := core.StepMark(st.n) + " "
		row := stepListRow{key: st.key, n: st.n, ref: st}
		if st.row && !leaves && leavesTheMac(st.it.Kind) {
			row.leaves, leaves = true, true
		}
		switch {
		case st.row && st.it.Kind == core.KindCommit:
			gid := shipStepGroup(in.card, *st.it)
			t.stepOf[gid] = st.key
			sw := wt
			sw.Changes = stepChanges(wt.Changes, in.card, *st.it)
			var draft []gitdiff.File
			if st.it.Result != core.ResultDone {
				for _, f := range in.changes.Files {
					v.files[f.Path] = f
					if review.Ticked(sw.Changes, f) {
						draft = append(draft, f)
						inSome[f.Path] = true
					}
				}
			}
			title := firstLineOf(st.it.CommitMessage())
			if title == "" {
				title = "Commit " + plural(len(draft), "file", "files")
			}
			fs := reviewable(draft, gid, "to commit", srcDraft, core.CommitScope{}, in.changes.Base)
			rows = v.shipGroup(u, rows, sw, gid, label+title, groupShipDraft, fs, draft, srcDraft, core.CommitScope{}, "", "", false, in.changes.Base, in.hashes)
			v.shipStepRow(rows, gid, st)
			own(gid)
			files += len(draft)
			if leftAt < 0 && st.it.Result != core.ResultDone {
				leftAt, t.leftHome = len(rows), gid
			}
			row.id, row.name, row.files, row.nfiles = gid, title, true, len(draft)
			row.added, row.deleted = lineCounts(draft)
			row.tip, row.dim, row.word = stepRowTip(v, rows, gid, title), st.it.Off, stepRowWord(v, rows, gid)
			row.who = "to commit"
			if row.word != "" {
				row.who = row.word
			}
		case st.row:
			r := v.shipLeafStep(in, st)
			row.id, row.name, row.dim = r.id, strings.TrimPrefix(r.label, label), st.it.Off
			row.tip, row.word, row.warn = stepLeafTip(v, &r)
		default:
			c := *st.commit
			gid := "ship:commit:" + c.OID
			t.stepOf[gid] = st.key
			scope := in.ranges[c.OID]
			ch, ok := in.scopes[c.OID]
			title := label + c.Short + " " + shipCommitTitle(c, wt.Branch)
			row.id, row.name, row.files = gid, shipCommitTitle(c, wt.Branch), true
			row.tip = c.Short + " " + c.Subject + " · " + shipWhoseWords(in.callee, c)
			row.who, row.word = shipWhoseWords(in.callee, c), shipMergeCount(c)
			if !ok {
				r := changeRow{id: gid, kind: rowGroup, group: groupShipCommit, label: title, count: "reading its files…"}
				*v.shipSet(&r) = shipRowInfo{commit: c.OID, noTick: true, noMarks: true, who: shipWhoseWords(in.callee, c), tip: c.Short + " " + c.Subject}
				rows = append(rows, r)
				own(gid)
				t.steps = append(t.steps, row)
				continue
			}
			row.added, row.deleted = lineCounts(ch.Files)
			row.nfiles = len(ch.Files)
			fs := reviewable(ch.Files, gid, "in "+c.Short, srcScope, scope, ch.Base)
			rows = v.shipGroup(u, rows, wt, gid, title, groupShipCommit, fs, ch.Files, srcScope, scope, c.OID, shipMergeCount(c), false, ch.Base, nil)
			for i := len(rows) - 1; i >= 0; i-- {
				if rows[i].id == gid {
					v.shipSet(&rows[i]).who = shipWhoseWords(in.callee, c)
					v.shipSet(&rows[i]).tip = c.Short + " " + c.Subject
					break
				}
			}
			if scope.Remerge {
				rows = v.shipBrings(u, rows, wt, in, c)
			}
			own(gid)
			files += len(ch.Files)
		}
		t.steps = append(t.steps, row)
	}
	for _, f := range in.changes.Files {
		v.files[f.Path] = f
		if !inSome[f.Path] {
			left = append(left, f)
		}
	}
	if len(left) > 0 && (leftAt >= 0 || len(in.card.CommitSteps()) == 0) {
		if t.leftHome == "" {
			t.leftHome = firstStepHome(t.steps)
		}
		var lrows []changeRow
		lrows = v.shipLeftOut(u, lrows, wt, in, left)
		if leftAt < 0 {
			rows = append(rows, lrows...)
			own(t.leftHome)
		} else {
			rows = slices.Insert(rows, leftAt, lrows...)
			for range lrows {
				t.owners = slices.Insert(t.owners, leftAt, t.leftHome)
			}
		}
		files += len(left)
	}
	t.chosen = in.chosen
	if t.chosen == "" {
		t.chosen = firstStepWithFiles(t.steps)
	}
	var quiet []shipFile
	for _, f := range noReview {
		if owner := shipOwnerOf(f.group, t.leftHome); owner == t.chosen {
			quiet = append(quiet, f)
		}
	}
	if len(quiet) > 0 {
		rows = v.shipNoReview(u, rows, wt, in, quiet)
		own(t.chosen)
	}
	v.total, v.shown = files, files
	kept := rows[:0]
	for i, r := range rows {
		if t.owners[i] != t.chosen || r.id == t.chosen {
			continue
		}
		kept = append(kept, r)
	}
	rows = kept
	if len(t.steps) == 0 && in.loaded {
		r := changeRow{id: "ship:nothing", kind: rowGroup, label: "Nothing to commit, and no commit to push"}
		*v.shipSet(&r) = shipRowInfo{noTick: true, noMarks: true}
		rows = append(rows, r)
	}
	v.buf.rows = rows
	return rows
}

func (v *commitView) shipGroup(u *UI, rows []changeRow, wt core.Worktree, gid, label string, g changeGroup, files, all []gitdiff.File, src shipSource, scope core.CommitScope, oid, count string, foldedByDefault bool, base, hashes map[string]string) []changeRow {
	t := v.ship
	head := changeRow{id: gid, kind: rowGroup, group: g, label: label, files: files}
	v.shipSet(&head).commit = oid
	v.shipSet(&head).noTick = g != groupShipDraft
	v.shipSet(&head).noMarks = false
	head.ticked, head.partial = v.tickOf(wt, files)
	head.count = cmp.Or(count, plural(len(all), "file", "files"))
	head.added, head.deleted = lineCounts(all)
	var hidden []gitdiff.File
	byImp, listed, walk := true, files, files
	step := g == groupShipDraft || g == groupShipCommit
	if step {
		files, walk, hidden, byImp = v.stepToolsPass(u, wt, gid, files, src, scope, base, hashes)
	}
	if foldedByDefault {
		head.openKey = "open:" + gid
		head.folded = !v.opened(wt.ID, head.openKey)
	}
	rows = append(rows, head)
	order := shipOrder(walk, v.insights.Scores)
	if !byImp {
		order = treePathOrder(walk)
	}
	if head.folded {
		t.folds = append(t.folds, shipPlace{file: -1, fold: shipFold{group: gid, words: label + " · " + head.count, files: len(order)}})
	} else {
		for _, f := range order {
			sf := shipFile{seg: gid + "\x00" + f.Path, group: gid, label: shipSegLabel(g, oid, shipRemote(t.card)), file: f, src: src, scope: scope,
				content: shipContent(wt, f, src, scope, base, hashes)}
			if _, _, ok := t.card.GeneratedOf(f.Path); ok {
				if sc := v.insights.Scores[f.Path]; sc.Fold == "" && sc.Why != "" {
					sf.note = sc.Why
				}
			}
			if sc := v.insights.Scores[f.Path]; sc.Mark.Level != "" {
				sf.marked, sf.markBy = sc, calleeOf(t.card)
			}
			t.order = append(t.order, sf)
			t.folds = append(t.folds, shipPlace{file: len(t.order) - 1})
		}
	}
	if head.folded {
		return rows
	}
	if step {
		v.filter = u.treeFilterFor(shipStepFilterKey(t.card.ID, gid))
		defer func() { v.filter = nil }()
	}
	v.gid = gid + ":"
	defer func() { v.gid = "" }()
	var body []changeRow
	if byImp {
		body = v.tierRows(nil, u, wt, g, files)
	} else {
		body = v.dirRows(u, wt, g, files, "", 1)
	}
	for i := range body {
		r := &body[i]
		v.shipSet(r).noTick, v.shipSet(r).noMarks = v.shipOf(&head).noTick, v.shipOf(&head).noMarks
		v.shipSet(r).commit = oid
		if r.kind != rowFile {
			continue
		}
		v.shipSet(r).seg = gid + "\x00" + r.path
		if g == groupShipDraft {
			v.shipSet(r).note, v.shipSet(r).warn = v.shipDraftNote(wt, r.path)
		}
		if _, _, ok := t.card.GeneratedOf(r.path); ok && v.shipOf(r).note == "" {
			if sc := v.insights.Scores[r.path]; sc.Fold == "" && sc.Why != "" {
				v.shipSet(r).note, v.shipSet(r).warn = sc.Why, true
			}
		}
	}
	if len(all) > len(listed) {
		body = append(body, v.shipFoldedHere(wt, g, gid, oid, listed, all))
	}
	body = append(body, v.stepHiddenRows(u, wt, g, gid, hidden)...)
	return append(rows, body...)
}

func shipMergeCount(c core.ShipCommit) string {
	switch m := c.Merge; {
	case m == nil || !m.Read:
		return ""
	case m.Clean():
		return "clean"
	}
	return "resolved " + plural(len(c.Merge.Resolved), "file", "files")
}

func (v *commitView) shipBrings(u *UI, rows []changeRow, wt core.Worktree, in shipTreeIn, c core.ShipCommit) []changeRow {
	t := v.ship
	gid := shipBringsGroup(c.OID)
	from := cmp.Or(c.Merge.From, "its other parent")
	r := changeRow{id: gid, kind: rowDir, group: groupShipCommit, depth: 1, label: "Brought from " + from, openKey: "open:" + gid}
	r.count = plural(c.Merge.Brings, "file", "files")
	r.folded = !v.opened(wt.ID, r.openKey)
	*v.shipSet(&r) = shipRowInfo{noTick: true, noMarks: true, commit: c.OID}
	ch, read := in.scopes[gid]
	if read {
		r.files = ch.Files
		r.added, r.deleted = lineCounts(ch.Files)
	}
	rows = append(rows, r)
	switch {
	case r.folded:
		return rows
	case !read:
		wait := changeRow{id: gid + ":reading", kind: rowDir, group: groupShipCommit, depth: 2, label: "Reading its files…"}
		*v.shipSet(&wait) = shipRowInfo{noTick: true, noMarks: true, commit: c.OID}
		return append(rows, wait)
	}
	scope := in.ranges[gid]
	for _, f := range treePathOrder(ch.Files) {
		t.order = append(t.order, shipFile{seg: gid + "\x00" + f.Path, group: gid, label: "from " + from, file: f, src: srcScope, scope: scope,
			content: shipContent(wt, f, srcScope, scope, ch.Base, nil), quiet: true})
		t.folds = append(t.folds, shipPlace{file: len(t.order) - 1})
	}
	v.gid = gid + ":"
	defer func() { v.gid = "" }()
	body := v.dirRows(u, wt, groupShipCommit, ch.Files, "", 2)
	for i := range body {
		b := &body[i]
		*v.shipSet(b) = shipRowInfo{noTick: true, noMarks: true, commit: c.OID}
		if b.kind == rowFile {
			v.shipSet(b).seg = gid + "\x00" + b.path
		}
	}
	return append(rows, body...)
}

func (v *commitView) shipFoldedHere(wt core.Worktree, g changeGroup, gid, oid string, files, all []gitdiff.File) changeRow {
	listed := make(map[string]bool, len(files))
	for _, f := range files {
		listed[f.Path] = true
	}
	var folded []gitdiff.File
	for _, f := range all {
		if !listed[f.Path] {
			folded = append(folded, f)
		}
	}
	r := changeRow{id: "ship:noreview:in:" + gid, kind: rowDir, group: g, depth: 1, label: review.TierNoReview.String(), files: folded,
		openKey: "open:ship:noreview"}
	r.count = plural(len(folded), "file", "files") + " · at the end of the tree"
	r.folded = true
	*v.shipSet(&r) = shipRowInfo{noTick: true, noMarks: true, commit: oid}
	return r
}

func lineCounts(files []gitdiff.File) (added, deleted int) {
	for _, f := range files {
		added += max(f.Added, 0)
		deleted += max(f.Deleted, 0)
	}
	return added, deleted
}

func (v *commitView) shipDraftNote(wt core.Worktree, p string) (string, bool) {
	if pin, ok := wt.Changes.Pin(p); ok && pin.Newer() {
		return "newer on disk than what you reviewed", true
	}
	for _, it := range v.ship.card.Items {
		for _, f := range it.Facts {
			if f.Kind == core.FactSecret && f.Path == p && f.SecretWaits() && !f.Unticked {
				return "may hold a secret: answer it under the tree", true
			}
		}
	}
	return "", false
}

func shipSegLabel(g changeGroup, oid, remote string) string {
	switch g {
	case groupShipDraft:
		return "to commit"
	case groupShipCommit:
		return "in " + short7(oid)
	case groupShipOrigin:
		return "on " + remote
	case groupShipLeftOut:
		return "left out"
	}
	return ""
}

func (v *commitView) shipLeftOut(u *UI, rows []changeRow, wt core.Worktree, in shipTreeIn, files []gitdiff.File) []changeRow {
	t := v.ship
	gid := "ship:left"
	head := changeRow{id: gid, kind: rowGroup, group: groupShipLeftOut, label: "Left out", files: files}
	v.shipSet(&head).noMarks = true
	head.ticked, head.partial = v.tickOf(wt, files)
	head.count = plural(len(files), "file", "files")
	head.folded = v.isFolded(wt.ID, head.id)
	unsaid := 0
	for _, f := range files {
		if _, _, warn := leftOutWords(in, f.Path); warn {
			unsaid++
		}
	}
	if unsaid > 0 {
		head.count += " · " + itoa(unsaid) + " not explained"
		v.shipSet(&head).warn = true
	}
	rows = append(rows, head)
	order := treePathOrder(files)
	if head.folded {
		t.folds = append(t.folds, shipPlace{file: -1, fold: shipFold{group: gid, words: "Left out · " + head.count, files: len(files)}})
		return rows
	}
	for _, f := range order {
		t.order = append(t.order, shipFile{seg: gid + "\x00" + f.Path, group: gid, label: "left out", file: f, src: srcDraft,
			content: shipContent(wt, f, srcDraft, core.CommitScope{}, in.changes.Base, in.hashes)})
		t.folds = append(t.folds, shipPlace{file: len(t.order) - 1})
	}
	v.gid = gid + ":"
	defer func() { v.gid = "" }()
	body := v.dirRows(u, wt, groupShipLeftOut, files, "", 1)
	for i := range body {
		r := &body[i]
		v.shipSet(r).noMarks = true
		if r.kind != rowFile {
			continue
		}
		v.shipSet(r).seg = gid + "\x00" + r.path
		v.shipSet(r).note, v.shipSet(r).who, v.shipSet(r).warn = leftOutWords(in, r.path)
		r.tag, r.dim = "", false
	}
	return append(rows, body...)
}

func leftOutWords(in shipTreeIn, p string) (why, who string, warn bool) {
	callee := cmp.Or(in.callee, "the agent")
	var l core.LeftOutFile
	found := false
	for _, x := range in.card.ShipLeftOut() {
		if x.Path == p {
			l, found = x, true
			break
		}
	}
	by := l.By
	if !found {
		agent := slices.ContainsFunc(in.agent, func(e string) bool { return e == p || strings.HasSuffix(e, "/"+p) })
		by = core.ChangedByOf(in.wt, func(string) bool { return agent }, p)
	}
	switch by {
	case core.ChangedByAgent:
		who = callee + "'s"
	case core.ChangedByYou:
		who = "yours"
	case core.ChangedByBoth:
		who = "yours and " + callee + "'s"
	default:
		who = "not " + callee + "'s or yours"
	}
	commit, hasCommit := shipRow(in.card, core.RefCommit)
	var step core.ShipStep
	if hasCommit && commit.Step != nil {
		step = *commit.Step
	}
	switch {
	case core.IsShipCaller(in.card.Caller):
		if f, ok := in.changesFile(p); ok {
			if r := review.LeftOut(in.wt.Changes, f); r != "" && r != review.LeftByYou {
				return string(r), "yours", false
			}
		}
		return "left out by you", "yours", false
	case hasCommit && slices.Contains(step.Files, p):
		return "you left it out", who, false
	case found && l.Why != "" && l.Bento:
		return l.Why, who, false
	case found && l.Why != "":
		return callee + ": " + l.Why, who, false
	case found:
		return callee + " didn't say why", who, true
	case hasCommit && !slices.Contains(step.Seen, p):
		return "appeared after the proposal", who, false
	case !hasCommit:
		return "this ship commits nothing", who, false
	}
	return callee + " didn't say why", who, true
}

func (in shipTreeIn) changesFile(p string) (gitdiff.File, bool) {
	for _, f := range in.changes.Files {
		if f.Path == p {
			return f, true
		}
	}
	return gitdiff.File{}, false
}

func (v *commitView) shipNoReview(u *UI, rows []changeRow, wt core.Worktree, in shipTreeIn, files []shipFile) []changeRow {
	t := v.ship
	gid := "ship:noreview"
	fs := make([]gitdiff.File, len(files))
	for i, f := range files {
		fs[i] = f.file
	}
	head := changeRow{id: gid, kind: rowGroup, group: groupShipNoReview, label: review.TierNoReview.String(), files: fs}
	*v.shipSet(&head) = shipRowInfo{noMarks: true, noTick: true}
	head.count = plural(len(files), "file", "files")
	head.openKey = "open:" + gid
	head.folded = !v.opened(wt.ID, head.openKey)
	for _, f := range fs {
		head.added += max(f.Added, 0)
		head.deleted += max(f.Deleted, 0)
	}
	rows = append(rows, head)
	if head.folded {
		t.folds = append(t.folds, shipPlace{file: -1, fold: shipFold{group: gid, words: "No review needed · " + head.count + " · generated, vendored, lock files and the like", files: len(files)}})
		return rows
	}
	for _, src := range shipNoReviewSources(in, files) {
		rid := gid + ":" + src.key
		r := changeRow{id: rid, kind: rowDir, group: groupShipNoReview, depth: 1, label: src.words, reason: src.rule}
		if src.by == review.ByDetection {
			r.madeOf = madeOf(src.rule, src.paths, in.scores)
		}
		*v.shipSet(&r) = shipRowInfo{noMarks: true, noTick: true}
		for _, f := range src.files {
			r.files = append(r.files, f.file)
			r.added += max(f.file.Added, 0)
			r.deleted += max(f.file.Deleted, 0)
		}
		r.count = plural(len(src.files), "file", "files")
		if src.label >= 0 {
			run, ok := u.state.RegenOf(in.card, src.label)
			if words, warn := regenWords(run, ok); words != "" {
				r.count = r.count + " · " + words
				v.shipSet(&r).warn = warn
			}
		}
		r.openKey = "open:" + rid
		r.folded = !v.opened(wt.ID, r.openKey)
		rows = append(rows, r)
		if r.folded {
			t.folds = append(t.folds, shipPlace{file: -1, fold: shipFold{group: rid, words: src.words + " · " + plural(len(src.files), "file", "files"), files: len(src.files)}})
			continue
		}
		for i, f := range src.files {
			fr := v.fileRow(u, wt, groupShipNoReview, f.file, 2, path.Base(f.file.Path))
			fr.id = rid + ":file:" + f.file.Path
			fr.flat = true
			*v.shipSet(&fr) = shipRowInfo{noMarks: true, noTick: true, seg: f.seg, note: src.hows[i]}
			fr.tag = ""
			rows = append(rows, fr)
			t.order = append(t.order, f)
			t.folds = append(t.folds, shipPlace{file: len(t.order) - 1})
		}
	}
	return rows
}

type shipNoReviewSource struct {
	key, words string
	rule       review.Rule
	by         review.Folder
	files      []shipFile
	paths      []string
	hows       []string
	label      int
}

func shipNoReviewSources(in shipTreeIn, files []shipFile) []*shipNoReviewSource {
	byKey := map[string]*shipNoReviewSource{}
	var all []*shipNoReviewSource
	rank := map[string]int{}
	for _, f := range files {
		p := f.file.Path
		sc := in.scores[p]
		var key, label, how string
		by, glob, what := sc.FoldedBy()
		order, labelIdx := 2, -1
		switch l, gf, ok := in.card.GeneratedOf(p); {
		case ok && gf.Confirmed():
			key, label, order = "claude:"+l.Command, sc.Fold.Label()+" · "+generatedWhy(in.card, l, gf), 0
			labelIdx = slices.IndexFunc(in.card.ShipGenerated(), func(x core.GeneratedLabel) bool { return x.Command == l.Command })
			how = "header: " + gf.Header
			if gf.Header == "" {
				how = gf.Attr
			}
			by = ""
		case by == review.ByYourRule:
			key, label, order = string(sc.Fold)+":rule:"+glob, sc.Fold.Label()+" · "+what, 1
			how = what
		default:
			key, label, how = string(sc.Fold), sc.Fold.Label()+" · bento's detection", what
		}
		src := byKey[key]
		if src == nil {
			src = &shipNoReviewSource{key: key, words: label, rule: sc.Fold, by: by, label: labelIdx}
			byKey[key] = src
			all = append(all, src)
			rank[key] = slices.Index(review.Rules, sc.Fold)*3 + order
		}
		src.files = append(src.files, f)
		src.paths = append(src.paths, p)
		src.hows = append(src.hows, how)
	}
	slices.SortStableFunc(all, func(a, b *shipNoReviewSource) int {
		if d := rank[a.key] - rank[b.key]; d != 0 {
			return d
		}
		return strings.Compare(a.key, b.key)
	})
	return all
}

func shipOrder(files []gitdiff.File, scores map[string]review.Score) []gitdiff.File {
	tierOf := func(f gitdiff.File) review.Tier {
		t := review.TierNormal
		if sc, ok := scores[f.Path]; ok {
			t = sc.Tier
		}
		if t == review.TierNoReview {
			t = review.TierLow
		}
		return t
	}
	out := make([]gitdiff.File, 0, len(files))
	for _, tier := range []review.Tier{review.TierFirst, review.TierNormal, review.TierLow} {
		var fs []gitdiff.File
		for _, f := range files {
			if tierOf(f) == tier {
				fs = append(fs, f)
			}
		}
		slices.SortStableFunc(fs, func(a, b gitdiff.File) int {
			if pa, pb := scores[a.Path].Points, scores[b.Path].Points; pa != pb {
				return cmp.Compare(pb, pa)
			}
			return strings.Compare(a.Path, b.Path)
		})
		paths := make([]string, len(fs))
		points := make([]int, len(fs))
		for i, f := range fs {
			paths[i], points[i] = f.Path, scores[f.Path].Points
		}
		for _, dg := range groupByDir(paths, points, true) {
			for _, i := range dg.files {
				out = append(out, fs[i])
			}
		}
	}
	return out
}

func treePathOrder(files []gitdiff.File) []gitdiff.File {
	out := slices.Clone(files)
	slices.SortFunc(out, func(a, b gitdiff.File) int {
		pa, pb := strings.Split(a.Path, "/"), strings.Split(b.Path, "/")
		for i := 0; i < len(pa) && i < len(pb); i++ {
			if pa[i] == pb[i] {
				continue
			}
			da, db := i < len(pa)-1, i < len(pb)-1
			if da != db {
				if da {
					return -1
				}
				return 1
			}
			return strings.Compare(pa[i], pb[i])
		}
		return cmp.Compare(len(pa), len(pb))
	})
	return out
}

func (v *commitView) shipLit() {
	t := v.ship
	if t.litFor == t.cur && t.gen == v.shipGen {
		return
	}
	t.litFor, t.gen, t.litID = t.cur, v.shipGen, ""
	if t.cur == "" {
		return
	}
	group, p, _ := strings.Cut(t.cur, "\x00")
	for _, r := range v.rows {
		switch {
		case r.kind == rowFile && v.shipOf(&r).seg == t.cur:
			t.litID = r.id
			return
		case r.folded && strings.HasPrefix(r.id, group) && slices.ContainsFunc(r.files, func(f gitdiff.File) bool { return f.Path == p }):
			t.litID = r.id
			return
		}
	}
}

func (v *commitView) shipLitRow() int {
	if v.ship == nil || v.ship.litID == "" {
		return -1
	}
	for i, r := range v.rows {
		if r.id == v.ship.litID {
			return i
		}
	}
	return -1
}

func (v *commitView) shipFirstSeg(r changeRow) string {
	if r.kind == rowFile {
		return v.shipOf(&r).seg
	}
	group := shipGroupOf(r.id)
	under := make(map[string]bool, len(r.files))
	for _, f := range r.files {
		under[f.Path] = true
	}
	for _, f := range v.ship.order {
		if f.group == group && (r.kind == rowGroup || under[f.file.Path]) {
			return f.seg
		}
	}
	for _, pl := range v.ship.folds {
		if pl.file < 0 && (pl.fold.group == r.id || pl.fold.group == group) {
			return pl.fold.group
		}
	}
	return ""
}

func shipGroupOf(id string) string {
	for _, g := range []string{"ship:draft", "ship:origin", "ship:left", "ship:noreview"} {
		if strings.HasPrefix(id, g) {
			return g
		}
	}
	for _, g := range []string{"ship:commit:", "ship:brings:", "ship:cstep:", "ship:srow:"} {
		if rest, ok := strings.CutPrefix(id, g); ok {
			oid, _, _ := strings.Cut(rest, ":")
			return g + oid
		}
	}
	return id
}

func strHash(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}
