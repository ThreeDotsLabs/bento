package ui

import (
	"cmp"
	"fmt"
	"image"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type remEnvSettings struct {
	add                                                 widget.Clickable
	startLeftRetry                                      map[core.ID]*widget.Clickable
	finding                                             bool
	where                                               string
	found                                               []settingsview.SettingEntry
	foundKey                                            string
	foundBuilt                                          int
	rowKeyed                                            bool
	updateAll                                           widget.Clickable
	shown                                               core.ID
	removeServer, removeDocker, removeRemEnv, freeSpace widget.Clickable
	crumbList, crumbPage                                widget.Clickable
	takeBack, update, look                              widget.Clickable
	stopWait                                            widget.Clickable
	setup, tryAgain                                     widget.Clickable
	away                                                string
	rollingNow                                          widget.Clickable
	netAgain                                            widget.Clickable
	showProblem                                         widget.Clickable
	problemOpen                                         bool
	noKeys                                              widget.Bool
	problemOut                                          uiview.OutputState
	takeBackOf                                          map[string]*widget.Clickable
	letBackOf                                           map[string]*widget.Clickable
	standingClose                                       map[standingLine]*widget.Clickable
	rows                                                map[core.ID]*remEnvRowBtns
	readFor                                             core.ID
	folderChange, folderDo, folderCancel                widget.Clickable
	folder                                              widget.Editor
	folderFor                                           core.ID
	folderFocus                                         bool
	folderEdited                                        time.Time
	folderAsked, folderSent                             string
	folderRecheck                                       widget.Clickable
	convShow                                            widget.Clickable
	conv                                                remEnvConvs
}

type standingLine struct{ job, subject string }

func (s *remEnvSettings) closer(job, subject string) *widget.Clickable {
	if s.standingClose == nil {
		s.standingClose = map[standingLine]*widget.Clickable{}
	}
	k := standingLine{job, subject}
	if s.standingClose[k] == nil {
		s.standingClose[k] = &widget.Clickable{}
	}
	return s.standingClose[k]
}

func (u *UI) remEnvStanding(s *remEnvSettings, st remenv.Standing) layout.Widget {
	const markW unit.Dp = 20
	id := st.Job + ":" + st.Subject
	c := s.closer(st.Job, st.Subject)
	return u.Area("remenv-standing:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(markW)
				return u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Danger, "✕").Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				rows := []layout.FlexChild{layout.Rigid(kit.LabelledBox("remenv-standing:"+id+":words", u.NoteColour(st.Words, theme.Text)))}
				if st.Why != "" {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 2}.Layout(gtx, kit.LabelledBox("remenv-standing:"+id+":why", u.NoteColour(st.Why, theme.TextDim)))
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.TextTip(gtx, "btn:remenv-standing-close:"+id, "Close this line. bento says it again when this fails after it worked.", func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, c, "btn:remenv-standing-close:"+id, u.icons.Close, false, 16)
					})
				})
			}),
		)
	})
}

type remEnvRowBtns struct {
	row, setup, removeAgain widget.Clickable
	menu                    menus.Menu
}

func (s *remEnvSettings) row(id core.ID) *remEnvRowBtns {
	if s.rows == nil {
		s.rows = map[core.ID]*remEnvRowBtns{}
	}
	if s.rows[id] == nil {
		s.rows[id] = &remEnvRowBtns{}
	}
	return s.rows[id]
}

const remEnvsIntro = "A computer you reach with ssh. Agents run there in Docker and keep working when this Mac sleeps."

func (u *UI) RemEnvsCrumbs() []settingsview.CrumbPart {
	s := &u.remEnvSet
	h, ok := u.state.RemEnv(s.shown)
	if !ok {
		return nil
	}
	list := settingsview.CrumbPart{ID: "remote-environments", Words: uiview.PageName(uiview.PageRemEnvs), Click: &s.crumbList, Go: u.remEnvsToList}
	if s.conv.of == h.ID {
		page := settingsview.CrumbPart{ID: "remenv:" + string(h.ID), Words: h.Name, Click: &s.crumbPage, Go: func() { s.conv.of = "" }}
		return []settingsview.CrumbPart{list, page, {Words: "Conversations"}}
	}
	return []settingsview.CrumbPart{list, {Words: h.Name}}
}

func (u *UI) RemEnvsToList() { u.remEnvsToList() }

func (u *UI) remEnvsToList() {
	s := &u.remEnvSet
	s.shown, s.conv.of = "", ""
}

func (u *UI) RemEnvsPage(gtx layout.Context) layout.Dimensions {
	s := &u.remEnvSet
	u.remEnvSettingsEvents(gtx)
	if where := string(s.shown) + "/" + string(s.conv.of); where != s.where {
		s.where = where
		u.DropLanding(uiview.PageRemEnvs)
	}
	if s.conv.promptsOf != "" && (s.conv.of != s.conv.promptsOf || s.shown != s.conv.of) {
		u.forgetPrompts()
	}
	if h, ok := u.state.RemEnv(s.shown); ok {
		if s.conv.of == h.ID && u.remEnvSrc != nil {
			return u.remEnvConversationsPage(gtx, h)
		}
		return u.remEnvPage(gtx, h)
	}
	s.shown, s.conv.of = "", ""
	b := u.NewRows(uiview.PageRemEnvs)
	u.RemEnvsRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *UI) RemEnvsRows(b *settingsview.PageRows) {
	s := &u.remEnvSet
	b.Group("hosts", "", nil)
	b.Widget(0, u.Area("remenvs-intro", u.NoteColour(remEnvsIntro, theme.TextDim)))
	b.Found("remenvs-intro", "Remote environments", remEnvsIntro)
	hs := u.state.Settings.RemEnvs
	if len(hs) == 0 {
		b.OnPage(14, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.Button(gtx, &s.add, "btn:add-remenv", "Add a Remote Environment…", true)
		})
		b.Found("btn:add-remenv", "Add a Remote Environment", remEnvsAddHelp)
		return
	}
	top := unit.Dp(12)
	if due := u.remEnvsDue(); len(due) > 1 {
		words := remEnvNames(due) + " have an update of bento's server"
		b.OnPage(12, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.Text, words)
			l.MaxLines = 0
			return kit.WordsThen(gtx, 10, u.Area("remenv-update-all-words", l.Layout), func(gtx layout.Context) layout.Dimensions {
				return u.RowButton(gtx, &s.updateAll, "btn:remenv-update-all", core.UpdateServersLabel(core.GroupOffersKeep, len(due))+"…")
			})
		})
		b.Found("btn:remenv-update-all", words, "Update bento's server in every remote environment that has an update: one balloon, a ticked row each.")
		top = 10
	}
	b.Group("remenvs-list", "", nil)
	b.Gap(top)
	for _, h := range hs {
		b.Press(u.remEnvPressRow(h), "A remote environment added: its setup is a tab of its own; its page says its state, what you set there, what Bento put there and who can reach it.")
	}
	b.OnPage(10, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return u.RowButton(gtx, &s.add, "btn:add-remenv", "Add a Remote Environment…")
	})
	b.Found("btn:add-remenv", "Add a Remote Environment", remEnvsAddHelp)
}

const remEnvsAddHelp = "Add a Remote Environment: one field typed as after ssh, the hosts of ~/.ssh/config under it; port, key and jump host unfold. ssh's questions come in bento's sheet."

func (u *UI) remEnvState(h core.RemEnv) core.RemEnvState {
	return core.RemEnvStateOf(h, u.remEnvFacts(h))
}

func remEnvInk(i core.RemEnvInk) kit.Colour {
	switch i {
	case core.RemEnvInkDim:
		return theme.TextDim
	case core.RemEnvInkAmber:
		return theme.Batch
	case core.RemEnvInkRed:
		return theme.Danger
	}
	return theme.Text
}

func (u *UI) remEnvTail(h core.RemEnv) []string {
	tail := []string{h.Account()}
	if n := u.state.AgentsOnRemEnv(h.ID); n > 0 {
		tail = append(tail, plural(n, "agent", "agents"))
	}
	return tail
}

func (u *UI) setupWhy() string {
	if _, ok := u.state.ActiveWorktree(); ok {
		return ""
	}
	return "Open a space first: the setup is a tab in its window."
}

func (u *UI) remEnvPressRow(h core.RemEnv) settingsview.PressRow {
	btn := u.remEnvSet.row(h.ID)
	st := u.remEnvState(h)
	r := settingsview.PressRow{ID: "remenv:" + string(h.ID), Name: h.Name, Mono: true, Named: "Remote environment " + h.Name,
		Words: st.Words, Ink: remEnvInk(st.Ink), Tail: u.remEnvTail(h), Click: &btn.row, Menu: &btn.menu,
		Items: func() []menus.MenuItem { return u.remEnvRowItems(h) }}
	switch {
	case st.Button == core.RemoveServerAgainLabel:
		r.Button = func(gtx layout.Context) layout.Dimensions {
			return u.RowButton(gtx, &btn.removeAgain, "btn:remenv-remove-server-again:"+string(h.ID), st.Button)
		}
	case st.Button != "":
		why := u.setupWhy()
		r.Button = func(gtx layout.Context) layout.Dimensions {
			if why != "" {
				return u.DisabledRowButton(gtx, "btn:remenv-setup:"+string(h.ID), st.Button, why)
			}
			return u.RowButton(gtx, &btn.setup, "btn:remenv-setup:"+string(h.ID), st.Button)
		}
		r.Under = why
	}
	return r
}

func (u *UI) remEnvRowItems(h core.RemEnv) []menus.MenuItem {
	st := u.remEnvState(h)
	why := u.setupWhy()
	items := []menus.MenuItem{{Id: "remenv-setup", Label: st.Setup, Disabled: why != "", Line: why, Action: func() { u.openRemEnvSetup(h.ID) }}, menus.Separator()}
	return append(items, u.remEnvItems(h)...)
}

func (u *UI) remEnvItems(h core.RemEnv) []menus.MenuItem {
	var items []menus.MenuItem
	if u.remEnvUpdateDue(h) {
		away := u.remEnvAwayWhy(h)
		items = append(items, menus.MenuItem{Id: "update-remenv", Label: "Update bento's Server…", Hint: u.Hint(keymap.UpdateRemEnv), Of: keymap.UpdateRemEnv, Disabled: away != "", Line: away, Action: func() { u.askUpdateRemEnv(h) }})
	}
	items = append(items, menus.MenuItem{Id: "remenv-folder", Label: "Change Folder for Source Code…", Hint: u.Hint(keymap.ChangeRemEnvFolder), Of: keymap.ChangeRemEnvFolder, Disabled: u.remEnvFolderWhy(h) != "", Line: u.remEnvFolderWhy(h), Action: func() { u.OpenRemEnvFolder(h) }})
	if h.Revision != 0 {
		items = append(items, menus.MenuItem{Id: "remenv-conversations", Label: "Show Conversations…", Hint: u.Hint(keymap.ShowRemEnvConversations), Of: keymap.ShowRemEnvConversations, Action: func() { u.OpenRemEnvConversations(h) }}, menus.Separator())
		items = append(items, menus.MenuItem{Id: "remove-remenv-server", Label: "Remove bento's Server…", Hint: u.Hint(keymap.RemoveRemEnvServer), Of: keymap.RemoveRemEnvServer, Disabled: u.remEnvServerWhy(h) != "", Line: u.remEnvServerWhy(h), Action: func() { u.askRemoveRemEnvServer(h) }})
	}
	if h.Revision == 0 {
		items = append(items, menus.Separator())
	}
	return append(items, menus.MenuItem{Id: "remove-remenv", Label: RemoveRemEnvLabel, Hint: u.Hint(keymap.RemoveRemEnv), Of: keymap.RemoveRemEnv, Action: func() { u.askRemoveRemEnv(h) }})
}

func (u *UI) remEnvAwayWhy(h core.RemEnv) string {
	if !u.remEnvState(h).NotAnswering {
		return ""
	}
	return h.Name + " doesn't answer: Try Again at the top of its page"
}

func (u *UI) remEnvFolderWhy(h core.RemEnv) string {
	return cmp.Or(remEnvFolderGrey(h), u.remEnvAwayWhy(h))
}

func (u *UI) remEnvServerWhy(h core.RemEnv) string {
	return cmp.Or(u.remEnvLiveOf(h).Doing, u.remEnvAwayWhy(h))
}

const RemoveRemEnvLabel = "Remove from Bento…"

func (u *UI) openRemEnvSetup(id core.ID) {
	if u.setupWhy() != "" {
		return
	}
	u.sink.Push(core.OpenRemEnv{ID: id})
	u.CloseDialog()
}

func (u *UI) remEnvRowKeys(gtx layout.Context) {
	hs := u.state.Settings.RemEnvs
	keyed := u.remEnvSet.rowKeyed
	u.remEnvSet.rowKeyed = false
	defer func() {
		if u.remEnvSet.rowKeyed != keyed {
			gtx.Execute(op.InvalidateCmd{})
		}
	}()
	km := u.Km()
	menuKeys := []keymap.Chord{km.Chord(keymap.ContextMenu), km.Chord(keymap.ContextMenuKey)}
	for i, h := range hs {
		btn := u.remEnvSet.row(h.ID)
		c := &btn.row
		if gtx.Focused(c) {
			u.remEnvSet.rowKeyed = true
		}
		filters := []event.Filter{
			key.Filter{Focus: c, Name: key.NameUpArrow},
			key.Filter{Focus: c, Name: key.NameDownArrow},
			key.Filter{Focus: c, Name: key.NameRightArrow},
		}
		for _, k := range menuKeys {
			for _, f := range k.Filters() {
				f.Focus = c
				filters = append(filters, f)
			}
		}
		for {
			ev, ok := gtx.Event(filters...)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			if menuKeys[0].Matches(e) || menuKeys[1].Matches(e) {
				if !e.Repeat {
					btn.menu.OpenByKey(gtx, &u.Menus, c)
					u.WakeAt(gtx.Now)
				}
				continue
			}
			switch e.Name {
			case key.NameUpArrow:
				if i > 0 {
					gtx.Execute(key.FocusCmd{Tag: &u.remEnvSet.row(hs[i-1].ID).row})
				}
			case key.NameDownArrow:
				if i < len(hs)-1 {
					gtx.Execute(key.FocusCmd{Tag: &u.remEnvSet.row(hs[i+1].ID).row})
				}
			case key.NameRightArrow:
				u.showRemEnvPage(h.ID)
			}
		}
	}
}

func (u *UI) showRemEnvPage(id core.ID) {
	s := &u.remEnvSet
	s.shown, s.conv.of = id, ""
	u.ScrollPageTop(uiview.PageRemEnvs)
}

func (u *UI) remEnvSettingsEvents(gtx layout.Context) {
	s := &u.remEnvSet
	if s.add.Clicked(gtx) {
		u.OpenAddRemEnv()
	}
	if s.updateAll.Clicked(gtx) {
		u.offerRemEnvUpdates()
	}
	if s.shown == "" {
		u.remEnvRowKeys(gtx)
	}
	for id, btn := range s.rows {
		if btn.row.Clicked(gtx) {
			u.showRemEnvPage(id)
		}
		if btn.setup.Clicked(gtx) {
			u.openRemEnvSetup(id)
		}
		if btn.removeAgain.Clicked(gtx) {
			if h, ok := u.state.RemEnv(id); ok {
				u.askRemoveRemEnvServer(h)
			}
		}
	}
	h, ok := u.state.RemEnv(s.shown)
	if !ok || u.remEnvSrc == nil {
		return
	}
	if s.readFor != h.ID {
		s.readFor = h.ID
		u.remEnvSrc.RefreshRemEnvPage(h.ID)
		s.conv.readFor = h.ID
		u.remEnvSrc.RefreshRemEnvConversations(h.ID)
	}
	u.remEnvNoKeysEvents(gtx, h, s)
	if s.convShow.Clicked(gtx) {
		u.OpenRemEnvConversations(h)
	}
	u.serverAskStripEvents(gtx, h)
	if s.setup.Clicked(gtx) {
		u.openRemEnvSetup(h.ID)
	}
	if s.tryAgain.Clicked(gtx) {
		u.sink.Push(core.TryRemEnvAgain{RemEnv: h.ID})
		u.remEnvSrc.RefreshRemEnvPage(h.ID)
		u.remEnvSrc.RelookRemEnv(h.ID)
	}
	if s.update.Clicked(gtx) {
		u.askUpdateRemEnv(h)
	}
	if s.stopWait.Clicked(gtx) {
		u.sink.Push(core.StopRemEnvUpdateWait{ID: h.ID})
	}
	u.remEnvFolderEvents(gtx, h, s)
	if s.look.Clicked(gtx) || s.netAgain.Clicked(gtx) {
		u.remEnvSrc.RefreshRemEnvPage(h.ID)
		u.remEnvSrc.RelookRemEnv(h.ID)
	}
	if s.removeServer.Clicked(gtx) {
		u.askRemoveRemEnvServer(h)
	}
	for line, c := range s.standingClose {
		if c.Clicked(gtx) {
			u.remEnvSrc.CloseRemEnvFailure(h.ID, line.job, line.subject)
		}
	}
	for dev, c := range s.takeBackOf {
		if !c.Clicked(gtx) {
			continue
		}
		for _, m := range remenv.MacsOf(u.remEnvLiveOf(h).Agents, h.Device) {
			if m.Device == dev && !m.This {
				u.askRemEnv(takeBackOfAsk(h, m.Name, func() { u.remEnvSrc.TakeBackRemEnvSignInOf(h.ID, dev) }))
			}
		}
	}
	for dev, c := range s.letBackOf {
		if !c.Clicked(gtx) {
			continue
		}
		for _, m := range u.remEnvLiveOf(h).TakenBack {
			if m.Device == dev {
				u.askRemEnv(letBackAsk(h, m.Name, func() { u.remEnvSrc.LetRemEnvMacBack(h.ID, dev) }))
			}
		}
	}
	if s.freeSpace.Clicked(gtx) {
		dk := u.remEnvLiveOf(h).Disk
		msg := "bento's images there that no agent uses go, and Docker's build cache: about " + remenv.GB(dk.Reclaimable) + ". The next agent's start builds what it needs again. Nothing of the account's own goes."
		if h.Docker == remenv.AnswerMachine {
			msg = "bento's images there that no agent uses go. The build cache stays: the machine's Docker shares it with every account on " + h.Name + ". The next agent's start builds what it needs again."
		}
		u.askRemEnv(remEnvAsk{Title: "Free up space on " + h.Name + "?",
			Message: msg,
			Action:  "Free Up Space", Safe: true, Do: func() { u.remEnvSrc.FreeUpRemEnvSpace(h.ID) }})
	}
	if s.removeDocker.Clicked(gtx) {
		u.askRemEnv(remEnvAsk{Title: "Remove Docker from " + h.Name + "?",
			Message: "Docker in the account " + h.Account() + " goes, with its images; sandboxes there end. Nothing outside the account changes.",
			Action:  "Remove Docker", Do: func() { u.remEnvSrc.RemoveRemEnvDocker(h.ID) }})
	}
	if s.removeRemEnv.Clicked(gtx) {
		u.askRemoveRemEnv(h)
	}
}

func (u *UI) askRemoveRemEnv(h core.RemEnv) {
	if u.remEnvSrc == nil {
		return
	}
	n := u.state.AgentsOnRemEnv(h.ID)
	line, action := core.RemoveRemEnvWords(h.Name, n)
	names := u.state.WorktreesOnRemEnv(h.ID)
	with := len(names) > 0
	var tick, tickLine string
	if with {
		line = core.RemoveRemEnvAgentsLine(h.Name, n)
		tick, tickLine = core.RemoveRemEnvTick(h.Name, names)
	}
	ask := remEnvAsk{Title: "Remove " + h.Name + " from Bento?",
		Message: line + " What bento put on " + h.Name + " stays there, the sign-ins of Claude plans included.",
		Tick:    tick, TickLine: tickLine,
		Action: action, Do: func() {
			if u.remEnvSet.shown == h.ID {
				u.remEnvSet.shown = ""
			}
			u.remEnvSrc.RemoveRemEnvWith(h.ID, with)
		}}
	if tick != "" {
		ask.Ticked = &with
	}
	if n > 0 {
		ask.Alt = "Bring to This Mac and Remove"
		ask.AltNote = "Each agent goes on here first, in a worktree of its branch, with its conversation and uncommitted files as they were written on " + h.Name + "; it runs on this Mac then, in this space's sandbox here. " + h.Name + " leaves once every one runs."
		ask.AltDo = func() {
			if u.remEnvSet.shown == h.ID {
				u.remEnvSet.shown = ""
			}
			u.remEnvSrc.BringHostToMacAndRemove(h.ID, with)
		}
	}
	u.askRemEnv(ask)
}

func (u *UI) askRemoveRemEnvServer(h core.RemEnv) {
	if u.remEnvSrc == nil || h.Revision == 0 {
		return
	}
	agents := 0
	var macs []remenv.MacAgents
	if l, ok := u.remEnvSrc.RemEnvLive(h.ID); ok {
		if l.Doing != "" {
			return
		}
		agents, macs = l.Stats.Agents, remenv.MacsOf(l.Agents, h.Device)
	}
	carried := u.remEnvSrc.RemEnvCarried(h.Facts.Arch).Revision
	older := serverRemovalPlain
	switch {
	case remenvapi.UpdatedBeforeRemoval(h.Revision, carried):
		older = serverRemovalUpdatesFirst
	case remenvapi.NoNewerForRemoval(h.Revision, carried):
		older = serverRemovalNoNewer
	}
	u.askRemEnv(removeServerAsk(h, agents, macs, older, u.remEnvSrc.RemEnvCopiesGoTo(h.ID), func() { u.remEnvSrc.RemoveRemEnvServer(h.ID) }))
}

type serverRemoval int

const (
	serverRemovalPlain serverRemoval = iota
	serverRemovalUpdatesFirst
	serverRemovalNoNewer
)

func removeServerAsk(h core.RemEnv, agents int, macs []remenv.MacAgents, older serverRemoval, to string, do func()) remEnvAsk {
	msg := "No agent runs there now. "
	action := "Remove bento's Server"
	if agents > 0 {
		verb := "end"
		if agents == 1 {
			verb = "ends"
		}
		ends := fmt.Sprintf("%s on %s %s first", plural(agents, "agent", "agents"), h.Name, verb)
		msg = ends + ". "
		if whose := remenv.WhoseWords(macs); whose != "" {
			msg = ends + ": " + whose + ". "
		}
		action = core.RemoveServerVerb(agents, false)
	}
	copied := "Every conversation there comes to this Mac first"
	if agents > 0 {
		copied = "Then every conversation there comes to this Mac"
	}
	if to != "" {
		copied += ": " + to
	}
	if older == serverRemovalNoNewer {
		msg += "bento's server on " + h.Name + " is older, and this bento carries no newer one to update it with: bento can copy only the conversations of agents started from this Mac. Any other conversation there is deleted with the server. Worktrees stay on " + h.Name + "."
		return remEnvAsk{Title: "Remove bento's server from " + h.Name + "?", Message: msg, Action: "Remove Anyway…", Do: do}
	}
	msg += copied + "; if bento can't copy one, it asks before anything goes."
	if older == serverRemovalUpdatesFirst {
		msg = "bento's server on " + h.Name + " is updated first, so that every conversation there can be copied. " + msg
	}
	return remEnvAsk{Title: "Remove bento's server from " + h.Name + "?", Message: msg, Action: action, Do: do,
		Rows: []remEnvAskRow{{Text: core.ServerDeletesWords(h.Name) + " Worktrees stay on " + h.Name + "."}}}
}

func takeBackOfAsk(h core.RemEnv, name string, do func()) remEnvAsk {
	return remEnvAsk{Title: "Remove " + name + " from " + h.Name + "?",
		Rows: []remEnvAskRow{
			{Head: "What it removes", Text: "The keys and ChatGPT sign-ins it handed to bento's server on " + h.Name + ". Its agents there that run on them are refused their next request, and nothing of " + name + " is taken there again until a Mac of this account allows it again."},
			{Head: "At OpenAI", Text: "Its ChatGPT sign-ins for " + h.Name + " are signed out. If OpenAI doesn't say it ended one, this page says so."},
			{Head: "What it keeps", Text: "A Claude plan signed in on " + h.Name + " stays signed in there: sign it out with Sign Out on its " + h.Name + " row in Settings › Accounts."},
			{Head: "What it doesn't stop", Text: name + " still reaches " + h.Name + " as this account over ssh, and can allow itself again. To stop that, remove its key from ~/.ssh/authorized_keys there: Who can reach what, on this page, lists the keys. bento never edits authorized_keys."},
		},
		Action: "Remove " + name, Do: do}
}

func letBackAsk(h core.RemEnv, name string, do func()) remEnvAsk {
	return remEnvAsk{Title: "Allow " + name + " on " + h.Name + " again?",
		Message: "bento's server on " + h.Name + " takes " + remenv.MacOwn(name, "keys") + " again: that Mac's bento hands them over by itself at its next check. " +
			"A ChatGPT sign-in it had for " + h.Name + " was signed out when it was removed: it needs a new one, signed in on that Mac.",
		Action: "Allow Again", Do: do}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (u *UI) doingButton(gtx layout.Context, live remenv.Live, c *widget.Clickable, id, label string, control ...string) layout.Dimensions {
	if live.Doing != "" {
		return u.DisabledRowButton(gtx, id, label, live.Doing)
	}
	if away := u.remEnvSet.away; away != "" {
		return u.DisabledRowButton(gtx, id, label, away)
	}
	for _, k := range control {
		if why := live.Greyed[k]; why != "" {
			return u.DisabledRowButton(gtx, id, label, why)
		}
	}
	return u.RowButton(gtx, c, id, label)
}

func (u *UI) remEnvPage(gtx layout.Context, h core.RemEnv) layout.Dimensions {
	s := &u.remEnvSet
	var live remenv.Live
	var c remenv.Carried
	if u.remEnvSrc != nil {
		live, _ = u.remEnvSrc.RemEnvLive(h.ID)
		c = u.remEnvSrc.RemEnvCarried(h.Facts.Arch)
	}
	s.away = u.remEnvAwayWhy(h)
	defer func() { s.away = "" }()
	b := u.NewRows(uiview.PageRemEnvs)
	u.remEnvPageRows(gtx, b, h, live, c)
	return u.LayoutRows(gtx, b)
}

func (u *UI) remEnvPageRows(gtx layout.Context, b *settingsview.PageRows, h core.RemEnv, live remenv.Live, c remenv.Carried) {
	s := &u.remEnvSet
	st := u.remEnvState(h)
	b.Widget(0, u.remEnvPageHead(h, st))
	b.Found(remEnvHeadKey, h.Name, strings.Join(append([]string{st.Words}, u.remEnvHeadTail(h, st)...), " · "))
	b.Widget(8, u.remEnvPageSetup(h, st))
	b.Found("btn:remenv-page-setup", st.Setup, "Opens the setup's tab of "+h.Name+".")
	if live.Doing != "" {
		b.Note(core.ChoreLine(live.Doing, live.Chore, u.now))
		if !live.Chore.Since.IsZero() {
			if !s.finding {
				u.WakeAt(u.now.Add(time.Second))
			}
		}
	}
	if q, ok := u.serverAskOf(h.ID); ok && s.conv.left == q.ID {
		l, _ := u.remEnvSrc.RemEnvConversations(h.ID)
		b.Widget(8, u.serverAskStrip(h, q, l.Again))
	}
	if live.Said != "" {
		b.Note(live.Said)
	}
	if live.Problem != "" {
		b.Note(live.Problem)
	}
	if live.Problem != "" && live.ProblemOutput != "" {
		if u.remEnvPressed(gtx, &s.showProblem) {
			s.problemOpen = !s.problemOpen
		}
		out := live.ProblemOutput
		b.Widget(4, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.disclosure(gtx, &s.showProblem, "remenv-page:show-problem", "Show the Whole Log", s.problemOpen)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !s.problemOpen {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.OutputBox(gtx, "remenv-page:problem", uiview.Output{Text: out, Failed: true, Ended: true,
							Open: &core.OpenOutputTab{Name: "The look at " + h.Name, Text: out}}, &s.problemOut)
					})
				}),
			)
		})
	}
	if w := u.LocalNetwork("remenv-page", h.Target, live.Problem+"\n"+live.UpdateNot, &s.netAgain); w != nil {
		b.Widget(0, w)
	}

	for _, st := range live.Shown() {
		b.Widget(6, u.remEnvStanding(s, st))
	}

	u.remEnvFolderRows(b, h, s)
	u.pagePermissionRows(gtx, b, h, live)
	plansHere := u.state.PlaceIn(h.ID).PlansSignInHere()
	if plansHere {
		u.pagePlanRows(gtx, b, h)
	}
	u.pageKeyRows(gtx, b, h, live, &u.remEnvTab(h.ID).keys, plansHere)
	u.remEnvFilesRows(b, h, s)

	b.Group("remenv-reaches", "How this Mac reaches it", nil)
	b.Row(settingsview.LookRow{ID: "remenv-page:ssh", Label: "Through your ssh", Control: u.words("remenv-page:ssh-words", strings.Join(append([]string{h.Account()}, reachWords(h)...), " · ")),
		Line: "bento's server there listens on no network address: only a socket file " + h.Account() + " alone can open."},
		"How bento reaches "+h.Name+": the system ssh, one shared connection, agent forwarding off; no network port of bento's there.")

	if d := h.Facts.Docker; d.Account.Installed || d.Machine.Path != "" {
		b.Group("remenv-docker", "Docker", nil)
		if d.Account.Installed {
			state := "not running"
			if d.Account.Running {
				state = "running"
			}
			control := u.words("remenv-page:docker-account", "Docker "+shortVersion(d.Account.Version)+" · "+state)
			if d.Account.BentoPut && h.Revision != 0 {
				control = besides(control, func(gtx layout.Context) layout.Dimensions {
					return u.doingButton(gtx, live, &s.removeDocker, "btn:remenv-remove-docker", "Remove Docker…", remenv.ControlRemoveDocker)
				})
			}
			b.Row(settingsview.LookRow{ID: "remenv-page:docker-in-account", Label: "In this account", Control: control}, "Docker in the account bento uses there.")
		}
		if d.Machine.Path != "" {
			words := "Docker " + shortVersion(d.Machine.Version) + " at " + d.Machine.Path
			if !d.Machine.Running {
				words += " · not running"
			}
			b.Row(settingsview.LookRow{ID: "remenv-page:docker-machine", Label: "The machine's", Control: u.words("remenv-page:docker-machine-words", words), Caution: h.Docker == remenv.AnswerMachine,
				Line: "Each member of its docker group can act as root on " + h.Name + "."}, "The machine's own Docker.")
		}
		if dk := live.Disk; dk.Images > 0 || dk.Free > 0 {
			words := remEnvSpaceWords(dk)
			control := u.words("remenv-page:space-words", words)
			if dk.Reclaimable > 0 {
				control = besides(control, func(gtx layout.Context) layout.Dimensions {
					return u.doingButton(gtx, live, &s.freeSpace, "btn:remenv-free-space", "Free Up Space…", remenv.ControlDisk)
				})
			}
			b.Row(settingsview.LookRow{ID: "remenv-page:space", Label: "Space", Control: control}, "What Docker's images and build cache take on "+h.Name+", and what is free.")
		}
	}

	if h.Revision != 0 {
		b.Group("remenv-server", "bento's server", nil)
		rev := h.Revision
		if live.Hello.Revision != 0 {
			rev = live.Hello.Revision
		}
		revLine := ""
		version := h.ServerVersion()
		if live.Hello.Revision != 0 {
			version = live.Hello.VersionOf()
		}
		control := u.words("remenv-page:revision", version.String()+" · "+remenv.ServerWords(c, live.Hello, h.Facts.Server, h.Sent, u.now))
		if rolling, ok := u.RollingRowWords(h.ID); ok {
			if u.remEnvPressed(gtx, &s.rollingNow) {
				u.AskForceRolling(h.ID, "")
			}
			control = besides(u.words("remenv-page:revision", rolling), func(gtx layout.Context) layout.Dimensions {
				if s.away != "" {
					return u.DisabledRowButton(gtx, "btn:remenv-rolling-now", "Restart Now…", s.away)
				}
				return u.RowButton(gtx, &s.rollingNow, "btn:remenv-rolling-now", "Restart Now…")
			})
		}
		otherSum := live.Hello.Revision == c.Revision && live.Hello.SHA256 != "" && !c.Checks(live.Hello) && c.Missing == ""
		if otherSum {
			revLine = fmt.Sprintf("Not the revision %d this Mac carries: its program differs.", c.Revision)
			control = besides(control, func(gtx layout.Context) layout.Dimensions {
				return u.doingButton(gtx, live, &s.update, "btn:remenv-update", "Replace It…")
			})
		} else if c.Revision > rev && c.Missing == "" {
			to := c.VersionOf().Words()
			revLine = uiview.UpperFirst(core.VersionNamed(c.VersionOf())) + " came to this Mac with this bento."
			if c.Version != "" {
				revLine = uiview.UpperFirst(core.VersionNamed(c.VersionOf())) + " came to this Mac with bento " + c.Version + "."
			}
			label := "Update to " + to + "…"
			if h.UpdateWhenIdle {
				label = "Update Now…"
				ver, waits := u.words("remenv-page:revision", version.String()+" · "), u.Area("remenv-page:update-waits",
					u.Label(theme.FontUI, theme.TextSize, theme.Batch, "update to "+to+" waits until no agent works").Layout)
				control = func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(ver), layout.Rigid(waits))
				}
			} else if when := u.remindsWords(core.RemindRemEnvUpdate, h.ID); when != "" {
				ver, waits := u.words("remenv-page:revision", version.String()+" · "), u.Area("remenv-page:update-waits",
					u.Label(theme.FontUI, theme.TextSize, theme.Batch, "update to "+to+" waits · "+when).Layout)
				control = func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(ver), layout.Rigid(waits))
				}
			}
			control = besides(control, func(gtx layout.Context) layout.Dimensions {
				if live.UpdateWaits {
					return u.RowButton(gtx, &s.stopWait, "btn:remenv-update-stop-wait", "Stop Waiting")
				}
				if u.now.Before(live.UpdateAgain) {
					return u.DisabledRowButton(gtx, "btn:remenv-update", label, live.UpdateNot)
				}
				return u.doingButton(gtx, live, &s.update, "btn:remenv-update", label)
			})
		}
		if revLine == "" && live.Hello.Revision != 0 && !c.Checks(live.Hello) {
			switch {
			case c.Missing != "":
				revLine = uiview.UpperFirst(c.Missing) + ", so this Mac can't check it."
			case rev > c.Revision:
				revLine = fmt.Sprintf("Newer than revision %d, which this bento carries: another bento put it there, so this Mac can't check it.", c.Revision)
			}
		}
		if lacks := remenvapi.OlderLacks(rev); lacks != "" {
			revLine = strings.TrimSpace(lacks + " " + revLine)
		}
		if live.UpdateNot != "" && (live.UpdateAgain.IsZero() || u.now.Before(live.UpdateAgain)) {
			revLine = live.UpdateNot
		}
		b.Row(settingsview.LookRow{ID: "remenv-page:revision-row", Label: "Version", Control: control, Line: revLine}, "The server's own version, apart from bento's.")
		if !live.Hello.Started.IsZero() {
			b.Row(settingsview.LookRow{ID: "remenv-page:running", Label: "Running", Control: u.words("remenv-page:running-words",
				"since "+live.Hello.Started.Local().Format("Jan 2, 15:04")+" · "+plural(live.Stats.Agents, "agent there now", "agents there now"))}, "Since when bento's server runs, and its agents.")
		}
		if macs := remenv.MacsOf(live.Agents, h.Device); len(macs) > 0 || len(live.TakenBack) > 0 {
			taken := map[string]string{}
			for _, m := range live.TakenBack {
				taken[m.Device] = m.Name
			}
			letBack := func(dev string) layout.Widget {
				if s.letBackOf == nil {
					s.letBackOf = map[string]*widget.Clickable{}
				}
				if s.letBackOf[dev] == nil {
					s.letBackOf[dev] = &widget.Clickable{}
				}
				c := s.letBackOf[dev]
				return func(gtx layout.Context) layout.Dimensions {
					return u.doingButton(gtx, live, c, "btn:remenv-let-back-of:"+dev, "Allow Again…")
				}
			}
			selfTaken := func(row string) macLine {
				by := "A Mac of this account"
				for _, m := range live.TakenBack {
					if m.Device == h.Device && m.By != "" {
						by = m.By
						if !remenv.PlainMacName(by) {
							by = uiview.UpperFirst(by)
						}
					}
				}
				return macLine{text: u.wordsOver("remenv-page:mac:"+h.Device, row+" · removed",
					"remenv-page:mac-self-taken", by+" removed this Mac from "+h.Name+". Another Mac of this account allows it again.")}
			}
			olderWhy, olderOthers := "", false
			if h.Revision != 0 && h.Revision < remenvapi.TakeBackSince {
				olderWhy = h.NeedsNewerServer("Removing another Mac")
			}
			var lines []macLine
			for _, m := range macs {
				if _, ok := taken[m.Device]; ok && m.This {
					delete(taken, m.Device)
					lines = append(lines, selfTaken(remenv.MacRowWords(m)))
					continue
				}
				if _, ok := taken[m.Device]; ok {
					delete(taken, m.Device)
					lines = append(lines, macLine{u.words("remenv-page:mac:"+m.Device, remenv.MacRowWords(m)+" · removed"), letBack(m.Device)})
					continue
				}
				line := macLine{text: u.words("remenv-page:mac:"+m.Device, remenv.MacRowWords(m))}
				if !m.This {
					if s.takeBackOf == nil {
						s.takeBackOf = map[string]*widget.Clickable{}
					}
					if s.takeBackOf[m.Device] == nil {
						s.takeBackOf[m.Device] = &widget.Clickable{}
					}
					c := s.takeBackOf[m.Device]
					line.button = func(gtx layout.Context) layout.Dimensions {
						if olderWhy != "" {
							return u.DisabledRowButton(gtx, "btn:remenv-take-back-of:"+m.Device, "Remove from "+h.Name+"…", olderWhy)
						}
						return u.doingButton(gtx, live, c, "btn:remenv-take-back-of:"+m.Device, "Remove from "+h.Name+"…")
					}
					olderOthers = olderOthers || olderWhy != ""
				}
				lines = append(lines, line)
			}
			for _, m := range live.TakenBack {
				if _, ok := taken[m.Device]; !ok {
					continue
				}
				if m.Device == h.Device {
					lines = append(lines, selfTaken(m.Name+" (this Mac)"))
					continue
				}
				lines = append(lines, macLine{u.words("remenv-page:mac:"+m.Device, m.Name+" · removed"), letBack(m.Device)})
			}
			macsRow := settingsview.LookRow{ID: "remenv-page:macs", Label: "Macs", Control: func(gtx layout.Context) layout.Dimensions {
				return macLines(gtx, lines)
			}}
			if olderOthers {
				macsRow.Line = olderWhy
			}
			b.Row(macsRow, "The Macs whose agents run on "+h.Name+", and how many of them work.")
		}
		if live.Stats.ServerMemory > 0 {
			b.Row(settingsview.LookRow{ID: "remenv-page:memory", Label: "Memory", Control: u.words("remenv-page:memory-words", remenv.MB(live.Stats.ServerMemory))}, "What bento's server takes of "+h.Name+"'s memory.")
		}
		b.Row(settingsview.LookRow{ID: "remenv-page:lives", Label: "Lives in", Control: u.monoWords("remenv-page:lives-words", remenv.Tilde(remenv.RevisionDir(rev))),
			Line: "its journal and socket in " + remenv.Tilde(remenv.StateDir) + " · the service bento-server of this account"}, "Where bento's server is on "+h.Name+".")
		u.remEnvConversationsRow(b, h)
	}

	reach := remenv.PageReachOf(h.Facts, h.Name, h.Docker)
	if capped := u.remEnvSrc.RemEnvCopiesCapped(h.ID); len(capped) > 0 {
		b.Group("remenv-copies", "Conversations copied to this Mac", nil)
		folders := make([]string, 0, len(capped))
		for f := range capped {
			folders = append(folders, f)
		}
		sort.Strings(folders)
		for _, f := range folders {
			b.Row(settingsview.LookRow{ID: "remenv-copy:" + f, Label: u.remEnvFolderName(h, f), Caution: true, Control: u.words("remenv-copy-words:"+f, capped[f])}, "An agent's conversations, copied to this Mac while it runs there.")
		}
	}

	b.Group("remenv-who", "Who can reach "+h.Name, nil)
	b.Row(settingsview.LookRow{ID: "remenv-page:as-account", Label: "As this account", Control: u.words("remenv-page:as-account-words", reach.Account)}, "Who can sign in as the account, by its ssh keys.")
	b.Row(settingsview.LookRow{ID: "remenv-page:as-root", Label: "As root", Control: u.words("remenv-page:as-root-words", reach.Root), Line: reach.RootNote}, "Who is root there, at least.")

	if live.At.IsZero() && h.Revision != 0 {
		b.Group("remenv-listening", "Listening on every address of "+h.Name, nil)
		b.Note("Reading what listens…")
	} else if !live.At.IsZero() {
		b.Group("remenv-listening", "Listening on every address of "+h.Name, nil)
		switch {
		case live.Greyed[remenv.ControlListening] != "":
			b.Note("bento can't read what listens there: it " + live.Greyed[remenv.ControlListening] + ".")
		case len(live.Listening) == 0:
			b.Note("Nothing listens on an address other machines reach.")
		}
		for _, l := range listenRows(live.Listening, h.Name) {
			l := l
			what := l.Sub
			l.Sub = ""
			l.Control = u.words(l.ID+":what", what)
			b.Row(l, "What listens on "+h.Name+"'s addresses.")
		}
		b.Note("bento sees only " + h.Name + " itself. A firewall outside the machine may still block these.")
		if started, own := u.remEnvAgentPortRows(gtx, h); len(started)+len(own) > 0 {
			b.Group("remenv-agent-ports", "Started by agents", nil)
			for _, ap := range started {
				b.Row(ap, "A port an agent on "+h.Name+" started.")
			}
			if len(own) > 0 {
				s := u.remEnvTab(h.ID)
				fold := s.click("remenv-own-ports")
				if u.remEnvPressed(gtx, fold) {
					s.ownPortsOpen = !s.ownPortsOpen
				}
				open := s.ownPortsOpen
				b.InGroup(func(gtx layout.Context) layout.Dimensions {
					return u.disclosure(gtx, fold, "remenv:own-ports", OwnPortsWords(len(own)), open)
				})
				if open {
					for _, ap := range own {
						b.Row(ap, "A port an agent's own program on "+h.Name+" listens on.")
					}
				}
			}
			b.Note(StartedByAgentsNote(h.Name))
		}
	}

	b.Group("remenv-remove", "Remove", nil)
	if h.Revision != 0 {
		remove := settingsview.LookRow{ID: "remenv-page:remove-server", Label: "bento's server", Control: func(gtx layout.Context) layout.Dimensions {
			return u.doingButton(gtx, live, &s.removeServer, "btn:remenv-remove-server", "Remove bento's Server…")
		}, Line: "Deletes exactly what bento's server, above, lists there and ends the agents running there."}
		facts := h.Facts
		if facts.Server.InstallID == "" {
			facts.Server.InstallID = h.InstallID
		}
		if stays := remenv.RemoveStaysWords(facts); stays != "" {
			remove.LineW = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Area("setting-line:remenv-page:remove-server", u.NoteColour(remove.Line, theme.TextDim))),
					layout.Rigid(u.Area("remenv-page:remove-stays", u.NoteColour(stays, theme.TextDim))),
				)
			}
		}
		b.Row(remove, "Remove bento's server from "+h.Name+".")
	}
	b.Row(settingsview.LookRow{ID: "remenv-page:remove-remenv", Label: "From Bento", Control: func(gtx layout.Context) layout.Dimensions {
		return u.RowButton(gtx, &s.removeRemEnv, "btn:remenv-remove", RemoveRemEnvLabel)
	}, Line: "Works without a connection; what bento put on " + h.Name + " stays there."}, "Remove "+h.Name+" from Bento.")
}

func (u *UI) RemEnvsFound(b *settingsview.PageRows) {
	u.RemEnvsRows(b)
	for i := range b.Entries {
		b.Entries[i].Then(u.remEnvsToList)
	}
	if u.remEnvSrc == nil {
		return
	}
	s := &u.remEnvSet
	type read struct {
		h      core.RemEnv
		live   remenv.Live
		c      remenv.Carried
		agents int
	}
	reads := make([]read, 0, len(u.state.Settings.RemEnvs))
	for _, h := range u.state.Settings.RemEnvs {
		live, _ := u.remEnvSrc.RemEnvLive(h.ID)
		reads = append(reads, read{h, live, u.remEnvSrc.RemEnvCarried(h.Facts.Arch), u.state.AgentsOnRemEnv(h.ID)})
	}
	key := fmt.Sprintf("%v\x00%v\x00%v", reads, u.state.Settings.Accounts, u.setupWhy())
	if key != s.foundKey {
		s.found, s.foundKey = nil, key
		s.foundBuilt++
		s.finding = true
		var gtx layout.Context
		for _, r := range reads {
			pb := u.NewRows(uiview.PageRemEnvs)
			u.remEnvPageRows(gtx, pb, r.h, r.live, r.c)
			id := r.h.ID
			for _, e := range pb.Entries {
				if e.Key() != remEnvHeadKey {
					e.Label = r.h.Name + " › " + e.Label
				}
				e.Then(func() { u.showRemEnvPage(id) })
				s.found = append(s.found, e)
			}
		}
		s.finding = false
	}
	b.Entries = append(b.Entries, s.found...)
}

func (u *UI) remEnvRowKeyed() bool {
	return u.remEnvSet.rowKeyed && u.dialog.kind == uiview.DialogSettings && u.Settings.Page == uiview.PageRemEnvs && u.remEnvSet.shown == ""
}

func (u *UI) remEnvPressed(gtx layout.Context, c *widget.Clickable) bool {
	return !u.remEnvSet.finding && c.Clicked(gtx)
}

const remEnvHeadKey = "remenv-page:head"

func (u *UI) remEnvHeadTail(h core.RemEnv, st core.RemEnvState) []string {
	tail := []string{h.Account()}
	if m := h.Facts.Machine(); m != "" {
		tail = append(tail, m)
	}
	if n := u.state.AgentsOnRemEnv(h.ID); n > 0 && st.NotAnswering {
		tail = append(tail, plural(n, "agent", "agents"))
	} else if n > 0 {
		tail = append(tail, plural(n, "agent there now", "agents there now"))
	}
	return tail
}

func (u *UI) remEnvPageHead(h core.RemEnv, st core.RemEnvState) layout.Widget {
	state := say(st.Words)
	state.Color = remEnvInk(st.Ink)
	tail := say(" · " + strings.Join(u.remEnvHeadTail(h, st), " · "))
	tail.Color = theme.TextDim
	words := u.Area("remenv-page:state", u.Area(state.Text+tail.Text, u.flow(state, tail)))
	if !st.NotAnswering {
		return u.Area("remenv-page:head", words)
	}
	away := u.Area("remenv-page:away", u.NoteColour(RemEnvAwayLine(h), theme.TextDim))
	return u.Area("remenv-page:head", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.WordsThen(gtx, 10, words, func(gtx layout.Context) layout.Dimensions {
					return u.RowButton(gtx, &u.remEnvSet.tryAgain, "btn:remenv-try-again", "Try Again")
				})
			}),
			kit.Vspace(4),
			layout.Rigid(away),
		)
	})
}

func RemEnvAwayLine(h core.RemEnv) string {
	return "What needs " + h.Name + " is greyed until it answers."
}

func (u *UI) remEnvPageSetup(h core.RemEnv, st core.RemEnvState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		why := u.setupWhy()
		if why == "" {
			return u.RowButton(gtx, &u.remEnvSet.setup, "btn:remenv-page-setup", st.Setup)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.DisabledRowButton(gtx, "btn:remenv-page-setup", st.Setup, why)
			}),
			kit.Hspace(10),
			layout.Flexed(1, u.Area("remenv-page:setup-why", u.NoteColour(why, theme.TextDim))),
		)
	}
}

func reachWords(h core.RemEnv) []string {
	var out []string
	if w := h.Facts.WayWords(); w != "" {
		out = append(out, strings.TrimPrefix(w, "ssh with "))
	}
	if t := targetWords(h.Target); t != "" {
		out = append(out, t)
	}
	return out
}

func targetWords(t remenv.Target) string {
	var parts []string
	if t.Port != 0 {
		parts = append(parts, "port "+strconv.Itoa(t.Port))
	}
	if t.Key != "" {
		parts = append(parts, "key "+t.Key)
	}
	if t.Jump != "" {
		parts = append(parts, "through "+t.Jump)
	}
	return strings.Join(parts, " · ")
}

var knownDangers = map[uint32]struct{ what, why string }{
	2375:  {"Docker's API, with no key", "Not bento's. Anyone who can reach this port is root on %s."},
	2376:  {"Docker's API", "Not bento's. Whoever holds its key is root on %s."},
	6379:  {"Redis", "Often answers anyone who reaches it."},
	27017: {"MongoDB", "Often answers anyone who reaches it."},
	9200:  {"Elasticsearch", "Often answers anyone who reaches it."},
}

func listenRows(ls []remenv.Listener, remEnv string) []settingsview.LookRow {
	var out []settingsview.LookRow
	seen := map[string]bool{}
	for _, l := range ls {
		key := l.Protocol + strconv.Itoa(int(l.Port))
		if seen[key] {
			continue
		}
		seen[key] = true
		label := strconv.Itoa(int(l.Port))
		if l.Protocol == "udp" {
			label += " udp"
		}
		row := settingsview.LookRow{ID: "remenv-listen:" + key, Label: label, Mono: true}
		what := l.Program
		if l.Port == 22 && what == "" {
			what = "ssh"
		}
		if d, ok := knownDangers[l.Port]; ok {
			row.Caution = true
			what = d.what
			row.Line = fmt.Sprintf(d.why, remEnv)
			if !strings.Contains(d.why, "%s") {
				row.Line = d.why
			}
		}
		if what == "" {
			what = "another account's program"
		}
		row.Sub = what + " · " + l.Address
		out = append(out, row)
	}
	return out
}

func (u *UI) words(id, text string) layout.Widget {
	return u.Area(id, u.Label(theme.FontUI, theme.TextSize, theme.Text, text).Layout)
}

func (u *UI) wordsOver(id, text, noteID, note string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		wide := 0
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := u.words(id, text)(gtx)
				wide = d.Size.X
				return d
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, max(wide, gtx.Dp(240)))
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, note)
				l.MaxLines = 0
				return layout.Inset{Top: 2}.Layout(gtx, u.Area(noteID, l.Layout))
			}),
		)
	}
}

func (u *UI) monoWords(id, text string) layout.Widget {
	return u.Area(id, u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, text).Layout)
}

type macLine struct {
	text, button layout.Widget
}

func macLines(gtx layout.Context, lines []macLine) layout.Dimensions {
	measure := func(w layout.Widget, max int) int {
		if w == nil {
			return 0
		}
		m := op.Record(gtx.Ops)
		c := gtx
		c.Constraints.Min = image.Point{}
		c.Constraints.Max.X = max
		d := w(c)
		m.Stop()
		return d.Size.X
	}
	button, wide := 0, 0
	for _, l := range lines {
		button = max(button, measure(l.button, gtx.Constraints.Max.X))
	}
	gap := 0
	if button > 0 {
		gap = gtx.Dp(10)
	}
	room := max(gtx.Constraints.Max.X-button-gap, gtx.Constraints.Max.X/3)
	for _, l := range lines {
		wide = max(wide, measure(l.text, room))
	}
	children := make([]layout.FlexChild, 0, 2*len(lines))
	for i, l := range lines {
		if i > 0 {
			children = append(children, kit.Vspace(6))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = min(wide, gtx.Constraints.Max.X)
					gtx.Constraints.Max.X = min(wide, gtx.Constraints.Max.X)
					d := l.text(gtx)
					d.Size.X = max(d.Size.X, gtx.Constraints.Min.X)
					return d
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if l.button == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: unit.Dp(10)}.Layout(gtx, l.button)
				}))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func besides(a, b layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(a), kit.Hspace(10), layout.Rigid(b))
	}
}

func remEnvSpaceWords(d remenv.DiskUse) string {
	words := "Docker's images " + remenv.GB(d.Images+d.BuildCache)
	if d.Reclaimable > 0 {
		words += ", " + remenv.GB(d.Reclaimable) + " of it can go"
	}
	if d.Free > 0 {
		words += " · " + remenv.GB(d.Free) + " free"
	}
	return words
}

func (u *UI) remEnvLiveOf(h core.RemEnv) remenv.Live {
	if u.remEnvSrc == nil {
		return remenv.Live{}
	}
	l, _ := u.remEnvSrc.RemEnvLive(h.ID)
	return l
}

func (u *UI) RemEnvOverloaded(h core.RemEnv) string {
	l := u.remEnvLiveOf(h)
	if l.Problem != "" || !remenv.Overloaded(l.Loads, l.Stats.Cores) {
		return ""
	}
	return fmt.Sprintf("All %d cores of %s busy for over a minute", l.Stats.Cores, h.Name)
}

func (u *UI) RemEnvBusySince(id core.ID) string {
	h, ok := u.state.RemEnv(id)
	if !ok {
		return ""
	}
	l := u.remEnvLiveOf(h)
	if l.Problem != "" {
		return ""
	}
	since := remenv.OverloadedSince(l.Loads, l.Stats.Cores)
	if since.IsZero() {
		return ""
	}
	return fmt.Sprintf("all %d cores of %s busy since %s", l.Stats.Cores, h.Name, since.Local().Format("15:04"))
}

func StartedByAgentsNote(machine string) string {
	return "In each agent's sandbox only, never on " + machine + "'s addresses: this Mac reaches one through a forward, from " + forward.PanelName + " on the agent's bar."
}

func OwnPortsWords(n int) string {
	if n == 1 {
		return "1 port of an agent's own program"
	}
	return strconv.Itoa(n) + " ports of the agents' own programs"
}

func (u *UI) remEnvAgentPortRows(gtx layout.Context, h core.RemEnv) (started, own []settingsview.LookRow) {
	if u.remEnvSrc == nil || u.forwardSrc == nil {
		return nil, nil
	}
	s := u.remEnvTab(h.ID)
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != h.ID {
				continue
			}
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					if p.Kind != core.PaneAgent || p.RemEnvTerm == "" {
						continue
					}
					self := u.state.PaneAgentKind(p.ID).Name()
					for _, r := range u.forwardSrc.PaneForwards(p.ID).Rows {
						if !r.Listens {
							continue
						}
						row := u.remEnvAgentPortRow(gtx, s, p.ID, r)
						if r.Program == self {
							own = append(own, row)
						} else {
							started = append(started, row)
						}
					}
				}
			}
		}
	}
	return started, own
}

func (u *UI) remEnvAgentPortRow(gtx layout.Context, s *remEnvTabState, pane core.ID, r forward.Row) settingsview.LookRow {
	n := strconv.Itoa(r.Port)
	key := string(pane) + ":" + n
	id := "remenv-listen:agent:" + key
	what := u.state.PaneAgentWords(pane)
	if r.Program != "" {
		what += " · " + r.Program
	}
	where := forward.NotForwardedWords
	if r.IsForwarded() {
		where = "forwarded to " + forward.AddressWords(r.Address, r.MacPort) + " on this Mac"
	}
	open := s.click("btn:remenv-agent-port-tab:" + key)
	if u.remEnvPressed(gtx, open) {
		u.GoToPane(pane)
		u.CloseDialog()
	}
	stop := s.click("btn:remenv-agent-port-stop:" + key)
	if u.remEnvPressed(gtx, stop) {
		u.forwardSrc.StopForward(pane, r.Port)
	}
	more := s.click("btn:remenv-agent-port-menu:" + key)
	menu := s.rowMenu(key)
	buttons := []layout.FlexChild{}
	if r.IsForwarded() {
		buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.RowButton(gtx, stop, "btn:remenv-agent-port-stop:"+key, "Stop Forwarding")
		}), kit.Hspace(6))
	}
	buttons = append(buttons,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.RowButton(gtx, open, "btn:remenv-agent-port-tab:"+key, "Open Its Tab")
		}),
		kit.Hspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.QuietControl(gtx, more, "btn:remenv-agent-port-menu:"+key, u.Label(theme.FontUIBold, theme.TextSize, theme.TextDim, "•••").Layout)
			}, func() []menus.MenuItem {
				ag, ok := u.state.AgentForPane(pane)
				if !ok {
					return nil
				}
				return u.AgentMenuItems(ag)
			})
		}),
	)
	return settingsview.LookRow{ID: id, Label: n, Mono: true, Caution: r.IsForwarded(),
		Control: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.words(id+":what", what)),
						kit.Vspace(2),
						layout.Rigid(u.Area(id+":where", u.NoteColour(where, theme.TextDim))),
					)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
				}),
			)
		}}
}

func (u *UI) remEnvFolderName(h core.RemEnv, folder string) string {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != h.ID {
				continue
			}
			if _, remote, ok := remenv.SplitRemEnvPath(wt.Path); ok && sandbox.ProjectDirName(remote) == folder {
				return "claude in " + wt.DisplayName()
			}
		}
	}
	return folder
}

func (u *UI) remEnvUpdateDue(h core.RemEnv) bool {
	return u.remEnvFacts(h).UpdateDue
}

func (u *UI) remEnvFacts(h core.RemEnv) core.RemEnvStateFacts {
	var src core.RemEnvFactsSource
	if u.remEnvSrc != nil {
		src = u.remEnvSrc
	}
	return u.state.RemEnvStateFactsOf(h, src)
}

func (u *UI) updateButtonWords(h core.RemEnv) string {
	if u.remEnvSrc == nil || h.Revision == 0 {
		return ""
	}
	c := u.remEnvSrc.RemEnvCarried(h.Facts.Arch)
	if c.Revision <= h.Revision || c.Missing != "" {
		return ""
	}
	return "Update to " + c.VersionOf().Words() + "…"
}

func (u *UI) AskRemoveRemEnvServer(id core.ID) {
	if h, ok := u.state.RemEnv(id); ok {
		u.askRemoveRemEnvServer(h)
	}
}

func (u *UI) AskUpdateRemEnv(id core.ID) {
	if h, ok := u.state.RemEnv(id); ok && u.remEnvSrc != nil {
		u.askUpdateRemEnv(h)
	}
}

func (u *UI) askUpdateRemEnv(h core.RemEnv) {
	c := u.remEnvSrc.RemEnvCarried(h.Facts.Arch)
	live, _ := u.remEnvSrc.RemEnvLive(h.ID)
	if _, ends := core.RemEnvUpdateSaid(h, u.remEnvUpdate(h)); ends != "" {
		u.AskUpdateRemEnvNow(h.ID, "")
		return
	}
	named := core.VersionNamed(c.VersionOf())
	title := fmt.Sprintf("Update bento's server on %s to %s?", h.Name, named)
	what := named
	if _, other := remenv.UpdateDue(c, h.Revision, live.Hello); other {
		title = fmt.Sprintf("Replace bento's server on %s with this Mac's build of %s?", h.Name, named)
		what = "this Mac's build of " + named
	}
	u.askRemEnv(remEnvAsk{Title: title,
		Message: fmt.Sprintf("bento sends %s from this Mac, %s, %s, checks its sum on %s and starts it in place of the one there. bento never puts an older one in place of a newer.", what, remenv.MB(c.Size), c.Provenance(), h.Name),
		Action:  "Update", Safe: true, Do: func() { u.remEnvSrc.UpdateRemEnvServer(h.ID) }})
}

func (u *UI) remEnvUpdate(h core.RemEnv) core.RemEnvUpdate {
	c := u.remEnvSrc.RemEnvCarried(h.Facts.Arch)
	live, read := u.remEnvSrc.RemEnvLive(h.ID)
	read = read && live.Hello.Revision != 0
	from := h.ServerVersion()
	if read {
		from = live.Hello.VersionOf()
	}
	handsOver := remenvapi.HandsOver(h.Revision, live.Hello.Capabilities, read)
	return core.RemEnvUpdate{Revision: c.Revision, To: c.VersionOf(), Signed: c.Signed,
		Effect:       u.state.UpdateEffectOf(h.ID, from, c.VersionOf(), core.RemEnvChanges, handsOver),
		CantHandOver: !handsOver, Agents: live.Stats.Agents,
		Whose: remenv.WhoseWords(remenv.MacsOf(live.Agents, h.Device))}
}

func (u *UI) AskUpdateRemEnvNow(id, notice core.ID) {
	h, ok := u.state.RemEnv(id)
	if !ok || u.remEnvSrc == nil {
		return
	}
	up := u.remEnvUpdate(h)
	_, ends := core.RemEnvUpdateSaid(h, up)
	var after core.Command
	if notice != "" {
		after = core.DismissNotice{ID: notice}
	}
	if ends == "" {
		u.sink.Push(core.UpdateRemEnv{ID: id})
		if after != nil {
			u.sink.Push(after)
		}
		return
	}
	msg := ends
	if len(up.Effect.Panes) > 0 {
		msg = u.rollingWords(core.RollingView{Place: id, Waiting: up.Effect.Panes}).RestartAllSheet("there")
		if up.CantHandOver {
			msg = "The server that runs there (" + h.ServerVersion().String() + ") can't hand over. " + msg
		}
		if up.Whose != "" {
			msg += " Agents working there: " + up.Whose + "."
		}
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   "Update " + h.Name + " to " + up.To.Words() + " now?",
		Message: msg,
		Action:  "Update Now",
		Cmd:     core.UpdateRemEnv{ID: id},
		After:   after,
		Plain:   true,
	})
}

func (u *UI) OpenRemEnvFolder(h core.RemEnv) {
	u.OpenSettingsAt(uiview.PageRemEnvs)
	s := &u.remEnvSet
	s.shown = h.ID
	if u.remEnvFolderWhy(h) != "" {
		s.folderFor = ""
		return
	}
	s.folderFor, s.folderSent, s.folderAsked = h.ID, "", ""
	s.folder.SingleLine, s.folder.Submit = true, true
	dir := h.Choice.DirOf()
	s.folder.SetText(dir)
	s.folder.SetCaret(len(dir), len(dir))
	s.folderFocus = true
}

func remEnvFolderGrey(h core.RemEnv) string {
	if h.Setup.State == core.SetupRunning || h.Setup.State == core.SetupWaits {
		return "Setting up: change the folder when it ends"
	}
	return ""
}

func (u *UI) remEnvFolderEvents(gtx layout.Context, h core.RemEnv, s *remEnvSettings) {
	if s.folderFocus {
		s.folderFocus = false
		gtx.Execute(key.FocusCmd{Tag: &s.folder})
	}
	if s.folderChange.Clicked(gtx) && u.remEnvFolderWhy(h) == "" {
		u.OpenRemEnvFolder(h)
	}
	open := s.folderFor == h.ID
	if s.folderCancel.Clicked(gtx) {
		s.folderFor, open = "", false
		u.remEnvSrc.ForgetRemEnvFolderChange(h.ID)
	}
	submitted := false
	for {
		ev, ok := s.folder.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			submitted = true
		case widget.ChangeEvent:
			s.folderEdited = u.now
		}
	}
	if !open {
		return
	}
	change, running := u.remEnvSrc.RemEnvFolderChange(h.ID)
	running = running && change.Running
	dir := strings.TrimSpace(s.folder.Text())
	u.lookAtTypedFolder(gtx, h, &s.folder, s.folderEdited, &s.folderAsked, submitted)
	if (s.folderDo.Clicked(gtx) || submitted) && !running && u.folderStand(h, dir).Problem == "" && u.folderStand(h, dir).Checking == "" {
		s.folderSent = dir
		u.remEnvSrc.ChangeRemEnvFolder(h.ID, dir, nil)
	}
	if s.folderSent != "" && remenv.SameDir(h.Choice.DirOf(), s.folderSent) {
		s.folderFor, s.folderSent = "", ""
	}
}

func (u *UI) remEnvFolderRows(b *settingsview.PageRows, h core.RemEnv, s *remEnvSettings) {
	dir := h.Choice.DirOf()
	b.Group("remenv-folder", "Source code", nil)
	free := u.folderStand(h, dir).Free
	line := strings.TrimPrefix(free+" · new clones and their worktrees go here", " · ")
	change, changing := u.remEnvSrc.RemEnvFolderChange(h.ID)
	control := u.monoWords("remenv-page:folder-words", dir)
	row := settingsview.LookRow{ID: "remenv-page:folder", Label: "Folder", Line: line}
	switch grey := u.remEnvFolderWhy(h); {
	case s.folderFor == h.ID && (grey == "" || changing && change.Running):
		typed := strings.TrimSpace(s.folder.Text())
		stand := u.folderStand(h, typed)
		row.Line = ""
		row.LineW = func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(u.folderField(h, &s.folder, &s.folderRecheck, nil, "",
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case changing && change.Running:
						return u.DisabledButton(gtx, "btn:remenv-folder-do", "Change", "Trying a sandbox in "+change.Dir)
					case stand.Problem != "" || stand.Checking != "":
						return u.DisabledButton(gtx, "btn:remenv-folder-do", "Change", cmp.Or(stand.Problem, stand.Checking))
					case remenv.SameDir(typed, dir):
						return u.DisabledButton(gtx, "btn:remenv-folder-do", "Change", h.Name+" keeps source code there already")
					}
					return u.Button(gtx, &s.folderDo, "btn:remenv-folder-do", "Change", true)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &s.folderCancel, "btn:remenv-folder-cancel-change", "Cancel", false)
				})))}
			switch {
			case changing && change.Running:
				children = append(children, kit.Vspace(4), layout.Rigid(u.dimPara("remenv-page:folder-trying", "Trying a sandbox in "+change.Dir+" on "+h.Name+"… What is in "+dir+" stays there.")))
			case changing && change.Failed != "":
				children = append(children, kit.Vspace(4), layout.Rigid(u.Area("remenv-page:folder-failed", u.wrapText(theme.FontUI, theme.TextSizeNote, theme.Danger, change.Failed))))
				for _, ps := range change.Ran {
					if ps.Failed != "" {
						children = append(children, kit.Vspace(2), layout.Rigid(u.dimPara("remenv-page:folder-ran", ps.Text+": "+ps.Why())))
					}
				}
			default:
				children = append(children, kit.Vspace(4), layout.Rigid(u.dimPara("remenv-page:folder-stays", "What is in "+dir+" stays there; new clones and their worktrees go to the new folder. bento tries a sandbox there first.")))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
	case grey != "":
		row.Line = grey
		control = besides(control, func(gtx layout.Context) layout.Dimensions {
			return u.DisabledRowButton(gtx, "btn:remenv-folder-change", "Change…", grey)
		})
	default:
		control = besides(control, func(gtx layout.Context) layout.Dimensions {
			return u.RowButton(gtx, &s.folderChange, "btn:remenv-folder-change", "Change…")
		})
	}
	row.Control = control
	b.Row(row, "The folder there where a space's clone and its worktrees are kept.")

	left := remenv.StillIn(dir, h.Facts.Home, u.remEnvWorktreeFolders(h.ID))
	olds := make([]string, 0, len(left))
	for old := range left {
		olds = append(olds, old)
	}
	sort.Strings(olds)
	for _, old := range olds {
		n := len(left[old])
		words := fmt.Sprintf("%d worktrees", n)
		if n == 1 {
			words = "1 worktree"
		}
		line := "They stay and work on there until you remove them"
		if n == 1 {
			line = "It stays and works on there until you remove it"
		}
		if remenv.SandboxDirProblem(old) == "" {
			if c, ok := u.remEnvSrc.RemEnvFolderCheck(h.ID, old); !ok {
				if !s.finding {
					u.remEnvSrc.CheckRemEnvFolder(h.ID, old)
				}
			} else if f := remenv.StandOf(old, h.Facts.Account, h.Name, 0, c).Free; f != "" {
				line += " · " + f
			}
		}
		b.Row(settingsview.LookRow{ID: "remenv-page:still-in:" + old, Label: "Still in " + old, Control: u.words("remenv-page:still-in-words:"+old, words), Line: line},
			"Worktrees made before the folder changed.")
	}
	u.startLeftRows(b, h, s)
}

func (u *UI) startLeftRows(b *settingsview.PageRows, h core.RemEnv, s *remEnvSettings) {
	for _, wt := range u.state.StartLeftOn(h.ID) {
		id := string(wt.ID)
		if s.startLeftRetry == nil {
			s.startLeftRetry = map[core.ID]*widget.Clickable{}
		}
		c := s.startLeftRetry[wt.ID]
		if c == nil {
			c = new(widget.Clickable)
			s.startLeftRetry[wt.ID] = c
		}
		words, line := "goes when "+h.Name+" answers", "Its start was cancelled or moved; nothing in it was committed"
		control := u.words("remenv-page:start-left-words:"+id, words)
		if f := wt.StartLeft.Failed; f != "" {
			words, line = "not removed", f
			wtID := wt.ID
			control = func(gtx layout.Context) layout.Dimensions {
				if c.Clicked(gtx) {
					u.sink.Push(core.RetryStartLeft{WorktreeID: wtID})
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.words("remenv-page:start-left-words:"+id, words)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.RowButton(gtx, c, "btn:remenv-start-left-retry:"+id, "Retry")
						})
					}),
				)
			}
		}
		b.Row(settingsview.LookRow{ID: "remenv-page:start-left:" + id, Label: "Still in " + wt.DisplayName(), Control: control, Line: line},
			"A worktree a start left there.")
	}
}

func (u *UI) remEnvWorktreeFolders(id core.ID) []string {
	var out []string
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != id {
				continue
			}
			if _, remote, ok := remenv.SplitRemEnvPath(wt.Path); ok {
				out = append(out, remote)
			}
		}
	}
	return out
}

const serverAskShown = 10

func (u *UI) pollServerAsk() {
	q, ok := u.remEnvSrc.RemEnvServerAsk()
	if !ok || q.ID == u.remEnvSheet.serverAsked || u.remEnvSheet.ask != nil {
		return
	}
	u.remEnvSheet.serverAsked = q.ID
	u.askRemEnv(u.serverAskSheet(q))
}

func serverAskWhy(q core.ServerRemoveAsk) string {
	var whys []string
	for _, f := range q.Conversations {
		if f.Why != "" && !slices.Contains(whys, f.Why) {
			whys = append(whys, f.Why)
		}
	}
	switch len(whys) {
	case 0:
		return q.Why
	case 1:
		return whys[0]
	}
	return "each row says why"
}

func listedOf(listed map[string]core.RemEnvConversation, paths []string) (core.RemEnvConversation, bool) {
	for _, p := range paths {
		if r, ok := listed[p]; ok {
			return r, true
		}
	}
	return core.RemEnvConversation{}, false
}

func (u *UI) serverAskListed(q core.ServerRemoveAsk) map[string]core.RemEnvConversation {
	if u.remEnvSrc == nil {
		return nil
	}
	asked := map[string]bool{}
	for _, f := range q.Conversations {
		asked[f.Path] = true
	}
	l, _ := u.remEnvSrc.RemEnvConversations(q.RemEnv)
	var out map[string]core.RemEnvConversation
	for _, r := range l.Rows {
		for _, f := range r.Files {
			if !asked[f] {
				continue
			}
			if out == nil {
				out = map[string]core.RemEnvConversation{}
			}
			out[f] = r
		}
	}
	return out
}

func serverRemoveAsk(q core.ServerRemoveAsk, listed map[string]core.RemEnvConversation) remEnvAsk {
	if q.Older != 0 {
		return remEnvAsk{
			Title:   "Remove bento's server from " + q.Place + " without updating it?",
			Message: "bento couldn't update it first (" + q.Why + "). This older server lists only the agents this Mac has records of: the conversations of agents started from other Macs are deleted with it, uncopied.",
			Action:  "Remove Anyway",
			Rows:    []remEnvAskRow{{Head: "Folder", Text: q.Folder}},
			Wide:    true,
		}
	}
	n, files := q.Sessions(), len(q.Conversations)
	convs := plural(n, "conversation", "conversations")
	them, what := "them", "them"
	if n == 1 {
		them, what = "it", "it"
	}
	if files != n {
		what = fmt.Sprintf("%s %s", map[bool]string{true: "its", false: "their"}[n == 1], plural(files, "file", "files"))
	}
	why := serverAskWhy(q)
	shared := why != "each row says why"
	because := " (" + strings.TrimSuffix(why, ".") + ")"
	if !shared {
		because = "; each row says why"
	}
	msg := fmt.Sprintf("%s %s only on %s: bento couldn't copy %s to This Mac%s. Removing the server deletes %s.",
		convs, map[bool]string{true: "is", false: "are"}[n == 1], q.Place, what, because, them)
	switch {
	case shared && why == core.WhyChanged:
		msg += " To keep " + map[bool]string{true: "it", false: "them"}[n == 1] + ", Cancel: Remove bento's Server… then copies " + them + " again once nothing writes " + them + " on " + q.Place + "."
	default:
		msg += " To keep " + map[bool]string{true: "it", false: "one"}[n == 1] + ", Cancel and copy it yourself from the folder below; Show Conversations… lists " + them + "."
	}
	ask := remEnvAsk{
		Title:   "Remove bento's server from " + q.Place + " and " + convs + "?",
		Message: msg,
		Action:  "Remove the Server and " + plural(n, "Conversation", "Conversations"),
		Rows:    []remEnvAskRow{{Head: "Folder", Text: q.Folder}},
		Wide:    true,
	}
	switch {
	case q.Ended == 1:
		ask.CancelNote = "Cancel leaves the server. The agent there was already ended: its tab offers Restart."
	case q.Ended > 1:
		ask.CancelNote = fmt.Sprintf("Cancel leaves the server. The %d agents there were already ended: their tabs offer Restart.", q.Ended)
	}
	left := q.Left()
	for i, c := range left {
		if i == serverAskShown {
			ask.Rows = append(ask.Rows, remEnvAskRow{Text: fmt.Sprintf("+%d more", len(left)-i)})
			break
		}
		r, isListed := listedOf(listed, c.Paths)
		head := cmp.Or(c.Agent, r.Prompt, "An agent this Mac has no record of")
		text := cmp.Or(c.Worktree, c.Project) + " · " + core.SizeWords(c.Size) + " · last written " + c.Written.Local().Format("Jan 2 15:04")
		if !shared && len(c.Whys) > 0 {
			text += " · " + strings.Join(c.Whys, "; ")
		}
		if isListed && r.Copy != nil {
			text += " · " + r.Copy.Fact()
		}
		ask.Rows = append(ask.Rows, remEnvAskRow{Head: head, Text: text, Dim: strings.Join(c.Files, ", ")})
	}
	return ask
}
