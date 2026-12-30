package ui

import (
	"cmp"
	"image"
	"slices"
	"strings"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type remEnvConvs struct {
	of                       core.ID
	readFor                  core.ID
	again                    widget.Clickable
	stripRemove, stripCancel widget.Clickable
	rows                     map[string]*gesture.Click
	keys                     bool
	cursor                   string
	at                       map[string]int
	left                     core.ID
	said                     string
	find                     widget.Editor
	only                     bool
	shown                    core.RemEnvConversations
	key                      uint64
	b                        *settingsview.PageRows
	lo, hi                   int
	wanted                   [3]int
	promptsOf                core.ID
}

const promptsAround = 5

func (s *remEnvConvs) drawn(at int) {
	if s.lo < 0 || at < s.lo {
		s.lo = at
	}
	s.hi = max(s.hi, at)
}

func (u *UI) wantPrompts(h core.RemEnv, l core.RemEnvConversations) {
	s := &u.remEnvSet.conv
	if s.lo < 0 || l.Err != "" || len(l.Rows) == 0 {
		return
	}
	from, to := max(s.lo-promptsAround, 0), min(s.hi+promptsAround, len(l.Rows)-1)
	if k := [3]int{from, to, len(l.Rows)}; k == s.wanted && s.promptsOf == h.ID {
		return
	}
	s.wanted, s.promptsOf = [3]int{from, to, len(l.Rows)}, h.ID
	sessions := make([]string, 0, to-from+1)
	for i := s.lo; i <= s.hi; i++ {
		sessions = append(sessions, l.Rows[i].Session)
	}
	for i := from; i <= to; i++ {
		if i < s.lo || i > s.hi {
			sessions = append(sessions, l.Rows[i].Session)
		}
	}
	u.remEnvSrc.WantRemEnvConversationPrompts(h.ID, sessions)
}

func (u *UI) forgetPrompts() {
	s := &u.remEnvSet.conv
	if s.promptsOf == "" || u.remEnvSrc == nil {
		return
	}
	u.remEnvSrc.ForgetRemEnvConversationPrompts(s.promptsOf)
	s.promptsOf, s.wanted = "", [3]int{}
}

func (s *remEnvConvs) row(session string) *gesture.Click {
	if s.rows == nil {
		s.rows = map[string]*gesture.Click{}
	}
	if s.rows[session] == nil {
		s.rows[session] = &gesture.Click{}
	}
	return s.rows[session]
}

const convTitleRunes = 72

func (u *UI) OpenRemEnvConversations(h core.RemEnv) {
	u.OpenSettingsAt(uiview.PageRemEnvs)
	s := &u.remEnvSet
	s.shown, s.conv.of, s.conv.said = h.ID, h.ID, ""
	s.conv.find.SetText("")
	s.conv.only = false
	u.ScrollPageTop(uiview.PageRemEnvs)
	if u.remEnvSrc != nil {
		s.conv.readFor = h.ID
		u.remEnvSrc.RefreshRemEnvConversations(h.ID)
	}
}

func convCountWords(l core.RemEnvConversations, read bool, name string) string {
	switch {
	case !read || l.Reading:
		return "Listing…"
	case l.Err != "":
		return "Can't be listed now"
	}
	return core.Thousands(len(l.Rows)) + " on " + name
}

func (u *UI) remEnvConversationsRow(b *settingsview.PageRows, h core.RemEnv) {
	s := &u.remEnvSet
	l, read := u.remEnvSrc.RemEnvConversations(h.ID)
	b.Row(settingsview.LookRow{ID: "remenv-page:conversations", Label: "Conversations", Control: besides(
		u.words("remenv-page:conversations-words", convCountWords(l, read, h.Name)),
		func(gtx layout.Context) layout.Dimensions {
			if s.away != "" {
				return u.DisabledRowButton(gtx, "btn:remenv-conversations", "Show…", s.away)
			}
			return u.RowButton(gtx, &s.convShow, "btn:remenv-conversations", "Show…")
		}),
	}, "Conversations stored on "+h.Name+". Remove bento's Server copies them to This Mac before deleting them there.")
}

func (u *UI) remEnvConvShown() (core.RemEnv, bool) {
	s := &u.remEnvSet
	if u.dialog.kind != uiview.DialogSettings || u.Settings.Page != uiview.PageRemEnvs || s.conv.of == "" || s.conv.of != s.shown {
		return core.RemEnv{}, false
	}
	return u.state.RemEnv(s.conv.of)
}

func (u *UI) settingsBack() bool {
	if u.dialog.kind != uiview.DialogSettings {
		return false
	}
	s := &u.remEnvSet
	if u.Settings.Page == uiview.PageRemEnvs {
		if h, ok := u.state.RemEnv(s.shown); ok && s.folderFor == h.ID && s.conv.of == "" {
			s.folderFor = ""
			if u.remEnvSrc != nil {
				u.remEnvSrc.ForgetRemEnvFolderChange(h.ID)
			}
			return true
		}
		if _, ok := u.remEnvConvShown(); ok {
			s.conv.of = ""
			return true
		}
		if _, ok := u.state.RemEnv(s.shown); ok {
			u.remEnvsToList()
			return true
		}
	}
	return u.SubPageBack()
}

func (u *UI) settingsEscWord() string {
	if w := u.settingsBackWord(); w != "" {
		return w
	}
	return "Close"
}

func (u *UI) settingsBackWord() string {
	if u.dialog.kind != uiview.DialogSettings {
		return ""
	}
	if u.Settings.Page == uiview.PageRemEnvs {
		if h, ok := u.state.RemEnv(u.remEnvSet.shown); ok && u.remEnvSet.folderFor == h.ID && u.remEnvSet.conv.of == "" {
			return "Cancel"
		}
		if h, ok := u.remEnvConvShown(); ok {
			return "Back to " + h.Name
		}
		if _, ok := u.state.RemEnv(u.remEnvSet.shown); ok {
			return "Back to " + uiview.PageName(uiview.PageRemEnvs)
		}
	}
	return u.SubPageBackWord()
}

func (u *UI) remEnvConversationsEvents(gtx layout.Context, h core.RemEnv) {
	s := &u.remEnvSet.conv
	if s.readFor != h.ID {
		s.readFor = h.ID
		u.remEnvSrc.RefreshRemEnvConversations(h.ID)
	}
	if s.again.Clicked(gtx) {
		u.remEnvSrc.RefreshRemEnvConversations(h.ID)
	}
	l, _ := u.remEnvSrc.RemEnvConversations(h.ID)
	l = s.pass(l)
	s.shown = l
	for _, r := range l.Rows {
		c := s.rows[r.Session]
		if c != nil && clicked(gtx, c) && u.openConv(h, r) {
			return
		}
	}
	u.convKeys(gtx, h, l)
}

func (s *remEnvConvs) finding() bool { return s.only || strings.TrimSpace(s.find.Text()) != "" }

func (s *remEnvConvs) pass(l core.RemEnvConversations) core.RemEnvConversations {
	if !s.finding() {
		return l
	}
	words := strings.Fields(strings.ToLower(s.find.Text()))
	rows := make([]core.RemEnvConversation, 0, len(l.Rows))
	for _, r := range l.Rows {
		if s.only && !convOnlyThere(r) {
			continue
		}
		text := strings.ToLower(r.Title + " " + r.Worktree + " " + r.Kind.Name())
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			rows = append(rows, r)
		}
	}
	l.Rows = rows
	return l
}

func convOnlyThere(r core.RemEnvConversation) bool {
	if r.Copy != nil {
		return r.Copy.Differs()
	}
	return r.Uncopyable != ""
}

func clicked(gtx layout.Context, c *gesture.Click) bool {
	hit := false
	for {
		e, ok := c.Update(gtx.Source)
		if !ok {
			return hit
		}
		hit = hit || e.Kind == gesture.KindClick
	}
}

func (u *UI) openConv(h core.RemEnv, r core.RemEnvConversation) bool {
	s := &u.remEnvSet.conv
	if r.NoOpen != "" {
		return false
	}
	if err := u.remEnvSrc.OpenRemEnvConversation(h.ID, r.Session, false); err != nil {
		s.said = u.lineSentence(err.Error())
		return false
	}
	s.said = ""
	if _, asked := u.serverAskOf(h.ID); !asked {
		u.CloseDialog()
		return true
	}
	return false
}

func (s *remEnvConvs) convCursor(l core.RemEnvConversations) int {
	if len(l.Rows) == 0 || l.Err != "" {
		return -1
	}
	for i, r := range l.Rows {
		if r.Session == s.cursor {
			return i
		}
	}
	return 0
}

func (u *UI) convKeys(gtx layout.Context, h core.RemEnv, l core.RemEnvConversations) {
	s := &u.remEnvSet.conv
	at := s.convCursor(l)
	if at >= 0 {
		s.cursor = l.Rows[at].Session
	}
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: &s.keys},
			key.Filter{Focus: &s.keys, Name: key.NameUpArrow},
			key.Filter{Focus: &s.keys, Name: key.NameDownArrow},
			key.Filter{Focus: &s.keys, Name: key.NameReturn},
			key.Filter{Focus: &s.keys, Name: key.NameEnter},
			key.Filter{Focus: &s.keys, Name: key.NameSpace},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || at < 0 {
			continue
		}
		switch e.Name {
		case key.NameUpArrow, key.NameDownArrow:
			to := at + 1
			if e.Name == key.NameUpArrow {
				to = at - 1
			}
			if to < 0 || to >= len(l.Rows) {
				continue
			}
			at, s.cursor = to, l.Rows[to].Session
			if row, ok := s.at[s.cursor]; ok {
				u.ShowPageRow(uiview.PageRemEnvs, row)
			}
		default:
			if u.openConv(h, l.Rows[at]) {
				return
			}
		}
	}
}

func (u *UI) serverAskOf(id core.ID) (core.ServerRemoveAsk, bool) {
	if u.remEnvSrc == nil {
		return core.ServerRemoveAsk{}, false
	}
	return u.remEnvSrc.RemEnvServerAskOn(id)
}

func (u *UI) serverAskStripEvents(gtx layout.Context, h core.RemEnv) {
	s := &u.remEnvSet.conv
	q, ok := u.serverAskOf(h.ID)
	remove, cancel := s.stripRemove.Clicked(gtx), s.stripCancel.Clicked(gtx)
	if !ok {
		return
	}
	if remove && u.serverAskStripGrey(h) == "" {
		u.askRemEnv(u.serverAskSheet(q))
	}
	if cancel {
		s.left = ""
		u.remEnvSrc.AnswerRemEnvServerAsk(q.ID, false)
	}
}

func (u *UI) serverAskStripGrey(h core.RemEnv) string {
	if l, _ := u.remEnvSrc.RemEnvConversations(h.ID); l.Err != "" {
		return convDownWords(h.Name)
	}
	return ""
}

func (u *UI) lineSentence(why string, names ...string) string {
	return strings.TrimSuffix(u.lineStart(why, names...), ".") + "."
}

func convDownWords(name string) string {
	return name + " doesn't answer: bento can't list its conversations"
}

func againWords(n int, name string) string {
	if n == 1 {
		return "1 agent runs on " + name + " again: Remove ends it first"
	}
	return plural(n, "agent", "agents") + " run on " + name + " again: Remove ends them first"
}

func (u *UI) serverAskSheet(q core.ServerRemoveAsk) remEnvAsk {
	src := u.remEnvSrc
	ask := serverRemoveAsk(q, u.serverAskListed(q))
	ask.Live = func() []remEnvAskRow { return serverRemoveAsk(q, u.serverAskListed(q)).Rows }
	ask.Do = func() { u.remEnvSet.conv.left = ""; src.AnswerRemEnvServerAsk(q.ID, true) }
	ask.Cancelled = func() { u.remEnvSet.conv.left = ""; src.AnswerRemEnvServerAsk(q.ID, false) }
	ask.Show, ask.ShowDo = "Show Conversations…", func() {
		if h, ok := u.state.RemEnv(q.RemEnv); ok {
			u.remEnvSet.conv.left = q.ID
			u.OpenRemEnvConversations(h)
		}
	}
	return ask
}

func (u *UI) cancelLeftServerAsk() {
	s := &u.remEnvSet.conv
	if s.left == "" || u.remEnvSrc == nil {
		return
	}
	left := s.left
	s.left, s.of = "", ""
	if q, ok := u.remEnvSrc.RemEnvServerAsk(); ok && q.ID == left {
		u.remEnvSrc.AnswerRemEnvServerAsk(q.ID, false)
	}
}

func (u *UI) serverAskStrip(h core.RemEnv, q core.ServerRemoveAsk, again int) kit.Notice {
	s := &u.remEnvSet.conv
	ask := serverRemoveAsk(q, nil)
	grey := u.serverAskStripGrey(h)
	line := ""
	switch {
	case grey != "":
		line = u.lineSentence(grey)
	case again > 0:
		line = againWords(again, h.Name) + "."
	}
	return kit.Notice{ID: "remenv-strip", Kind: kit.NoticeWaits, Title: ask.Title, Text: line, Actions: settingsview.Actions(
		func(gtx layout.Context) layout.Dimensions {
			return u.RowButton(gtx, &s.stripCancel, "btn:remenv-strip-cancel", cmp.Or(ask.Cancel, "Cancel"))
		},
		func(gtx layout.Context) layout.Dimensions {
			if grey != "" {
				return u.DisabledRowButton(gtx, "btn:remenv-strip-remove", ask.Action+"…", u.lineSentence(grey))
			}
			return u.RowRemoveButton(gtx, &s.stripRemove, "btn:remenv-strip-remove", ask.Action+"…")
		},
	)}
}

func (u *UI) remEnvConversationsPage(gtx layout.Context, h core.RemEnv) layout.Dimensions {
	s := &u.remEnvSet.conv
	u.remEnvConversationsEvents(gtx, h)
	if s.of != h.ID {
		return u.remEnvPage(gtx, h)
	}
	all, read := u.remEnvSrc.RemEnvConversations(h.ID)
	l := s.shown
	q, asked := u.serverAskOf(h.ID)
	if k := u.convKey(h, l, read, q, asked) ^ uint64(len(all.Rows))<<1; s.b == nil || k != s.key {
		s.key = k
		s.b = u.NewRows(uiview.PageRemEnvs)
		u.remEnvConversationsRows(s.b, h, all, l, read, q, asked)
	}
	s.lo, s.hi = -1, -1
	dims := u.LayoutRows(gtx, s.b)
	u.wantPrompts(h, l)
	return dims
}

func (u *UI) remEnvConversationsRows(b *settingsview.PageRows, h core.RemEnv, all, shown core.RemEnvConversations, read bool, q core.ServerRemoveAsk, asked bool) {
	s := &u.remEnvSet.conv
	if asked {
		b.Notice(u.serverAskStrip(h, q, all.Again))
	}
	if all.Err != "" {
		reading := all.Reading
		b.Notice(kit.Notice{ID: "remenv-conversations:down", Kind: kit.NoticeBad, Title: convDownWords(h.Name) + ".", Raw: all.Err, Actions: func(gtx layout.Context) layout.Dimensions {
			if reading {
				return u.DisabledRowButton(gtx, "btn:remenv-conversations-again", "Try Again", "bento is listing them again.")
			}
			return u.RowPrimaryButton(gtx, &s.again, "btn:remenv-conversations-again", "Try Again")
		}})
		return
	}
	if s.said != "" {
		b.Note(s.said)
	}
	if all.Older {
		b.Note(core.OlderListWords(h.Name, u.updateButtonWords(h)))
	}
	if !read || all.Reading && len(all.Rows) == 0 {
		b.Row(settingsview.LookRow{ID: "remenv-conversations:reading", Label: "Listing the conversations on " + h.Name + "…"}, "")
		return
	}
	if len(all.Rows) == 0 {
		b.Row(settingsview.LookRow{ID: "remenv-conversations:none", Label: "No conversations on " + h.Name}, "No conversations on "+h.Name)
		return
	}
	resumes := "its own agent"
	if k := all.Kinds(); k != "" {
		resumes = k
	}
	b.OnPage(12, u.NoteColour("Press one to open it in an agent tab on "+h.Name+", where "+resumes+" resumes it.", theme.TextDim))
	b.Place("remenv-conversations")
	b.OnPage(4, u.convFindBar(h, all, shown, read))
	if len(shown.Rows) == 0 {
		none := "No conversation here has those words."
		if strings.TrimSpace(s.find.Text()) == "" {
			none = "Removing bento's server from " + h.Name + " would lose none of them."
		}
		b.Note(none)
		return
	}
	if s.at == nil {
		s.at = map[string]int{}
	}
	clear(s.at)
	day := ""
	for i, r := range shown.Rows {
		if d := dayLabel(u.now, r.Written); d != day {
			day = d
			b.Group("remenv-conversations:"+d, d, nil)
		}
		s.at[r.Session] = b.Len()
		b.InGroup(u.convRow(s.row(r.Session), r, h, i))
	}
}

func (u *UI) convFindBar(h core.RemEnv, all, shown core.RemEnvConversations, read bool) layout.Widget {
	s := &u.remEnvSet.conv
	only := 0
	for _, r := range all.Rows {
		if convOnlyThere(r) {
			only++
		}
	}
	count := convCountWords(all, read, h.Name)
	if s.finding() {
		count = core.Thousands(len(shown.Rows)) + " of " + count
	}
	return func(gtx layout.Context) layout.Dimensions {
		s.find.SingleLine = true
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.SizedEditor("field:remenv-conversations-find", &s.find, "Search", 240, kit.FieldWords)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if only == 0 && !s.only {
					return layout.Dimensions{}
				}
				on := 0
				if s.only {
					on = 1
				}
				return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LookTrack(gtx, "remenv-conversations-show", []string{"all", "only"}, []string{"All", "Only There, " + core.Thousands(only)}, on, kit.ArrowChooses, func(i int) {
						s.only = i == 1
						gtx.Execute(op.InvalidateCmd{})
					})
				})
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.words("remenv-conversations:count", count)),
		)
	}
}

func (u *UI) convRowLine(r core.RemEnvConversation) string {
	return r.Kind.Name() + " in " + cmp.Or(r.Worktree, "a worktree this Mac has no record of") + ", " + core.SizeWords(r.Size)
}

func convTag(r core.RemEnvConversation, place string) (tag string, warn bool) {
	switch {
	case r.Copy != nil:
		return r.Copy.Tag(place), r.Copy.Differs()
	case r.Uncopyable != "":
		return core.OnlyThereTag(place), true
	case r.OnMac:
		return "on This Mac too", false
	}
	return "", false
}

func convStayWords(r core.RemEnvConversation, h core.RemEnv) string {
	switch {
	case r.Copy != nil:
		return r.Copy.Words(h.Name)
	case r.Uncopyable != "":
		return core.StayWords(h.Name, r.Uncopyable, h.Facts.Home, r.Files)
	}
	return ""
}

func (u *UI) convRow(c *gesture.Click, r core.RemEnvConversation, h core.RemEnv, at int) layout.Widget {
	id := "remenv-conv:" + r.Session
	if r.NoOpen == "" {
		id = "btn:remenv-conv:" + r.Session
	}
	tag, warn := convTag(r, h.Name)
	when := core.ClockOf(r.Written)
	if r.Written.IsZero() {
		when = ""
	}
	t := settingsview.Thing{ID: "remenv-conversation:" + r.Session, Tile: u.SettingsView.Monogram(r.Kind.Name()), Name: codeview.TruncateRunes(r.Title, convTitleRunes), Beside: u.convRowLine(r),
		State: when, Ink: settingsview.StateFine()}
	if warn {
		t.State, t.StateUnder, t.Ink = uiview.UpperFirst(tag), when, settingsview.StateWaits()
		if r.Asked {
			t.Ink = settingsview.StateBad()
		}
	}
	if stay := convStayWords(r, h); stay != "" {
		t.Line = stay
	}
	if r.NoOpen != "" {
		t.Grey = strings.TrimSpace(t.Line + " " + u.lineSentence(r.NoOpen, r.Worktree))
	} else {
		t.Actions = func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.icons.Collapsed, 14, theme.TextDim)
		}
	}
	face := func(gtx layout.Context) layout.Dimensions { return u.ThingView(gtx, t) }
	keys := &u.remEnvSet.conv.keys
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		u.remEnvSet.conv.drawn(at)
		keyed := gtx.Source.Focused(keys) && u.remEnvSet.conv.cursor == r.Session && u.Modal() == "dialog"
		m := op.Record(gtx.Ops)
		dims := face(gtx)
		call := m.Stop()
		switch {
		case keyed:
			kit.GroupRowFace(gtx, dims.Size, kit.GroupChosenFill(true))
			u.RowFilled()
		case r.NoOpen == "" && c.Hovered():
			kit.GroupRowFace(gtx, dims.Size, kit.GroupRowOver(false))
		}
		if r.Asked {
			kit.FillRectAt(gtx, image.Rect(0, gtx.Dp(6), gtx.Dp(3), dims.Size.Y-gtx.Dp(6)), theme.Danger)
		}
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		if r.NoOpen != "" {
			kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions { call.Add(gtx.Ops); return dims })
		} else {
			kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
				c.Add(gtx.Ops)
				call.Add(gtx.Ops)
				return dims
			})(gtx)
		}
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, keys)
		pass.Pop()
		area.Pop()
		return dims
	}
}

func (u *UI) convKey(h core.RemEnv, l core.RemEnvConversations, read bool, q core.ServerRemoveAsk, asked bool) uint64 {
	k := uint64(14695981039346656037)
	str := func(s string) {
		for i := 0; i < len(s); i++ {
			k = (k ^ uint64(s[i])) * 1099511628211
		}
		k = (k ^ 0xff) * 1099511628211
	}
	num := func(n int64) {
		for i := 0; i < 8; i++ {
			k = (k ^ uint64(byte(n>>(8*i)))) * 1099511628211
		}
	}
	flag := func(b bool) {
		if b {
			num(1)
		} else {
			num(0)
		}
	}
	num(u.now.Unix() / 60)
	str(h.Name)
	flag(read)
	flag(l.Reading)
	flag(l.Older)
	str(l.Err)
	num(int64(l.Again))
	num(l.At.UnixNano())
	flag(asked)
	str(string(q.ID))
	str(u.remEnvSet.conv.said)
	flag(u.remEnvSet.conv.only)
	num(int64(u.remEnvSet.conv.find.Len()))
	for _, r := range l.Rows {
		str(r.Session)
		str(r.Title)
		str(r.Worktree)
		str(r.Uncopyable)
		flag(r.Copy != nil)
		if c := r.Copy; c != nil {
			flag(c.Same)
			flag(c.HereNewer)
			flag(c.Rewritten)
			num(c.HereMore)
			num(c.ThereMore)
			num(c.Written.UnixNano())
			str(c.CantBring)
		}
		str(r.NoOpen)
		flag(r.OnMac)
		flag(r.Asked)
		num(r.Size)
		num(r.Written.UnixNano())
	}
	return k
}
