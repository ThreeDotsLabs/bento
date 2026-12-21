package settingsview

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type historyPage struct {
	filter string
	land   core.ID
	chips  map[string]*widget.Clickable
	undo   map[core.ID]*widget.Clickable
	idx    historyIndex
}

type historyIndex struct {
	n    int
	rev  int
	last core.ID
	rows map[historyRow]core.SettingsChange
	mac  []string
}

type historyRow struct {
	space core.ID
	key   string
	side  core.ChangeSide
}

func (u *SettingsView) historyIndex() *historyIndex {
	h := u.State().SettingsHistory
	ix := &u.Settings.history.idx
	last := core.ID("")
	if len(h) > 0 {
		last = h[len(h)-1].ID
	}
	rev := u.State().SettingsHistoryRev
	if ix.rows != nil && ix.n == len(h) && ix.last == last && ix.rev == rev {
		return ix
	}
	*ix = historyIndex{n: len(h), rev: rev, last: last, rows: map[historyRow]core.SettingsChange{}}
	for _, c := range h {
		k := historyRow{c.SpaceID, c.Key, c.Side}
		old, ok := ix.rows[k]
		if !ok && c.ThisMac() {
			ix.mac = append(ix.mac, c.Key)
		}
		if !ok || !c.At.Before(old.At) {
			ix.rows[k] = c
		}
	}
	return ix
}

func (u *SettingsView) lastChange(space core.ID, side core.ChangeSide, keys ...string) (core.SettingsChange, bool) {
	ix := u.historyIndex()
	var out core.SettingsChange
	found := false
	for _, k := range keys {
		if c, ok := ix.rows[historyRow{space, k, side}]; ok && (!found || c.At.After(out.At)) {
			out, found = c, true
		}
	}
	return out, found
}

func historyWhen(now, t time.Time) string {
	t = t.Local()
	switch days := int(DayStart(now).Sub(DayStart(t)).Hours()/24 + 0.5); {
	case days == 0:
		return "today " + t.Format("15:04")
	case days == 1:
		return "yesterday " + t.Format("15:04")
	case t.Year() == now.Local().Year():
		return t.Format("Mon 2 Jan 15:04")
	}
	return t.Format("2 Jan 2006")
}

func HistoryWho(c core.SettingsChange) string {
	switch {
	case c.Key == core.RepoTrustKey && c.By == core.SetByHand && c.Why != "":
		return c.Why
	case c.Why == core.UnaskedWhy:
		c.Why = ""
	}
	var w string
	quote := true
	switch c.By {
	case core.SetByHand:
		w = "you, in Settings"
	case core.SetByYou:
		w = "you"
		if c.On != "" {
			w += ", " + c.On
		}
	case core.SetByTyping:
		w = "you, typed in Search"
	case core.SetByConcierge:
		w = "the Concierge, approved by you on its card"
	case core.SetByConciergeAtOnce:
		w = "the Concierge, at once"
	case core.SetByAgent:
		w = cmp.Or(c.Agent, "an agent") + ", approved by you on its card"
	case core.SetByTeam:
		w, quote = "the team", false
		switch {
		case c.From.By != "" && c.From.Hash != "":
			w += " · " + c.From.By + ", commit " + uiview.ShortOID(c.From.Hash)
		case c.From.By != "":
			w += " · " + c.From.By
		case c.From.Hash != "":
			w += " · commit " + uiview.ShortOID(c.From.Hash)
		}
	case core.SetByItself:
		w, quote = "the tool itself: a newer release, as its updates say", false
		if core.IsRemEnvServerKey(c.Key) {
			w = "bento itself"
		}
	case core.SetByUndo:
		w = "you, with Undo This"
	case core.SetByAgentAsked:
		w = cmp.Or(c.Agent, "an agent") + " asked · you allowed " + cmp.Or(c.On, "once")
	case core.SetByAgentTool:
		w = cmp.Or(c.Agent, "an agent") + ", with " + c.On
	case core.SetByAgentAtOnce:
		w = cmp.Or(c.Agent, "an agent") + ", at once: allowed"
	case core.SetByUpdate:
		w, quote = "bento's update", false
	case core.SetByYouInProposal:
		w = "you, in the Concierge's proposal · it proposed " + cmp.Or(c.ProposedLabel, c.Proposed, "not set")
		if c.Added {
			w = "you, in the Concierge's proposal · a row you added"
		}
	default:
		w = string(c.By)
	}
	if c.By != core.SetByTeam && c.From.Hash != "" {
		w += " · committed as " + uiview.ShortOID(c.From.Hash)
	}
	switch {
	case c.Why == "":
	case quote:
		w += " · “" + c.Why + "”"
	default:
		w += " · " + c.Why
	}
	return w
}

func HistoryNoteWords(c core.SettingsChange, now time.Time) string {
	return "set " + historyWhen(now, c.At) + " by " + HistoryWho(c)
}

func historyWhere(c core.SettingsChange) string {
	switch {
	case c.Why == core.UnaskedWhy:
		return c.SpaceName + "'s space.yml applied without asking"
	case c.Key == core.RepoTrustKey:
		return c.SpaceName + "'s repository set to " + trustWord(c.After)
	case isTeamAnswerKey(c.Key):
		return c.SpaceName + "'s space.yml › " + c.Label
	}
	if core.IsForwardKey(c.Key) {
		return c.Label
	}
	if c.ThisMac() {
		if r, ok := appsettings.Find(c.Key); ok && c.Kind != core.ChangeOfSpace {
			return r.Page + " › " + r.PlaceOf(c.Label)
		}
		return c.Label
	}
	if c.Kind != core.ChangeOfSpace {
		if r, ok := spacesettings.Find(c.Key); ok {
			return c.SpaceName + " › " + r.Page() + " › " + c.Label
		}
	}
	return c.SpaceName + " › " + c.Label
}

func historyWhat(c core.SettingsChange) string {
	if c.Kind == core.ChangeOfSpace && c.Key == core.SpaceKeyFolder {
		if c.After == "" {
			return "closed · was at " + c.Before
		}
		return "added · at " + c.After
	}
	switch {
	case c.Key == core.RepoTrustKey:
		return trustWord(c.Before) + " → " + trustWord(c.After)
	case c.Why == core.UnaskedWhy:
		return c.Label + ": " + cmp.Or(c.BeforeWords(), "not set") + " → " + cmp.Or(c.AfterWords(), "not set")
	}
	before, after := c.BeforeWords(), c.AfterWords()
	if c.Kind == core.ChangeOfPermission {
		before, after = levelAlias(before), levelAlias(after)
	}
	return before + " → " + after
}

func levelAlias(w string) string {
	switch w {
	case "Runs":
		return "Allow"
	case "Asks":
		return "Ask"
	}
	return w
}

const (
	HistoryPageNote = "Every change of a setting, a space or a permission: who made it and why. Undo This changes it back, as a new change. Kept 90 days."
	HistoryPageHelp = "What you allow for one tab, one task or until bento quits is listed too. A grant ending by itself, when its tab closes, its task ends or bento quits, isn't listed; the grant's entry says until when. Each row's latest change is kept after 90 days, so the row can show who set it."
)

func historySideWord(c core.SettingsChange) string {
	switch {
	case c.By == core.SetByTeam:
		return ""
	case c.Side == core.SideYou:
		return "yours"
	case c.Side == core.SideTeam:
		return "for the team"
	}
	return ""
}

func historyWidened(c core.SettingsChange) bool {
	switch {
	case c.Why == core.UnaskedWhy:
		return true
	case c.Key == core.RepoTrustKey:
		return strings.EqualFold(c.After, core.RepoTrustTrusted)
	case core.IsForwardKey(c.Key):
		return c.After != ""
	case c.Grant != nil:
		return c.Before == "" && c.After != "" && GrantWider(core.Standing{Ref: *c.Grant})
	case c.Kind == core.ChangeOfPermission:
		return ruleRank(c.After) > ruleRank(c.Before)
	case c.SpaceID != "" && c.Kind != core.ChangeOfSpace:
		if r, ok := spacesettings.Find(c.Key); ok {
			return r.Direction(c.Before, c.After) == spacesettings.Looser
		}
	}
	return false
}

func ruleRank(word string) int {
	if r, ok := core.ParseMCPRule(word); ok {
		switch r {
		case core.MCPRuleOff:
			return 0
		case core.MCPRuleRuns:
			return 2
		}
	}
	return 1
}

func (u *SettingsView) historyRows(b *PageRows) {
	hp := &u.Settings.history
	b.Group("history", "", nil)
	b.OnPage(0, u.Area("settings:history-lead", u.NoteColour(HistoryPageNote, theme.TextDim)))
	b.found("settings:history", "History", HistoryPageNote+" "+HistoryPageHelp)
	b.OnPage(12, u.historyFilters)
	q := core.HistoryQuery{}
	switch hp.filter {
	case "":
	case "mac":
		q.ThisMac = true
	default:
		q.Space = core.ID(hp.filter)
	}
	changes := u.State().SettingsChanges(q)
	if len(changes) == 0 {
		b.OnPage(16, u.Area("history-empty", u.NoteColour("No changes here yet.", theme.TextDim)))
		return
	}
	now := u.Now()
	first := len(b.rows)
	b.next = 12
	for _, c := range changes {
		b.InGroup(func(gtx layout.Context) layout.Dimensions { return u.historyEntry(gtx, c, now) })
	}
	if hp.land != "" {
		if i := slices.IndexFunc(changes, func(c core.SettingsChange) bool { return c.ID == hp.land }); i >= 0 {
			l := u.Settings.pageList(uiview.PageHistory)
			l.Position = layout.Position{BeforeEnd: true, First: max(0, first+i-2)}
			u.Settings.landed = landing{page: uiview.PageHistory, row: first + i, mark: uiview.LiveRow{Lit: true}}
		}
		hp.land = ""
	}
}

type historyFilter struct{ id, name, label string }

func (u *SettingsView) historyFilterList() []historyFilter {
	out := []historyFilter{{"", "Everywhere", "all"}, {"mac", "bento", "mac"}}
	seen := map[core.ID]bool{}
	for _, c := range slices.Backward(u.State().SettingsHistory) {
		if c.SpaceID == "" || seen[c.SpaceID] {
			continue
		}
		seen[c.SpaceID] = true
		name := c.SpaceName
		if sp, ok := u.State().Space(c.SpaceID); ok {
			name = sp.Name
		}
		out = append(out, historyFilter{string(c.SpaceID), name, name})
	}
	return out
}

func (u *SettingsView) historyFilters(gtx layout.Context) layout.Dimensions {
	hp := &u.Settings.history
	list := u.historyFilterList()
	ids, words := make([]string, len(list)), make([]string, len(list))
	on := 0
	for i, f := range list {
		ids[i], words[i] = f.label, f.name
		if hp.filter == f.id {
			on = i
		}
	}
	return u.LookTrack(gtx, "history-filter", ids, words, on, kit.ArrowChooses, func(i int) {
		hp.filter = list[i].id
		u.Settings.pageList(uiview.PageHistory).Position = layout.Position{}
	})
}

const historyWhenWidth = 120

func (u *SettingsView) historyEntry(gtx layout.Context, c core.SettingsChange, now time.Time) layout.Dimensions {
	hp := &u.Settings.history
	if hp.undo == nil {
		hp.undo = map[core.ID]*widget.Clickable{}
	}
	undo := hp.undo[c.ID]
	if undo == nil {
		undo = &widget.Clickable{}
		hp.undo[c.ID] = undo
	}
	why := u.State().SettingsUndoWhy(c)
	if why == "" && undo.Clicked(gtx) {
		u.Sink().Push(core.UndoSettingsChange{ID: c.ID})
	}
	widened := historyWidened(c)
	who := HistoryWho(c)
	if side := historySideWord(c); side != "" {
		who += " · " + side
	}
	id := string(c.ID)
	return u.Area("history-row:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 9, Bottom: 9, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(historyWhenWidth), gtx.Dp(historyWhenWidth)
							return layout.Inset{Top: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, historyWhen(now, c.At)).Layout)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							children := []layout.FlexChild{
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, historyWhere(c))
											l.MaxLines = 2
											if !widened {
												return l.Layout(gtx)
											}
											return u.CautionBefore(gtx, "history-row:"+id, l.Layout)
										}),
									)
								}),
								kit.Vspace(2),
								layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, historyWhat(c)).Layout),
								kit.Vspace(2),
								layout.Rigid(u.Area("history-who:"+id, u.NoteColour(who, theme.TextDim))),
							}
							if why != "" {
								children = append(children, kit.Vspace(2), layout.Rigid(u.Area("history-cant:"+id, u.NoteColour("Undo This can't: "+why, theme.TextDim))))
							} else if later, ok := u.State().LaterChange(c); ok {
								children = append(children, kit.Vspace(2), layout.Rigid(u.Area("history-later:"+id,
									u.NoteColour("Undo This writes "+c.BeforeWords()+" over the later change: "+later.AfterWords()+", by "+HistoryWho(later), theme.Text))))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								if why != "" {
									return u.disabledSmallButton(gtx, "btn:undo-this:"+id, "Undo This")
								}
								return u.SmallButton(gtx, undo, "btn:undo-this:"+id, "Undo This", false)
							})
						}),
					)
				})
			}),
		)
	})(gtx)
}

func (u *SettingsView) OpenSettingsHistory(filter string, change core.ID) {
	u.OpenSettingsAt(uiview.PageHistory)
	if u.ShownDialog().Kind() != uiview.DialogSettings || u.Settings.Page != uiview.PageHistory {
		return
	}
	u.Settings.history.filter, u.Settings.history.land = filter, change
}

func (u *SettingsView) filterChip(gtx layout.Context, c *widget.Clickable, label, name string, on bool) layout.Dimensions {
	return u.Ringed(gtx, c, gtx.Dp(10), func(gtx layout.Context) layout.Dimensions {
		return u.filterChipFace(gtx, c, label, name, on)
	})
}

func (u *SettingsView) filterChipFace(gtx layout.Context, c *widget.Clickable, label, name string, on bool) layout.Dimensions {
	return c.Layout(gtx, kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(on).Add(gtx.Ops)
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				held := u.Held(c, label)
				kit.ChipFace(gtx, gtx.Constraints.Min, on, c.Hovered(), held)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				ink := theme.TextDim
				if on {
					ink = theme.Text
				}
				return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, name).Layout)
			},
		)
	}))
}

func trustWord(v string) string {
	switch {
	case strings.EqualFold(v, core.RepoTrustTrusted):
		return "Trusted"
	case strings.EqualFold(v, core.RepoTrustRestricted):
		return "Restricted"
	}
	return v
}

func isTeamAnswerKey(key string) bool {
	return strings.HasPrefix(key, core.TeamKeptKey("")) || strings.HasPrefix(key, core.TeamUndoneKey(""))
}
