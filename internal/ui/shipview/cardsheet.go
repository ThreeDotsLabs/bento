package shipview

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CardSheetOpts struct {
	ID        string
	Home      uiview.HomeKind
	Head      *uiview.AskHeadParts
	Deaf      bool
	OwnGroups bool
	Lit       string
	InCard    bool
	Keys      func(gtx layout.Context)
}

const (
	cardDotLarger   = "large"
	cardDotClose    = "close"
	cardDotShowIn   = "show-in-settings"
	cardDotKeyboard = "ask:keyboard"
	cardMoreSession = "concierge-allow-session"
	cardMoreShow    = "agent-allow-show"
	cardMoreTab     = "agent-allow-tab"
	cardMoreSpace   = "agent-allow-space"
	cardDotTurnOff  = "changes:"
)

func (u *ShipView) SheetTitle(card core.ApprovalCard, overview bool) (string, bool) {
	if !u.sentenced(card) {
		return u.CardTitle(card), u.State().TitleWidens(card)
	}
	who := u.cardWho(card)
	if overview {
		who = ""
	}
	return u.State().CardSentence(card, who, u.cardLogin(card))
}

func (u *ShipView) sentenced(card core.ApprovalCard) bool {
	switch {
	case !card.Open(), card.Revising(), card.Ask:
		return false
	case card.MCP && len(card.Items) == 1:
		return false
	case card.InterruptedByUser && card.Caller == core.CallerConcierge:
		return false
	}
	return true
}

func (u *ShipView) cardWho(card core.ApprovalCard) string {
	if card.Caller == core.CallerConcierge {
		return "The Concierge"
	}
	if who := u.CardCallee(card); who != "the agent" {
		return who
	}
	return "The agent"
}

func (u *ShipView) cardLogin(card core.ApprovalCard) string {
	login, site := "", ""
	for _, it := range card.Items {
		if !it.Off && it.Kind == core.KindShareFeedback && u.Pulls() != nil {
			if site != "" && site != "GitHub" {
				return ""
			}
			site, login = uiview.GitHubSite, u.HostAuthOf("").Login
			continue
		}
		if it.Off || it.Kind.LeavesApp() == "" {
			continue
		}
		s := u.hostOfItem(it).Words.Site
		if site != "" && s != site {
			return ""
		}
		site, login = s, u.itemAuth(it).Login
	}
	return login
}

func (u *ShipView) shipFourFit(gtx layout.Context, no, signIn string, card core.ApprovalCard, chord string) string {
	room := gtx.Constraints.Max.X - gtx.Dp(kit.ControlRegular.Height()-8+3*theme.Pad) -
		u.shipFootButtonW(gtx, no, "") - u.shipFootButtonW(gtx, signIn, "") - u.shipFootButtonW(gtx, uiview.ShipReviewLabel, chord)
	if u.shipFootButtonW(gtx, card.ActionLabel(), "") <= room {
		return card.ActionLabel()
	}
	return card.ShortActionLabel()
}

func (u *ShipView) CardSheet(gtx layout.Context, card, newer core.ApprovalCard, o CardSheetOpts, well layout.Widget) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	_, batch := u.CardBatch(card)
	foot := u.CardFootButtons(card, w, batch, newer, gtx.Now)
	cid := "card:" + string(card.Caller)
	title, caution := u.SheetTitle(card, o.Home == uiview.HomeOverview || o.InCard)
	titleID := o.ID + ":title"
	if o.Home == uiview.HomeAsk {
		titleID = cid + ":title"
	}
	a := asksheet.Ask{ID: o.ID, TitleID: titleID, Title: title, Caution: caution, Reason: card.Reason(), Deaf: o.Deaf, Lit: o.Lit, Well: well, OwnGroups: o.OwnGroups,
		Dots: w.dots[:0], More: w.more[:0], Concierge: card.Caller == core.CallerConcierge}
	if o.Home == uiview.HomeSheet {
		a.FootKeys = "ask"
	}
	if card.Open() {
		a.Notices = u.CardNotices(card)
	}
	behind := newer.ID != ""
	if len(card.ChangedAfter) > 0 && card.Open() {
		a.Warn = ChangedAfterLine(card)
	}
	var no string
	for _, b := range foot {
		switch {
		case b.Name == "reject":
			a.No = asksheet.Button{ID: cid + ":reject", Label: b.Label, Off: b.Why, Click: b.Click}
			no = b.Label
		case b.Name == "approve" && batch > 0:
			a.More = append(a.More, asksheet.Item{ID: cid + ":approve", Label: b.Label, Line: b.Why, Off: b.Why != ""})
		case b.Name == uiview.FeedbackSignInName:
			a.Other = asksheet.Button{ID: cid + ":" + b.Name, Label: b.Label, Kind: kit.ButtonPlain}
		case b.Name == uiview.ShipSignInName:
			a.LinkByOther = true
			a.Link = asksheet.Button{ID: cid + ":" + b.Name, Label: b.Label, Kind: kit.ButtonPlain}
		case b.Name == uiview.HandOpenName && !b.Primary:
			a.Other = asksheet.Button{ID: cid + ":" + b.Name, Label: b.Label, Kind: kit.ButtonPlain, Off: b.Why, Click: b.Click}
		case b.Name == "send" || b.Name == "approve" && batch == 0 || b.Name == uiview.HandOpenName:
			kind := kit.ButtonPlain
			if b.Primary {
				kind = kit.ButtonPrimary
			}
			a.Yes = asksheet.Button{ID: cid + ":" + b.Name, Label: b.Label, Kind: kind, Off: b.Why, Click: b.Click}
			if b.Chord {
				a.Yes.Chord, a.Yes.ChordOff = u.BarChord(), o.Home == uiview.HomeAsk && u.ShipTermLineTyped(card.Caller)
			}
		default:
			item := asksheet.Item{ID: cid + ":" + b.Name, Label: b.Label, Line: kit.CmpOr(b.Why, b.Tip), Off: b.Why != ""}
			if b.Name == "review-settings" {
				item.Hint = u.Hint(keymap.ReviewProposal)
			}
			a.Dots = append(a.Dots, item)
		}
	}
	if o.Home == uiview.HomeAsk && u.State().CardPreparing(card) && a.Yes.Off == "" && a.Yes.Label != "" {
		a.Yes.Off = uiview.UpperFirst(u.CardCallee(card)) + " is " + core.PreparingWords(card) + " this card: it asks when it is done"
	}
	wt := card.ShipFor()
	if _, ok := uiview.HandInFoot(card); !ok {
		if rows, only := card.HandRows(); only && len(rows) > 1 && a.Waits == "" {
			a.Waits = uiview.HandEachWords
		}
	}
	if a.Yes.Label != "" && batch == 0 && a.Yes.ID != cid+":"+uiview.HandOpenName {
		avail := gtx.Constraints.Max.X - gtx.Dp(26+2*theme.Pad+26) - u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, keymap.Spell("⌘↩"))
		before := []string{no}
		if wt != "" {
			before = append(before, uiview.ShipReviewLabel)
		}
		live := u.LiveCard(card)
		a.Yes.Label, _ = u.shipFit(gtx, avail, before, live.ActionLabel(), live.ShortActionLabel(), "")
		if a.LinkByOther && wt != "" {
			a.Yes.Label = u.shipFourFit(gtx, no, a.Link.Label, live, u.BarChord())
		}
		for _, sp := range live.TeamAllowSpaces() {
			a.Under = append(a.Under, asksheet.Under{Label: core.TeamAllowVerb, Line: core.TeamAllowLine(sp)})
		}
		if offer, ok := u.State().SessionAllowOffer(card); ok && card.Blocked() == "" && !behind {
			a.More = append(a.More, asksheet.Item{ID: cardMoreSession, Label: offer.Label,
				Line: offer.Words.Line() + " " + uiview.UpperFirst(offer.Words.Not) + ".", Caution: true})
		}
		if offer, ok := u.State().ShowAllowOffer(card); ok && card.Blocked() == "" && !behind {
			a.More = append(a.More, asksheet.Item{ID: cardMoreShow, Label: offer.Label,
				Line: offer.Words.Line() + " " + uiview.UpperFirst(offer.Words.Not) + ".", Grants: true})
		}
		if offer, ok := u.State().ChangeAllowOffer(card); ok && card.Blocked() == "" && !behind {
			a.More = append(a.More,
				asksheet.Item{ID: cardMoreTab, Label: offer.Tab.Label, Line: offer.Tab.Line(), Grants: true},
				asksheet.Item{ID: cardMoreSpace, Label: offer.Space.Label, Line: offer.Space.Line(), Caution: true})
		}
	}
	if card.Open() && !behind {
		for _, off := range u.State().ChangeOffOffers(card) {
			a.Dots = append(a.Dots, asksheet.Item{ID: cid + ":" + cardDotTurnOff + off.ID, Label: off.Label, Line: off.Line})
		}
		if line, ok := u.State().CardTallyLine(card, gtx.Now); ok && a.Yes.Label != "" {
			a.Aside = asksheet.Aside{Text: line.Text, Link: line.Link, Opens: "more", LightAt: cardMoreSpace}
			if line.Discarded {
				a.Aside.Opens, a.Aside.LightAt = "dots", cid+":"+cardDotTurnOff+line.OffID
			}
		}
	}
	if wt != "" && a.Yes.Label != "" {
		a.Other = a.Yes
		a.Other.Kind, a.Other.Chord, a.Other.ChordOff = kit.ButtonPlain, "", false
		if a.LinkByOther {
			a.Other.OffUnder = true
			if line := u.shipSignInGoes(card); line != "" {
				a.Other.Off, a.Other.OffUnder = line, false
			}
		}
		a.Yes = asksheet.Button{ID: cid + ":" + uiview.ShipReviewName, Label: uiview.ShipReviewLabel, Kind: a.Yes.Kind, Chord: a.Yes.Chord, ChordOff: a.Yes.ChordOff}
	}
	if card.Danger() && batch == 0 {
		switch {
		case a.Other.Label != "":
			a.Other.Kind = kit.ButtonDanger
		case a.Yes.Label != "":
			a.Yes.Kind = kit.ButtonDanger
		}
	}
	a.Dots = u.sideItems(card, cid, a.Dots)
	if _, ok := firstSetting(card); ok || hasRule(card) {
		a.Dots = append(a.Dots, asksheet.Item{ID: cid + ":" + cardDotShowIn, Label: "Show in Settings"})
	}
	for i, it := range card.Items {
		if !githubRow(it.Kind) || it.Param("number") == "" {
			continue
		}
		label := "Open #" + it.Param("number")
		if it.Param("thread") != "" {
			label = "Open the Thread on #" + it.Param("number")
		} else if slices.ContainsFunc(card.Items[:i], func(o core.ApprovalItem) bool {
			return githubRow(o.Kind) && o.Param("thread") == "" && o.Param("number") == it.Param("number")
		}) {
			continue
		}
		a.Dots = append(a.Dots, asksheet.Item{ID: cid + ":row:" + string(it.ID) + ":open-thread", Label: label})
	}
	switch o.Home {
	case uiview.HomeColumn, uiview.HomeAsk:
		if wt == "" {
			a.Dots = append(a.Dots, asksheet.Item{ID: cid + ":" + cardDotLarger, Label: "Show Larger"})
		}
	case uiview.HomeSheet:
		a.Dots = append(a.Dots, asksheet.Item{ID: o.ID + ":" + cardDotClose, Label: "Close"})
	}
	if o.Keys != nil {
		a.Dots = append(a.Dots, asksheet.Item{ID: cardDotKeyboard, Label: "Choose with the Keyboard", Hint: u.Hint(keymap.PromptKeys)})
	}
	o.Head.Apply(&a)
	for _, b := range foot {
		if (b.Name == "approve" || b.Name == "reject" || b.Name == "send" || b.Name == uiview.HandOpenName) && b.Click != nil && b.Click.Clicked(gtx) {
			w.Press = b.Name
		}
	}
	w.dots, w.more = a.Dots, a.More
	dims, press := w.Sheet.Layout(u.MenusOf(), gtx, &a)
	if press.Kind == asksheet.PressYes && wt != "" {
		u.ReviewShip(card, o.InCard)
	} else if press.Kind != asksheet.PressNone {
		u.cardSheetPress(gtx, card, o, press, foot)
	}
	return dims
}

func (u *ShipView) cardSheetPress(gtx layout.Context, card core.ApprovalCard, o CardSheetOpts, press asksheet.Press, foot []uiview.FootButton) {
	w := u.CardWidgets(card.ID)
	cid := "card:" + string(card.Caller)
	if o.Head.Answer(press) {
		return
	}
	switch press.Kind {
	case asksheet.PressOther:
		if i := slices.IndexFunc(foot, func(b uiview.FootButton) bool { return b.Name == uiview.FeedbackSignInName }); i >= 0 && !o.Deaf {
			foot[i].Do()
		}
	case asksheet.PressLink:
		if i := slices.IndexFunc(foot, func(b uiview.FootButton) bool { return b.Name == uiview.ShipSignInName }); i >= 0 && !o.Deaf {
			foot[i].Do()
		}
	case asksheet.PressMore:
		switch press.ID {
		case cid + ":approve":
			w.Press = "approve"
			u.WakeAt(gtx.Now)
		case cardMoreSession:
			if card.Open() && card.Blocked() == "" && !o.Deaf {
				u.ApproveCard(core.ApproveCard{CardID: card.ID, AllowSession: true, At: gtx.Now})
			}
		case cardMoreShow:
			if card.Open() && card.Blocked() == "" && !o.Deaf {
				u.ApproveCard(core.ApproveCard{CardID: card.ID, AllowShow: true, At: gtx.Now})
			}
		case cardMoreTab, cardMoreSpace:
			if card.Open() && card.Blocked() == "" && !o.Deaf {
				u.ApproveCard(core.ApproveCard{CardID: card.ID, AllowTab: press.ID == cardMoreTab, AllowSpace: press.ID == cardMoreSpace, At: gtx.Now})
			}
		}
	case asksheet.PressDots:
		if row := openThreadOf(press.ID); row != "" {
			for _, it := range card.Items {
				n, _ := strconv.Atoi(it.Param("number"))
				if string(it.ID) != row || n == 0 {
					continue
				}
				if wt, ok := u.rowPRWorktree(card, it); ok {
					u.Sink().Push(core.OpenPR{WorktreeID: wt, Number: n, As: core.TabPR, At: core.ID(it.Param("thread"))})
				}
			}
			return
		}
		if id, ok := strings.CutPrefix(press.ID, cid+":"+cardDotTurnOff); ok {
			for _, off := range u.State().ChangeOffOffers(card) {
				if off.ID == id && card.Open() && !o.Deaf {
					u.Sink().Push(core.TurnChangesOff{CardID: card.ID, Groups: off.Groups, At: gtx.Now})
				}
			}
			return
		}
		switch press.ID {
		case cid + ":" + cardDotLarger:
			if !o.Deaf {
				u.Sink().Push(core.SetCardLarge{CardID: card.ID, Large: true})
			}
		case o.ID + ":" + cardDotClose:
			w.Open = false
			u.Sink().Push(core.SetCardLarge{CardID: card.ID, Large: false})
		case cid + ":" + cardDotShowIn:
			if ch, ok := firstSetting(card); ok {
				u.ShowSettingRow(ch)
			} else if open, ok := firstRule(card); ok {
				u.OpenPermissions(open)
			}
		case cid + ":" + cardDotForTeam, cid + ":" + cardDotForYou:
			side := core.SideTeam
			if press.ID == cid+":"+cardDotForYou {
				side = core.SideYou
			}
			if rows := u.sideRows(card, side); len(rows) > 0 && card.Open() {
				u.Sink().Push(core.SwitchCardSide{CardID: card.ID, Items: rows, Side: side})
			}
		case cardDotKeyboard:
			if o.Keys != nil {
				o.Keys(gtx)
			}
		default:
			name := strings.TrimPrefix(press.ID, cid+":")
			if i := slices.IndexFunc(foot, func(b uiview.FootButton) bool { return b.Name == name }); i >= 0 && foot[i].Why == "" {
				b := foot[i]
				switch {
				case b.Do != nil:
					b.Do()
				default:
					w.Press = b.Name
					u.WakeAt(gtx.Now)
				}
			}
		}
	}
}

func githubRow(k core.ApprovalKind) bool {
	switch k {
	case core.KindReply, core.KindComment, core.KindReview, core.KindMergePR, core.KindRequestReview:
		return true
	}
	return false
}

func (u *ShipView) rowPRWorktree(card core.ApprovalCard, it core.ApprovalItem) (core.ID, bool) {
	if _, wt, _, ok := u.State().Pane(card.Caller); ok {
		return wt.ID, true
	}
	if sp, ok := u.State().Space(core.ID(it.Param("space"))); ok && len(sp.Worktrees) > 0 {
		return sp.Worktrees[0].ID, true
	}
	return "", false
}

func openThreadOf(id string) string {
	rest, ok := strings.CutSuffix(id, ":open-thread")
	if !ok {
		return ""
	}
	if i := strings.LastIndex(rest, ":row:"); i >= 0 {
		return rest[i+len(":row:"):]
	}
	return ""
}

func hasRule(card core.ApprovalCard) bool {
	_, ok := firstRule(card)
	return ok
}

func firstRule(card core.ApprovalCard) (core.OpenPermissions, bool) {
	for _, it := range card.Items {
		if it.Kind != core.KindPermission || it.Off {
			continue
		}
		open := core.OpenPermissions{Server: it.Param("server"), Tool: it.Param("tool")}
		if it.Param("where") != "everywhere" {
			open.SpaceID = core.ID(it.Param("space"))
		}
		return open, true
	}
	return core.OpenPermissions{}, false
}

func firstSetting(card core.ApprovalCard) (core.SettingChange, bool) {
	for _, it := range card.Items {
		if ch, ok := core.SettingChangeOf(it); ok && !it.Off {
			return ch, true
		}
	}
	return core.SettingChange{}, false
}

func (u *ShipView) CardNotices(card core.ApprovalCard) []asksheet.Notice {
	var out []asksheet.Notice
	for _, n := range u.State().CardNotices(card) {
		out = append(out, asksheet.Notice{ID: string(n.Item), Lead: n.Lead, Text: n.Text})
	}
	return out
}
