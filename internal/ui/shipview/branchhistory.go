package shipview

import (
	"fmt"
	"gioui.org/io/key"
	"image"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const OwnMost = 5 * gitdiff.HistoryPage

var ShowMoreLabel = fmt.Sprintf("Show %d More", core.HistoryStep)

const narrowHistory unit.Dp = 260

type LogView struct {
	changes, history              widget.Clickable
	pick                          menus.Menu
	search                        widget.Clickable
	fold, more                    widget.Clickable
	retry, clear                  widget.Clickable
	rows                          map[string]*logRow
	list                          widget.List
	at                            map[core.ID]layout.Position
	listFor                       core.ID
	gone                          map[core.ID]string
	place                         string
	keys                          listKeys
	leftKeyed                     string
	Frame, ListFrame, listBrFrame int
	items                         []historyItem
	itemsKey                      historyItemsKey
	itemsGen, drawnGen            int
	top                           map[core.ID]string
	Commit                        WindowCommit
}

type logRow struct {
	click widget.Clickable
	seen  int
}

func (r *logRow) LastSeen() int { return r.seen }

func (l *LogView) row(oid string) *widget.Clickable {
	if l.rows == nil {
		l.rows = map[string]*logRow{}
	}
	r, ok := l.rows[oid]
	if !ok {
		r = &logRow{}
		l.rows[oid] = r
	}
	r.seen = l.Frame
	return &r.click
}

func (u *ShipView) logFilter(wt core.ID) *uiview.TreeFilter {
	f := u.TreeFilterFor("history:" + string(wt))
	f.Hint, f.Noun = "Filter by subject, author, hash", "commit"
	return f
}

func (u *ShipView) BranchSide(wt core.Worktree) core.BranchSide {
	nothing := false
	if u.Branches() != nil {
		if info, ok := u.Branches().BranchInfo(wt.ID); ok {
			nothing = info.IsBase || (info.Err == "" && info.Commits == 0)
		}
	}
	return wt.PR.Branch.SideOf(nothing)
}

func (v *PullsView) sideSwitch(u *ShipView, gtx layout.Context, wt core.Worktree, side core.BranchSide) layout.Dimensions {
	l := &u.Log
	if l.changes.Clicked(gtx) && side != core.SideChanges {
		u.Sink().Push(core.SetBranchSide{WorktreeID: wt.ID, Side: core.SideChanges})
	}
	if l.history.Clicked(gtx) && side != core.SideHistory {
		u.Sink().Push(core.SetBranchSide{WorktreeID: wt.ID, Side: core.SideHistory})
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.SegmentedAcross(gtx, kit.ControlRegular,
			kit.Segment{Click: &l.changes, ID: "branch:side:changes", On: side == core.SideChanges, Name: "Changes"},
			kit.Segment{Click: &l.history, ID: "branch:side:history", On: side == core.SideHistory, Name: "History"},
		)
	})
}

func (u *ShipView) historyTools(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	l := &u.Log
	f := u.logFilter(wt.ID)
	if l.search.Clicked(gtx) {
		u.SetFocusArea(uiview.AreaBranch)
		if f.Open {
			f.Close()
		} else {
			f.Show()
		}
	}
	if l.ListFrame < l.Frame-1 {
		return layout.Dimensions{}
	}
	return u.TextTip(gtx, "history:filter", "Filter Commits", func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &l.search, "history:filter", u.Icons().Search, f.Open, 22)
	})
}

func commitsWords(n int) string {
	if n == 1 {
		return "1 commit"
	}
	return Thousands(n) + " commits"
}

type historyItem struct {
	kind   historyKind
	commit gitdiff.Commit
	text   string
}

type historyKind uint8

const (
	itemCommit historyKind = iota
	itemDay
	itemMainLine
	itemFold
	itemEnd
	itemShallow
	itemReading
	itemFailed
)

func (v *PullsView) layoutHistory(u *ShipView, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	l := &u.Log
	l.Frame++
	uiview.SweepRowStates(l.rows, l.Frame)
	h := wt.PR.Branch.History
	if h.Open != "" {
		return v.layoutWindowCommit(u, gtx, wt, core.SideHistory)
	}
	if u.Logs() == nil {
		return u.EmptyHint(gtx, "Git is not connected.")
	}
	l.ListFrame, l.listBrFrame = l.Frame, u.Br.Frame
	l.Commit.SeenList(wt.ID, core.SideHistory)
	facts, ok, err := u.Logs().LogFacts(wt.ID, h.Ref)
	if l.gone == nil {
		l.gone = map[core.ID]string{}
	}
	if h.Ref == "" {
		delete(l.gone, wt.ID)
	}
	if ok && facts.Missing && h.Ref != "" && gtx.Enabled() && l.gone[wt.ID] != h.Ref {
		l.gone[wt.ID] = h.Ref
		u.Sink().Push(core.HistoryRefGone{WorktreeID: wt.ID, Ref: h.Ref})
	}
	l.place = u.logPlace(wt)
	f := u.logFilter(wt.ID)
	u.TreeFilterInput(gtx, f, uiview.TreeFilterNav{Step: func(int) {}, Open: func() {}})
	if l.retry.Clicked(gtx) {
		u.Logs().RetryLog(wt.ID)
	}
	if l.clear.Clicked(gtx) {
		f.Close()
	}
	total, totalOK := u.Logs().LogCount(wt.ID, h.Ref, gitdiff.LogAll)
	count := ""
	switch {
	case err != nil:
	case ok && facts.Empty:
		count = "no commits"
	case totalOK:
		count = commitsWords(total)
	}
	var matches []gitdiff.Commit
	filtering := f.Active() && ok && err == nil && !facts.Empty
	matchesOK := false
	if filtering {
		var of int
		var ferr error
		matches, of, matchesOK, ferr = u.Logs().FilterLog(wt.ID, h.Ref, f.Query())
		if ferr != nil {
			err = ferr
		}
		if of > 0 {
			count = fmt.Sprintf("%s of %s", Thousands(len(matches)), commitsWords(of))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.historyHead(u, gtx, wt, facts, ok, count)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutTreeFilter(gtx, f, "history", uiview.AreaBranch, "", false)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.Gone == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx,
				u.Area("history:gone", u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), h.Gone+" was deleted").Layout))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case err != nil:
				return v.historyFailed(u, gtx, wt, err)
			case !ok:
				return u.LoadingHint(gtx, "Reading history…", u.readLoad(wt.ID, "git is reading", "the history", "load/history"))
			case facts.Empty || facts.Missing:
				return layout.Inset{Left: theme.Pad * 2, Top: theme.Pad}.Layout(gtx, u.Area("history:empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No commits yet").Layout))
			case filtering && !matchesOK:
				return u.LoadingHint(gtx, "Reading history…", u.readLoad(wt.ID, "git is reading", "the history", "load/history"))
			case filtering && len(matches) == 0:
				return v.historyNoMatch(u, gtx, f.Query())
			}
			var items []historyItem
			if filtering {
				items = dayItems(gtx, nil, matches)
			} else {
				items = v.historyItems(u, gtx, wt, facts, total, totalOK)
			}
			return v.historyList(u, gtx, wt, facts, items)
		}),
	)
}

func (v *PullsView) historyHead(u *ShipView, gtx layout.Context, wt core.Worktree, facts gitdiff.LogFacts, ok bool, count string) layout.Dimensions {
	l := &u.Log
	name := facts.Name
	if !ok || name == "" {
		name = cmpOr(wt.PR.Branch.History.Ref, wt.Branch)
	}
	l.pick.Area.Activation = pointer.ButtonPrimary
	l.pick.Area.AbsolutePosition = true
	l.pick.Width = 260
	l.pick.AtTicked = true
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Branch, theme.IconInline, theme.TextDim)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				trigger := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.Area("history:pick", func(gtx layout.Context) layout.Dimensions {
						return kit.ValueFace(gtx, &l.pick.Over, l.pick.IsOpen(), func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.Area("history:ref:"+name, func(gtx layout.Context) layout.Dimensions {
									return u.MiddleCutLabel(gtx, theme.FontMonoBold, theme.TextSizeMono, theme.Text, name)
								})),
								kit.Hspace(4),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.SmallIconColour(gtx, u.Icons().Dropdown, theme.IconInline, theme.TextFaint)
								}),
							)
						})
					})(gtx)
				}
				return l.pick.LayoutLazy(u.MenusOf(), gtx, trigger, func() []menus.MenuItem { return u.historyPicks(wt, facts) })
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if count == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area("history:count:"+count, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout))
			}),
		)
	})
}

func (u *ShipView) historyPicks(wt core.Worktree, facts gitdiff.LogFacts) []menus.MenuItem {
	m := &u.Log.pick
	m.FilterHint = ""
	if len(facts.Branches) > 12 {
		m.FilterHint = "Filter " + kit.Plural(len(facts.Branches), "branch", "branches")
	}
	q := strings.ToLower(m.FilterText())
	var local, remote []menus.MenuItem
	for i, b := range facts.Branches {
		if q != "" && !strings.Contains(strings.ToLower(b), q) {
			continue
		}
		it := menus.MenuItem{Id: "history-ref:" + b, Label: b, Radio: true, TickSlot: true, Ticked: b == facts.Name}
		ref := b
		it.Action = func() { u.Sink().Push(core.PickHistoryRef{WorktreeID: wt.ID, Ref: ref}) }
		if i >= facts.Local {
			remote = append(remote, it)
		} else {
			local = append(local, it)
		}
	}
	if facts.Detached {
		local = append([]menus.MenuItem{{Id: "history-ref:" + facts.Name, Label: facts.Name, Radio: true, TickSlot: true, Ticked: true,
			Action: func() { u.Sink().Push(core.PickHistoryRef{WorktreeID: wt.ID}) }}}, local...)
	}
	if len(local) > 0 && len(remote) > 0 {
		local = append(local, menus.Separator())
	}
	return append(local, remote...)
}

func (v *PullsView) historyItems(u *ShipView, gtx layout.Context, wt core.Worktree, facts gitdiff.LogFacts, total int, totalOK bool) []historyItem {
	h := wt.PR.Branch.History
	logs := u.Logs()
	shown := h.ShownOr()
	n := shown
	if facts.Folds() {
		n = OwnMost
	}
	r := historyReads{facts: facts, total: total, totalOK: totalOK, mainOpen: h.MainOpen, day: DayOf(gtx.Now, gtx.Now.AddDate(0, 0, -1))}
	var ownErr, mainsErr error
	r.own, r.ownMore, r.ownOK, ownErr = logs.LogPage(wt.ID, h.Ref, gitdiff.LogOwn, n)
	if facts.Folds() {
		r.defTotal, r.defOK = logs.LogCount(wt.ID, h.Ref, gitdiff.LogDefault)
		if h.MainOpen {
			r.mains, r.mainsMore, r.mainsOK, mainsErr = logs.LogPage(wt.ID, h.Ref, gitdiff.LogDefault, shown)
		}
	}
	if ownErr != nil {
		r.ownErr = ownErr.Error()
	}
	if mainsErr != nil {
		r.mainsErr = mainsErr.Error()
	}
	l := &u.Log
	if key := r.key(); key != l.itemsKey || l.items == nil {
		l.itemsKey, l.items = key, v.buildHistoryItems(gtx, r)
		l.itemsGen++
	}
	return l.items
}

type historyReads struct {
	facts              gitdiff.LogFacts
	own, mains         []gitdiff.Commit
	ownMore, ownOK     bool
	mainsMore, mainsOK bool
	mainOpen           bool
	total, defTotal    int
	totalOK, defOK     bool
	day                string
	ownErr, mainsErr   string
}

type historyItemsKey struct {
	tip, def, ownEnds, mainEnds string
	own, mains                  int
	flags                       [7]bool
	total, defTotal             int
	day, errs                   string
}

func ends(cs []gitdiff.Commit) string {
	if len(cs) == 0 {
		return ""
	}
	return cs[0].OID + cs[len(cs)-1].OID
}

func (r historyReads) key() historyItemsKey {
	f := r.facts
	return historyItemsKey{
		tip: f.Tip + f.DefaultTip, def: f.Default, ownEnds: ends(r.own), mainEnds: ends(r.mains),
		own: len(r.own), mains: len(r.mains),
		flags: [7]bool{r.ownMore, r.ownOK, r.mainsMore, r.mainsOK, r.mainOpen, f.Shallow, r.totalOK || r.defOK},
		total: r.total, defTotal: r.defTotal, day: r.day, errs: r.ownErr + "\x00" + r.mainsErr,
	}
}

func (v *PullsView) buildHistoryItems(gtx layout.Context, r historyReads) []historyItem {
	facts := r.facts
	items := dayItems(gtx, nil, r.own)
	if r.ownErr != "" {
		return append(items, historyItem{kind: itemFailed, text: r.ownErr})
	}
	if !r.ownOK {
		return append(items, historyItem{kind: itemReading})
	}
	if !facts.Folds() {
		return v.historyEnd(items, facts, len(r.own), r.ownMore, r.total, r.totalOK)
	}
	items = append(items, historyItem{kind: itemMainLine, text: facts.Default})
	if !r.mainOpen {
		text := ""
		if r.defOK {
			text = commitsWords(r.defTotal)
		}
		return append(items, historyItem{kind: itemFold, text: text})
	}
	items = dayItems(gtx, items, r.mains)
	if r.mainsErr != "" {
		return append(items, historyItem{kind: itemFailed, text: r.mainsErr})
	}
	if !r.mainsOK {
		return append(items, historyItem{kind: itemReading})
	}
	return v.historyEnd(items, facts, len(r.mains), r.mainsMore, r.defTotal, r.defOK)
}

func (v *PullsView) historyEnd(items []historyItem, facts gitdiff.LogFacts, loaded int, more bool, total int, totalOK bool) []historyItem {
	if totalOK && loaded >= total {
		more = false
	}
	switch {
	case more:
		text := commitsWords(loaded)
		if totalOK {
			text = fmt.Sprintf("%s of %s", Thousands(loaded), commitsWords(total))
		}
		return append(items, historyItem{kind: itemEnd, text: text})
	case facts.Shallow:
		return append(items, historyItem{kind: itemShallow})
	}
	return items
}

func dayItems(gtx layout.Context, items []historyItem, commits []gitdiff.Commit) []historyItem {
	last := ""
	for _, c := range commits {
		if d := DayOf(gtx.Now, c.When); d != last {
			items = append(items, historyItem{kind: itemDay, text: d})
			last = d
		}
		items = append(items, historyItem{kind: itemCommit, commit: c})
	}
	return items
}

func (v *PullsView) historyList(u *ShipView, gtx layout.Context, wt core.Worktree, facts gitdiff.LogFacts, items []historyItem) layout.Dimensions {
	l := &u.Log
	h := wt.PR.Branch.History
	if l.listFor != wt.ID {
		if l.at == nil {
			l.at = map[core.ID]layout.Position{}
		}
		if l.listFor != "" {
			l.at[l.listFor] = l.list.Position
		}
		l.list.Position, l.listFor = l.at[wt.ID], wt.ID
	}
	for _, it := range items {
		if it.kind == itemCommit && l.row(it.commit.OID).Clicked(gtx) {
			u.Sink().Push(core.OpenWindowCommit{WorktreeID: wt.ID, OID: it.commit.OID, From: core.SideHistory})
		}
	}
	if l.fold.Clicked(gtx) {
		u.Sink().Push(core.ShowDefaultCommits{WorktreeID: wt.ID, Open: true})
	}
	if l.more.Clicked(gtx) {
		u.Sink().Push(core.ShowMoreHistory{WorktreeID: wt.ID})
	}
	narrow := gtx.Constraints.Max.X < gtx.Dp(narrowHistory)
	l.list.Axis = layout.Vertical
	anchored := len(items) > 0 && len(l.items) > 0 && &items[0] == &l.items[0]
	if anchored && l.drawnGen != l.itemsGen {
		l.drawnGen = l.itemsGen
		if top := l.top[wt.ID]; top != "" {
			for k, it := range items {
				if it.kind == itemCommit && it.commit.OID == top {
					l.list.Position.First = k
					break
				}
			}
		}
	}
	dims := u.Area("history:list", func(gtx layout.Context) layout.Dimensions {
		return v.historyLines(u, gtx, facts, items, h.Left, narrow)
	})(gtx)
	if anchored {
		if l.top == nil {
			l.top = map[core.ID]string{}
		}
		delete(l.top, wt.ID)
		if l.list.Position.First > 0 || l.list.Position.Offset > 0 {
			for k := l.list.Position.First; k < len(items); k++ {
				if items[k].kind == itemCommit {
					l.top[wt.ID] = items[k].commit.OID
					break
				}
			}
		}
	}
	return dims
}

func (v *PullsView) historyLines(u *ShipView, gtx layout.Context, facts gitdiff.LogFacts, items []historyItem, left string, narrow bool) layout.Dimensions {
	l := &u.Log
	l.keys.reset(len(items))
	for k, it := range items {
		switch it.kind {
		case itemCommit:
			l.keys.add("history:row:"+it.commit.Short, k, l.row(it.commit.OID))
		case itemFold:
			l.keys.add("history:fold", k, &l.fold)
		case itemEnd:
			l.keys.add("history:more", k, &l.more)
		}
	}
	if left != "" && left != l.leftKeyed {
		l.leftKeyed = left
		for _, it := range items {
			if it.kind == itemCommit && it.commit.OID == left {
				l.keys.lit = "history:row:" + it.commit.Short
			}
		}
	}
	keyed := func(id string, w layout.Widget) layout.Widget {
		if !l.keys.lights(id) || u.FocusArea() != uiview.AreaBranch {
			return w
		}
		return func(gtx layout.Context) layout.Dimensions {
			return u.KeyedRow(gtx, true, gtx.Dp(theme.Radius), kit.LabelledBox("history:keyed:"+id, w))
		}
	}
	return kit.LayoutList(gtx, &l.list.List, len(items), func(gtx layout.Context, k int) layout.Dimensions {
		it := items[k]
		switch it.kind {
		case itemDay:
			return u.CommitDay(gtx, it.text)
		case itemMainLine:
			return v.mainLine(u, gtx, it.text)
		case itemFold:
			return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(keyed("history:fold", func(gtx layout.Context) layout.Dimensions {
						return u.ButtonWith(gtx, &l.fold, "history:fold", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, "Show "+facts.Default+"'s commits"))
					})),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if it.text == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area("history:fold-count:"+it.text, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.text).Layout))
					}),
				)
			})
		case itemEnd:
			return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(keyed("history:more", func(gtx layout.Context) layout.Dimensions {
						return u.ButtonWith(gtx, &l.more, "history:more", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, ShowMoreLabel))
					})),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Area("history:end:"+it.text, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.text).Layout))
					}),
				)
			})
		case itemShallow:
			return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx,
				u.Area("history:shallow", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "History ends here: this clone is shallow").Layout))
		case itemFailed:
			return v.historyFailedIn(u, gtx, l.place, it.text)
		case itemReading:
			return layout.Inset{Left: theme.Pad * 2, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx,
				u.Area("history:reading", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading history…").Layout))
		}
		return v.historyRow(u, gtx, it.commit, facts, left, narrow)
	})
}

func (v *PullsView) historyRow(u *ShipView, gtx layout.Context, c gitdiff.Commit, facts gitdiff.LogFacts, left string, narrow bool) layout.Dimensions {
	l := &u.Log
	var lead layout.Widget
	if facts.Unpushed[c.OID] {
		lead = func(gtx layout.Context) layout.Dimensions {
			return u.TextTip(gtx, "history:up:"+c.Short, "Not pushed", u.Area("history:not-pushed:"+c.Short, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Up, 12, theme.TextFaint)
			}))
		}
	}
	row := func(gtx layout.Context) layout.Dimensions {
		id := "history:row:" + c.Short
		lit := l.keys.lights(id)
		return u.ClickRowInAt(gtx, l.row(c.OID), id, lit || c.OID == left, u.FocusArea() == uiview.AreaBranch, 24, func(gtx layout.Context) layout.Dimensions {
			short := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Short).Layout
			if c.OID == left {
				short = kit.LabelledBox("history:left:"+c.Short, short)
			}
			if lit && u.FocusArea() == uiview.AreaBranch {
				short = kit.LabelledBox("history:keyed:"+id, short)
			}
			return u.CommitRowLine(gtx, c, short, lead, nil, !narrow)
		})
	}
	if narrow {
		return u.Tipped(gtx, "history:who:"+c.Short, CommitWho(c), row)
	}
	return row(gtx)
}

func (v *PullsView) mainLine(u *ShipView, gtx layout.Context, name string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad, Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Branch, 12, theme.TextDim)
			}),
			kit.Hspace(4),
			layout.Rigid(u.Area("history:main-line:"+name, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout)),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return kit.Hline(theme.Border)(gtx)
			}),
		)
	})
}

func (v *PullsView) historyFailed(u *ShipView, gtx layout.Context, wt core.Worktree, err error) layout.Dimensions {
	return v.historyFailedIn(u, gtx, u.logPlace(wt), err.Error())
}

func (u *ShipView) logPlace(wt core.Worktree) string {
	return u.State().PlaceName(wt.RemEnv)
}

func (v *PullsView) historyFailedIn(u *ShipView, gtx layout.Context, place, why string) layout.Dimensions {
	l := &u.Log
	return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("history:failed", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "Couldn't read the history").Layout)),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "git log failed on "+place+": "+why)
				lb.MaxLines = 4
				return u.Area("history:failed-why", lb.Layout)(gtx)
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return u.ButtonWith(gtx, &l.retry, "history:retry", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, "Retry"))
			}),
		)
	})
}

func (v *PullsView) historyNoMatch(u *ShipView, gtx layout.Context, q string) layout.Dimensions {
	l := &u.Log
	gtx.Constraints.Min = image.Point{}
	return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				lb := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No commit matches “"+q+"”")
				lb.MaxLines = 2
				return u.Area("history:no-match", lb.Layout)(gtx)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &l.clear, "history:clear", "Clear")
			}),
		)
	})
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (u *ShipView) NavigateHistory(e key.Event) bool {
	l := &u.Log
	if l.ListFrame != l.Frame || l.ListFrame == 0 || u.Br.Frame != l.listBrFrame {
		return false
	}
	return l.keys.key(&l.list.List, e)
}

func (u *ShipView) HistoryLitForTest() string { return u.Log.keys.lit }

func (u *ShipView) HistoryTopForTest(wt core.ID) string { return u.Log.top[wt] }

func (u *ShipView) HistoryFirstForTest() int { return u.Log.list.Position.First }
