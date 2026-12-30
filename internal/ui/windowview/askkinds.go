package windowview

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) ApprovesOnAsk(card core.ApprovalCard) bool {
	if !card.Open() || len(card.Items) == 0 || card.MCP {
		return false
	}
	_, start := card.StartRow()
	return !start
}

func (u *WindowView) OneLocalStep(card core.ApprovalCard) bool {
	if !u.ApprovesOnAsk(card) || len(card.Items) != 1 || card.Items[0].Off || card.IsShip() {
		return false
	}
	switch card.Items[0].Kind {
	case core.KindCreateWorktree, core.KindMoveChanges, core.KindRename, core.KindAddRemote:
		return true
	}
	return false
}

func (u *WindowView) ApprovedOnAsk(card core.ID) {
	if u.AskApproved == nil {
		u.AskApproved = map[core.ID]bool{}
	}
	u.AskApproved[card] = true
}

func (u *WindowView) AskDeafFor(pane core.ID, now time.Time) bool {
	for _, home := range []uiview.PromptHome{uiview.PromptPane, uiview.PromptOverview} {
		if w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]; w != nil && w.Frame+1 >= u.FrameN() && w.Deaf(u, now) {
			return true
		}
	}
	return false
}

func (u *WindowView) AskPressDeafFor(pane core.ID, now time.Time) bool {
	for _, home := range []uiview.PromptHome{uiview.PromptPane, uiview.PromptOverview} {
		if w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]; w != nil && w.Frame+1 >= u.FrameN() && w.PressDeaf(u, now) {
			return true
		}
	}
	return false
}

func (u *WindowView) CardAsks(card core.ApprovalCard, now time.Time) bool {
	if !u.CardShown(card, now) {
		return false
	}
	switch {
	case card.Revising(), u.State().CardPreparing(card):
		return false
	case card.Open(), card.State == core.CardInterrupted:
		return true
	case card.State == core.CardDone && !u.ProposalDone(card):
		_, failed := uiview.FirstUndone(card)
		return failed
	}
	return false
}

const browserAskKey = "browser:"

func (u *WindowView) collectOtherAsks(pane core.Pane, ag core.Agent, hasAgent bool, urg [uiview.SlotKinds]int8, now time.Time, out []askItem) []askItem {
	if hasAgent {
		for i := range u.State().Approvals {
			card := &u.State().Approvals[i]
			if card.Caller != pane.ID || uiview.HeldAsk(card) || !u.CardAsks(*card, now) {
				continue
			}
			group := 1
			if card.State == core.CardDone {
				group = 2
			}
			out = append(out, askItem{key: "card:" + string(card.ID) + ":" + string(card.State), Kind: uiview.SlotApproval, card: card.ID, at: card.Created, group: group})
		}
		for _, w := range u.State().MCP.SignIns {
			if w.Caller != pane.ID {
				continue
			}
			out = append(out, askItem{key: "sign-in:" + w.URL, Kind: uiview.SlotSignIn, at: w.At, group: 1})
		}
		for _, b := range u.State().MCP.Browsers {
			if b.Caller == pane.ID {
				out = append(out, askItem{key: browserAskKey + string(b.ID), Kind: uiview.SlotSignIn, at: b.At, group: 1})
			}
		}
		if urg[uiview.SlotMCPNew] > 0 {
			out = append(out, askItem{key: "mcp-new", Kind: uiview.SlotMCPNew, group: 2})
		}
		if _, put := u.State().ReminderOf(core.RemindInterrupted, ag.ID); urg[uiview.SlotInterrupted] > 0 && !ag.Resuming && !put {
			out = append(out, askItem{key: "interrupted", Kind: uiview.SlotInterrupted, at: ag.LastEventAt, group: 1})
		}
		if urg[uiview.SlotHoldAsk] > 0 {
			out = append(out, askItem{key: "hold:" + string(ag.ID), Kind: uiview.SlotHoldAsk, at: holdAt(ag), group: 1})
		}
		if lacks, ok := u.restartAsks(pane); ok {
			out = append(out, askItem{key: "restart:" + lacks, Kind: uiview.SlotRestart, group: 2})
		}
		if servers, ok := u.McpRestartAsks(pane); ok {
			out = append(out, askItem{key: mcpRestartKey + servers, Kind: uiview.SlotRestart, group: 2})
		}
		if p, ok := u.PrAfterOf(ag.WorktreeID); ok && (p.Needs() && !p.Answered && !u.ApprovedPRPreparing(ag.WorktreeID, p) || u.PrSendShown(ag.WorktreeID, ag.ID)) {
			out = append(out, askItem{key: "pr:" + uiview.Itoa(p.Need.Number), Kind: uiview.SlotPR, group: 2})
		}
	}
	_, wt, _, _ := u.State().Pane(pane.ID)
	for _, a := range u.State().ScriptAsks {
		if a.Notice == "" || a.PaneID != "" {
			continue
		}
		if slices.Contains(a.Panes, pane.ID) || a.WorktreeID != "" && a.WorktreeID == wt.ID && wt.ID != "" {
			out = append(out, askItem{key: "script:" + string(a.ID), Kind: uiview.SlotScript, at: a.At, group: 1})
		}
	}
	for _, k := range []uiview.SlotKind{uiview.SlotNetwork, uiview.SlotMemory, uiview.SlotCommand} {
		if urg[k] == uiview.SlotBlocks {
			at := time.Time{}
			if b, ok := pane.BlockOf(blockKindOf(k)); ok {
				at = b.First
			}
			out = append(out, askItem{key: "block:" + k.Key(), Kind: k, at: at, group: 2})
		}
	}
	return out
}

func blockKindOf(k uiview.SlotKind) core.BlockKind {
	switch k {
	case uiview.SlotMemory:
		return core.BlockMemory
	case uiview.SlotCommand:
		return core.BlockCommand
	}
	return core.BlockAddress
}

func (u *WindowView) askViewOf(gtx layout.Context, pane core.Pane, ag core.Agent, it askItem) uiview.SlotView {
	s := &u.Term.State(pane.ID).Slot
	where := ""
	if wt, ok := u.WorktreeByID(ag.WorktreeID); ok && ag.ID != "" {
		where = "in " + wt.DisplayName()
	}
	var v uiview.SlotView
	switch it.Kind {
	case uiview.SlotApproval:
		card, _ := u.itemCard(it)
		v = u.ApprovalAskView(gtx, card, where)
	case uiview.SlotSignIn:
		if id, ok := strings.CutPrefix(it.key, browserAskKey); ok {
			b, _ := u.State().BrowserAskOf(core.ID(id))
			v = u.BrowserBarOf(pane, ag, where, b)
			break
		}
		w, _ := u.SignInOf(pane.ID)
		for _, x := range u.State().MCP.SignIns {
			if x.Caller == pane.ID && "sign-in:"+x.URL == it.key {
				w = x
			}
		}
		v = u.SignInBarOf(pane, ag, "bar:", w)
		u.signInSheet(&v, ag, w)
	case uiview.SlotNetwork:
		if len(pane.Sandbox.Blocked) == 0 {
			v = u.AddressBlockBar(gtx, pane, ag, ag.ID != "", &s.Run)
		} else {
			v = u.WithNetworkShut(gtx, u.NetworkBar(pane, &s.Run), pane)
		}
		if len(pane.Sandbox.Blocked) == 0 {
			v.Note = uiview.JoinNonEmpty(" · ", where, v.Note)
		}
	case uiview.SlotMemory:
		v = u.MemoryBlockBar(gtx, pane, ag, ag.ID != "", &s.Run)
		v.Note = uiview.JoinNonEmpty(" · ", where, v.Note)
	case uiview.SlotCommand:
		v = u.CommandBlockBar(gtx, pane, ag, ag.ID != "", &s.Run)
	case uiview.SlotMCPNew:
		v = u.McpNewBar(pane, ag)
		v.Bold = true
		head, rest, ok := strings.Cut(v.Text, ". ")
		if ok {
			v.Text, v.Note = head, uiview.JoinNonEmpty(" · ", strings.TrimSuffix(rest, "."), v.Note)
		}
	case uiview.SlotInterrupted:
		v = u.InterruptedBar(ag, gtx.Now)
		v.Bold = true
		if parts := strings.Split(v.Text, " · "); len(parts) == 3 {
			v.Text, v.Note, v.Body = parts[0], parts[1], parts[2]+"."
			v.Title = InterruptedTitle(ag)
			v.Note, v.Body = "", ""
			if !ag.WasDue.IsZero() {
				v.Due = core.WasDueWords(ag.WasDue, gtx.Now)
			}
			v.Rows = []asksheet.Row{
				{ID: "stopped", Kind: "Stopped", Value: strings.TrimPrefix(parts[0], "Interrupted"+ag.InterruptedBy()+" ") + ", " + parts[1]},
			}
			if u.State().ResumeOff(&ag) == "" {
				v.Rows = append(v.Rows, asksheet.Row{ID: "resume", Kind: "Resume", Value: strings.TrimPrefix(parts[2], "Resume ")})
			}
		}
		for i := range v.Actions {
			if v.Actions[i].Primary {
				v.Actions[i].Chord = u.BarChord()
			}
		}
		of := core.Reminder{Kind: core.RemindInterrupted, Subject: ag.ID}
		remind := func(w core.RemindWhen) func() {
			return func() { u.Sink().Push(core.RemindLater{Of: of, When: w}) }
		}
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:remind-not-now:" + string(ag.ID), Label: core.NotNowLabel, Do: remind(core.RemindTomorrow)})
		for _, w := range core.RemindChoices {
			v.Later = append(v.Later, uiview.StripAction{Id: core.RemindItemID(w), Label: w.Label(), Do: remind(w)})
		}
	case uiview.SlotHoldAsk:
		v = u.holdAskView(pane, ag)
	case uiview.SlotRestart:
		if strings.HasPrefix(it.key, mcpRestartKey) {
			v = u.mcpRestartRow(pane, ag)
			break
		}
		v, _ = u.PaneRestartBar(pane, ag)
		v.Bold = true
		for i := range v.Actions {
			if v.Actions[i].Id == "btn:restart-lacks" {
				v.Actions[i].Primary = true
				if !u.Term.State(pane.ID).KeepsRun() {
					v.Actions[i].Chord = u.BarChord()
				}
			}
		}
	case uiview.SlotScript:
		if ask, ok := u.scriptAskOf(it); ok {
			id := "script-ask:" + string(ask.ID)
			v = uiview.SlotView{Strip: id, Accent: theme.Caution, IconInk: theme.Caution, TextID: id + ":row", Text: core.ScriptAskTitle(u.scriptSpaceName(ask), ask.Script), Ink: theme.Text, Bold: true, Caution: true}
			v.Actions = []uiview.StripAction{{Id: id + ":run-once", Label: "Run Once", Primary: true, Chord: u.BarChord(), Do: func() {
				u.Sink().Push(core.AnswerScript{AskID: ask.ID, Answer: core.RunOnce})
			}}}
		}
	case uiview.SlotPR:
		p, _ := u.PrAfterOf(ag.WorktreeID)
		v = u.PrAfterBar(pane, ag, p)
		v.Bold = true
		place := "the pull request of " + strings.TrimPrefix(where, "in ") + ", after the ship"
		if p.Need.Approved && !p.Kept {
			place = strings.TrimPrefix(where, "in ")
		}
		v.Note = uiview.JoinNonEmpty(" · ", v.Note, place)
	}
	if v.Icon == nil && !v.Loading {
		v.Icon, v.IconInk = u.Icons().Info, v.Accent
		if v.Accent == theme.Danger {
			v.Icon = u.Icons().CheckFail
		}
	}
	if v.Body == "" {
		for _, a := range v.Actions {
			if a.Primary && a.Tip != "" && !strings.HasPrefix(a.Id, "card:") {
				v.Body = a.Tip
			}
		}
	}
	return v
}

func (u *WindowView) ToldOfFailure(card core.ApprovalCard) string {
	if card.CallerName == "" {
		return ""
	}
	return u.CardCallee(card) + " was told"
}

func askMain(v uiview.SlotView) (uiview.StripAction, bool) {
	for _, a := range v.Actions {
		if a.Chord != "" {
			return a, true
		}
	}
	for _, a := range v.Actions {
		if a.Primary {
			return a, true
		}
	}
	return uiview.StripAction{}, false
}

func AskButtons(u *WindowView, v uiview.SlotView) []uiview.StripAction {
	var out []uiview.StripAction
	if v.Menu != nil {
		for _, m := range v.Menu() {
			out = append(out, uiview.StripAction{Id: "menu:" + m.Id, Label: m.Label, Tip: m.Line, Keeps: true, Do: m.Action})
		}
	}
	main, ok := askMain(v)
	for _, a := range v.Actions {
		if ok && a.Id == main.Id {
			continue
		}
		out = append(out, a)
	}
	if ok {
		out = append(out, main)
	}
	return out
}

func (u *WindowView) askViewInput(gtx layout.Context, w *PaneAsks, v uiview.SlotView) {
	for _, a := range AskButtons(u, v) {
		if u.StripButton(v.Strip, a.Id).Clicked(gtx) && (a.Keeps || !w.PressDeaf(u, gtx.Now)) && !a.Busy && a.Off == "" {
			a.Do()
			u.askAnswered(w, a)
		}
	}
}

func (u *WindowView) askAnswered(w *PaneAsks, a uiview.StripAction) {
	if w.home == uiview.PromptOverview && !a.Keeps && !strings.HasSuffix(a.Id, ":details") {
		u.PromptStateOf(w.pane, uiview.PromptOverview).Answered = true
	}
}

func (u *WindowView) askViewCard(gtx layout.Context, pane core.Pane, ag core.Agent, w *PaneAsks, it askItem, id string) layout.Dimensions {
	v := u.askViewOf(gtx, pane, ag, it)
	buttons := AskButtons(u, v)
	main, hasMain := askMain(v)
	title := v.Text
	if v.Title != "" {
		title = v.Title
	}
	if w.home == uiview.PromptOverview {
		title = askTitleOnCard(title, ag.Name)
	}
	a := asksheet.Ask{ID: id, TitleID: v.TextID, Title: title, Caution: v.Caution, Reason: v.Reason, Fact: uiview.JoinNonEmpty(" · ", v.Note, v.Tag), Due: v.Due, Rows: v.Rows}
	var others, menu []uiview.StripAction
	for _, b := range buttons {
		switch {
		case hasMain && b.Id == main.Id:
		case strings.HasPrefix(b.Id, "menu:"):
			menu = append(menu, b)
		default:
			others = append(others, b)
		}
	}
	grants := !hasMain && len(others) > 0
	if grants {
		main, hasMain, others = others[0], true, others[1:]
	}
	if len(a.Rows) == 0 && v.Body != "" {
		a.Rows = []asksheet.Row{{ID: "body", Value: v.Body}}
	}
	if len(a.Rows) == 0 && hasMain && main.Tip != "" && !strings.HasPrefix(main.Id, "card:") {
		a.Rows = []asksheet.Row{{ID: "allows", Value: main.Tip}}
	}
	var no uiview.StripAction
	switch {
	case v.Shut != nil:
		no = uiview.StripAction{Id: v.ShutID, Label: "Not Now"}
	case !grants:
		at := slices.IndexFunc(others, func(b uiview.StripAction) bool { return askNoWord(b.Label) })
		if at < 0 && len(others) > 0 {
			at = 0
		}
		if at >= 0 {
			no = others[at]
			others = slices.Delete(slices.Clone(others), at, at+1)
		}
	}
	keyed := gtx.Focused(&w.keysTag) || w.ringMoved()
	for _, b := range others {
		it := asksheet.Item{ID: b.Id, Label: b.Label, Line: b.Tip, Off: b.Off != ""}
		if grants || b.Wider {
			it.Caution = v.Caution
			a.More = append(a.More, it)
			continue
		}
		a.Dots = append(a.Dots, it)
	}
	for _, b := range menu {
		a.Dots = append(a.Dots, asksheet.Item{ID: b.Id, Label: b.Label, Line: b.Tip, Off: b.Off != ""})
	}
	if hasMain {
		kind := kit.ButtonPlain
		if main.Primary && !grants {
			kind = kit.ButtonPrimary
		}
		a.Yes = asksheet.Button{ID: main.Id, Label: main.Label, Chord: main.Chord, Kind: kind, Off: main.Off, Busy: main.Busy}
		switch {
		case grants:
			a.Yes.Chord = ""
		case u.Term.State(pane.ID).KeepsRun():
			a.Yes.ChordOff = true
		}
		if len(a.More) > 0 {
			a.More = append([]asksheet.Item{{ID: main.Id, Label: main.Label, Line: main.Tip, Caution: !grants && v.Caution}}, a.More...)
		}
	}
	if keyed {
		for i := range a.More[:min(len(a.More), len(askDigits))] {
			a.More[i].Hint = string(askDigits[i])
		}
	}
	if no.Id != "" {
		a.No = asksheet.Button{ID: no.Id, Label: no.Label, Off: no.Off, Busy: no.Busy}
		if no.Id == v.ShutID && v.Shut != nil {
			a.No.Click = v.Shut
		}
	}
	if len(v.Later) > 0 {
		a.Later = asksheet.Button{Label: core.RemindMeLabel}
		for _, b := range v.Later {
			a.LaterItems = append(a.LaterItems, asksheet.Item{ID: b.Id, Label: b.Label})
		}
	}
	a.Dots = append(a.Dots, asksheet.Item{ID: askDotKeys, Label: "Choose with the Keyboard", Hint: u.Hint(keymap.PromptKeys)})
	a.Fold = true
	h := u.askHeadParts(pane.ID, w)
	a.Small = h.Small
	a.Then = h.Then
	n, mainAt := 0, -1
	if a.No.Label != "" {
		n++
	}
	if a.Yes.Label != "" {
		mainAt = n
		n++
	}
	pressed, lit, digit := u.askKeysDigits(gtx, pane.ID, w, n, mainAt, len(a.More))
	switch {
	case lit == mainAt && mainAt >= 0:
		a.Lit = "yes"
	case lit == 0 && a.No.Label != "":
		a.Lit = "no"
	}
	act := func(b uiview.StripAction) {
		if b.Busy || b.Off != "" || b.Do == nil || !b.Keeps && w.PressDeaf(u, gtx.Now) {
			return
		}
		b.Do()
		u.askAnswered(w, b)
	}
	pressNo := func() {
		if no.Id == v.ShutID && v.Shut != nil && no.Do == nil {
			v.Shut.Click()
			return
		}
		act(no)
	}
	if digit >= 0 {
		for _, b := range append([]uiview.StripAction{main}, others...) {
			if b.Id == a.More[digit].ID {
				act(b)
				break
			}
		}
	}
	if pressed >= 0 {
		if pressed == mainAt {
			act(main)
		} else {
			pressNo()
		}
	}
	onPress := func(press asksheet.Press) {
		switch press.Kind {
		case asksheet.PressYes:
			act(main)
		case asksheet.PressNo:
			pressNo()
		case asksheet.PressMore:
			for _, b := range append([]uiview.StripAction{main}, others...) {
				if b.Id == press.ID {
					act(b)
					break
				}
			}
		case asksheet.PressLater:
			for _, b := range v.Later {
				if b.Id == press.ID {
					act(b)
				}
			}
		case asksheet.PressThen:
			h.Pick(press.ID)
		case asksheet.PressFold:
			h.Fold()
		case asksheet.PressShrink, asksheet.PressGrow:
			h.Answer(press)
		case asksheet.PressDots:
			switch press.ID {
			case askDotKeys:
				gtx.Execute(key.FocusCmd{Tag: &w.keysTag})
				u.WakeAt(gtx.Now)
			default:
				for _, b := range buttons {
					if b.Id == press.ID {
						act(b)
					}
				}
			}
		}
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d, press := w.sheet.Layout(u.MenusOf(), gtx, &a)
			onPress(press)
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if it.Kind != uiview.SlotPR {
				return layout.Dimensions{}
			}
			return u.PrSendUnder(gtx, ag)
		}),
	)
	return dims
}

func askTitleOnCard(title, agent string) string {
	for _, who := range []string{agent, "The agent", "the agent"} {
		switch {
		case who == "":
		case strings.HasPrefix(title, who+"'s "):
			return "Its " + strings.TrimPrefix(title, who+"'s ")
		case strings.HasPrefix(title, who+" "):
			return uiview.UpperFirst(strings.TrimPrefix(title, who+" "))
		}
	}
	return title
}

func InterruptedTitle(ag core.Agent) string {
	if ag.CutByHelper {
		return kit.CmpOr(ag.Name, "The agent") + " was interrupted when Bento's daemon stopped"
	}
	if ag.CutByExit {
		return kit.CmpOr(ag.Name, "The agent") + " was interrupted when its program ended"
	}
	return kit.CmpOr(ag.Name, "The agent") + " was interrupted by bento's restart"
}

func askNoWord(label string) bool {
	switch label {
	case "Discard", "Not Now", core.NotNowLabel, "Cancel", "Don't Allow", "Dismiss", "Stop Here", "Leave It Stopped", "Mark All as Idle", "Keep Mine", "Don't Use It", "Don't Run":
		return true
	}
	return strings.HasPrefix(label, "Cancel ")
}

const (
	askDotKeys = "ask:keyboard"
)

func (u *WindowView) askCardOfChange(gtx layout.Context, pane core.Pane, ag core.Agent, w *PaneAsks, card core.ApprovalCard, id string) layout.Dimensions {
	gtx.Constraints.Min.Y = 0
	names, lits := []string{"reject", "approve"}, []string{"no", "yes"}
	if card.IsShip() {
		names, lits = []string{"reject", "approve", uiview.ShipReviewName}, []string{"no", "other", "yes"}
	}
	pressed, lit := u.askKeys(gtx, pane.ID, w, len(names), len(names)-1)
	switch {
	case pressed < 0 || w.Deaf(u, gtx.Now):
	case names[pressed] == uiview.ShipReviewName:
		u.reviewOnAsk(card, w.home == uiview.PromptOverview)
	default:
		u.SetCardPress(card.ID, names[pressed])
	}
	litName := ""
	if lit >= 0 {
		litName = lits[lit]
	}
	return u.CardAsk(gtx, card, id, u.askHeadParts(pane.ID, w), w.PressDeaf(u, gtx.Now), litName, w.home == uiview.PromptOverview)
}

func (u *WindowView) scriptAskOf(it askItem) (core.ScriptAsk, bool) {
	if it.Kind != uiview.SlotScript {
		return core.ScriptAsk{}, false
	}
	id := core.ID(strings.TrimPrefix(it.key, "script:"))
	for _, a := range u.State().ScriptAsks {
		if a.ID == id {
			return a, true
		}
	}
	return core.ScriptAsk{}, false
}

func (u *WindowView) scriptSpaceName(a core.ScriptAsk) string {
	for _, sp := range u.State().Spaces {
		if sp.ID == a.SpaceID {
			return sp.Name
		}
	}
	return a.Repo
}

func (u *WindowView) askScriptCard(gtx layout.Context, pane core.Pane, w *PaneAsks, it askItem, id string) layout.Dimensions {
	ask, ok := u.scriptAskOf(it)
	if !ok {
		return layout.Dimensions{}
	}
	a := ScriptAskSheet(u.scriptSpaceName(ask), ask)
	if u.Term.State(pane.ID).KeepsRun() {
		a.Yes.Chord = ""
	}
	a.Dots = append(a.Dots, asksheet.Item{ID: askDotKeys, Label: "Choose with the Keyboard", Hint: u.Hint(keymap.PromptKeys)})
	a.Fold = true
	h := u.askHeadParts(pane.ID, w)
	a.Small = h.Small
	a.Then = h.Then
	a.Deaf = w.PressDeaf(u, gtx.Now)
	pressed, lit := u.askKeys(gtx, pane.ID, w, 2, 1)
	switch lit {
	case 0:
		a.Lit = "no"
	case 1:
		a.Lit = "yes"
	}
	switch pressed {
	case 0:
		u.answerScript(w, ask, asksheet.Press{Kind: asksheet.PressNo})
	case 1:
		u.answerScript(w, ask, asksheet.Press{Kind: asksheet.PressYes})
	}
	dims, press := w.sheet.Layout(u.MenusOf(), gtx, &a)
	switch {
	case press.Kind == asksheet.PressThen:
		h.Pick(press.ID)
	case press.Kind == asksheet.PressFold:
		h.Fold()
	case press.Kind == asksheet.PressShrink || press.Kind == asksheet.PressGrow:
		h.Answer(press)
	case press.Kind == asksheet.PressDots && press.ID == askDotKeys:
		gtx.Execute(key.FocusCmd{Tag: &w.keysTag})
		u.WakeAt(gtx.Now)
	case press.Kind == asksheet.PressDots && press.ID == "settings":
		for _, sp := range u.State().Spaces {
			if sp.ID == ask.SpaceID {
				u.OpenSpaceSettingsOn(sp, uiview.SpaceTabScripts)
			}
		}
	default:
		u.answerScript(w, ask, press)
	}
	return dims
}

func (u *WindowView) answerScript(w *PaneAsks, ask core.ScriptAsk, p asksheet.Press) {
	if c := ScriptAskAnswer(ask, p); c != nil {
		u.Sink().Push(c)
		u.askAnswered(w, uiview.StripAction{})
	}
}

func (u *WindowView) ScriptAskShown(id core.ID) bool {
	key := "script:" + string(id)
	for _, w := range u.Asks {
		if w.Frame+1 >= u.FrameN() && slices.ContainsFunc(w.Items, func(it askItem) bool { return it.key == key }) {
			return true
		}
	}
	return false
}

func (u *WindowView) askMcpNewCard(gtx layout.Context, pane core.Pane, w *PaneAsks, a asksheet.Ask) layout.Dimensions {
	if u.Term.State(pane.ID).KeepsRun() {
		a.Yes.Chord = ""
	}
	a.Dots = append(a.Dots, asksheet.Item{ID: askDotKeys, Label: "Choose with the Keyboard", Hint: u.Hint(keymap.PromptKeys)})
	a.Fold = true
	h := u.askHeadParts(pane.ID, w)
	a.Small = h.Small
	a.Then = append(a.Then, h.Then...)
	a.Deaf = w.PressDeaf(u, gtx.Now)
	pressed, lit := u.askKeys(gtx, pane.ID, w, 2, 1)
	switch lit {
	case 0:
		a.Lit = "no"
	case 1:
		a.Lit = "yes"
	}
	answer := func(p asksheet.Press) {
		u.McpNewAnswer(pane, p)
		if p.Kind != asksheet.PressDots {
			u.askAnswered(w, uiview.StripAction{})
		}
	}
	switch pressed {
	case 0:
		answer(asksheet.Press{Kind: asksheet.PressNo})
	case 1:
		answer(asksheet.Press{Kind: asksheet.PressYes})
	}
	dims, press := w.sheet.Layout(u.MenusOf(), gtx, &a)
	switch {
	case press.Kind == asksheet.PressThen:
		if press.ID != "more" {
			h.Pick(press.ID)
		}
	case press.Kind == asksheet.PressFold:
		h.Fold()
	case press.Kind == asksheet.PressShrink || press.Kind == asksheet.PressGrow:
		h.Answer(press)
	case press.Kind == asksheet.PressDots && press.ID == askDotKeys:
		gtx.Execute(key.FocusCmd{Tag: &w.keysTag})
		u.WakeAt(gtx.Now)
	case press.Kind != asksheet.PressNone:
		answer(press)
	}
	return dims
}

func (u *WindowView) restartAsks(pane core.Pane) (key string, ok bool) {
	if pane.RestartNext != nil {
		return "", false
	}
	lacks := restart.Restartable(u.PaneLacks(pane))
	if len(lacks) == 0 || !u.OwnRestart(pane, lacks) {
		return "", false
	}
	keys := make([]string, len(lacks))
	for i, l := range lacks {
		keys[i] = l.Key
	}
	key = strings.Join(keys, ",")
	return key, u.RestartPutAway[pane.ID] != key
}

const mcpRestartKey = "mcp-restart:"

func (u *WindowView) mcpRestartRow(pane core.Pane, ag core.Agent) uiview.SlotView {
	a, ok := u.McpRestartAsk(pane, ag)
	if !ok {
		return uiview.SlotView{}
	}
	v := uiview.SlotView{Strip: "mcp-restart-row:" + string(pane.ID), Accent: uiview.SbAmber(), Icon: u.Icons().Restart, IconInk: uiview.SbAmber(),
		TextID: a.TitleID, Text: a.Title, Ink: theme.Text, Bold: true}
	no, yes := a.No, a.Yes
	v.Actions = []uiview.StripAction{
		{Id: no.ID, Label: no.Label, Do: func() { u.McpRestartAnswer(pane, asksheet.Press{Kind: asksheet.PressNo}) }},
		{Id: yes.ID, Label: yes.Label, Primary: true, Do: func() { u.McpRestartAnswer(pane, asksheet.Press{Kind: asksheet.PressYes}) }},
	}
	if a.Other.Label != "" {
		other := a.Other
		v.Actions = slices.Insert(v.Actions, 1, uiview.StripAction{Id: other.ID, Label: other.Label, Do: func() { u.McpRestartAnswer(pane, asksheet.Press{Kind: asksheet.PressOther}) }})
	}
	if !u.Term.State(pane.ID).KeepsRun() {
		v.Actions[len(v.Actions)-1].Chord = u.BarChord()
	}
	return v
}

func (u *WindowView) askRestartCard(gtx layout.Context, pane core.Pane, w *PaneAsks, it askItem, a asksheet.Ask) layout.Dimensions {
	return u.askRemEnvSheet(gtx, pane, w, a, func(p asksheet.Press) {
		if p.Kind != asksheet.PressNo {
			u.RestartAnswer(pane, p)
			return
		}
		if u.RestartPutAway == nil {
			u.RestartPutAway = map[core.ID]string{}
		}
		u.RestartPutAway[pane.ID] = strings.TrimPrefix(it.key, "restart:")
		u.WakeAt(gtx.Now)
	})
}

func (u *WindowView) askRemEnvSheet(gtx layout.Context, pane core.Pane, w *PaneAsks, a asksheet.Ask, answer func(asksheet.Press)) layout.Dimensions {
	if u.Term.State(pane.ID).KeepsRun() {
		a.Yes.ChordOff = true
	}
	a.Dots = append(a.Dots, asksheet.Item{ID: askDotKeys, Label: "Choose with the Keyboard", Hint: u.Hint(keymap.PromptKeys)})
	a.Fold = true
	h := u.askHeadParts(pane.ID, w)
	a.Small = h.Small
	a.Then = h.Then
	a.Deaf = w.PressDeaf(u, gtx.Now)
	n, yesAt := 0, -1
	if a.No.Label != "" {
		n++
	}
	if a.Yes.Label != "" {
		yesAt = n
		n++
	}
	pressed, lit := u.askKeys(gtx, pane.ID, w, n, yesAt)
	switch {
	case lit == yesAt && yesAt >= 0:
		a.Lit = "yes"
	case lit == 0 && a.No.Label != "":
		a.Lit = "no"
	}
	act := func(p asksheet.Press) {
		answer(p)
		u.askAnswered(w, uiview.StripAction{})
	}
	switch {
	case pressed < 0:
	case pressed == yesAt:
		act(asksheet.Press{Kind: asksheet.PressYes})
	default:
		act(asksheet.Press{Kind: asksheet.PressNo})
	}
	dims, press := w.sheet.Layout(u.MenusOf(), gtx, &a)
	switch {
	case press.Kind == asksheet.PressNone:
	case press.Kind == asksheet.PressThen:
		h.Pick(press.ID)
	case press.Kind == asksheet.PressFold:
		h.Fold()
	case press.Kind == asksheet.PressShrink || press.Kind == asksheet.PressGrow:
		h.Answer(press)
	case press.Kind == asksheet.PressDots && press.ID == askDotKeys:
		gtx.Execute(key.FocusCmd{Tag: &w.keysTag})
		u.WakeAt(gtx.Now)
	case a.Deaf:
	default:
		act(press)
	}
	return dims
}

func (u *WindowView) signInSheet(v *uiview.SlotView, ag core.Agent, w core.MCPSignIn) {
	who := kit.CmpOr(ag.Name, "the agent")
	for i := range v.Actions {
		a := &v.Actions[i]
		switch {
		case strings.HasPrefix(a.Id, "btn:mcp-dont-use:"):
			a.Label = "Not Now"
		case strings.HasPrefix(a.Id, "btn:mcp-bar-copy-link:") && a.Label == "Copy Link":
			a.Label = "Copy Sign-In Link"
		}
	}
	var cancel, dots []menus.MenuItem
	if v.Menu != nil {
		for _, m := range v.Menu() {
			if strings.HasPrefix(m.Id, "mcp-bar-cancel-sign-in:") {
				cancel = append(cancel, m)
			} else {
				dots = append(dots, m)
			}
		}
		v.Menu = nil
		if len(dots) > 0 {
			v.Menu = func() []menus.MenuItem { return dots }
		}
	}
	if !v.Loading {
		call := who + "'s call waits"
		if w.CallGone {
			call = who + "'s call ended: your answer goes to it as a message, and it"
		}
		v.Title = call + " for you to sign in to " + w.Server
		if w.Again {
			v.Title += " again"
		}
		v.Body = ""
		if len(v.Rows) == 0 {
			v.Rows = []asksheet.Row{
				{ID: "opens", Kind: "Opens", Value: w.Server + "'s sign-in page in your browser"},
				{ID: "kept", Kind: "Kept", Value: "in the Keychain as \"bento MCP\", never given to " + who},
			}
		}
		return
	}
	v.Title = "Waiting for " + w.Server + "'s sign-in in your browser"
	v.Body = ""
	var keep []uiview.StripAction
	for _, a := range v.Actions {
		if !strings.HasPrefix(a.Id, "btn:mcp-dont-use:") {
			keep = append(keep, a)
		}
	}
	for _, m := range cancel {
		keep = append(keep, uiview.StripAction{Id: m.Id, Label: "Cancel", Keeps: true, Do: m.Action})
	}
	v.Actions = keep
}
