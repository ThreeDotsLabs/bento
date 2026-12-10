package ui

import (
	"cmp"
	"image"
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
	u.ScrollPageTop(uiview.PageRemEnvs)
	if u.remEnvSrc != nil {
		s.conv.readFor = h.ID
		u.remEnvSrc.RefreshRemEnvConversations(h.ID)
	}
}

func convCountWords(l core.RemEnvConversations, read bool, name string) string {
	switch {
	case !read || l.Reading:
		return "listing…"
	case l.Err != "":
		return "can't be listed now"
	}
	return core.Thousands(len(l.Rows)) + " on " + name
}

func (u *UI) remEnvConversationsRow(b *settingsview.PageRows, h core.RemEnv) {
	s := &u.remEnvSet
	l, read := u.remEnvSrc.RemEnvConversations(h.ID)
	b.Row(settingsview.LookRow{ID: "remenv-page:conversations", Label: "Conversations", Control: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.words("remenv-page:conversations-words", convCountWords(l, read, h.Name))),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.away != "" {
					return u.DisabledRowButton(gtx, "btn:remenv-conversations", "Show…", s.away)
				}
				return u.RowButton(gtx, &s.convShow, "btn:remenv-conversations", "Show…")
			}),
		)
	}}, "The conversations kept on "+h.Name+". Remove bento's Server copies them to This Mac, then deletes them there. Click one to open it in an agent tab on "+h.Name+".")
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
	for _, r := range l.Rows {
		c := s.rows[r.Session]
		if c != nil && clicked(gtx, c) && u.openConv(h, r) {
			return
		}
	}
	u.convKeys(gtx, h, l)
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

func (u *UI) serverAskStrip(h core.RemEnv, q core.ServerRemoveAsk, again int) layout.Widget {
	s := &u.remEnvSet.conv
	ask := serverRemoveAsk(q, nil)
	grey := u.serverAskStripGrey(h)
	line := grey
	if line == "" && again > 0 {
		line = againWords(again, h.Name)
	}
	return func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					rows := []layout.FlexChild{layout.Rigid(u.Area("remenv-strip:title", u.wrapText(theme.FontUIBold, theme.TextSize, theme.Text, ask.Title)))}
					if line != "" {
						rows = append(rows, kit.Vspace(4), layout.Rigid(u.dimPara("remenv-strip:line", line)))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				}),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.RowButton(gtx, &s.stripCancel, "btn:remenv-strip-cancel", cmp.Or(ask.Cancel, "Cancel"))
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if grey != "" {
						return u.DisabledRowButton(gtx, "btn:remenv-strip-remove", ask.Action+"…", u.lineSentence(grey))
					}
					return u.RowDangerButton(gtx, &s.stripRemove, "btn:remenv-strip-remove", ask.Action+"…")
				}),
			)
		})
		call := m.Stop()
		size := image.Pt(max(dims.Size.X, gtx.Constraints.Min.X), dims.Size.Y)
		kit.NoticeFace(gtx, size, theme.Caution)
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	}
}

func (u *UI) remEnvConversationsPage(gtx layout.Context, h core.RemEnv) layout.Dimensions {
	s := &u.remEnvSet.conv
	u.remEnvConversationsEvents(gtx, h)
	if s.of != h.ID {
		return u.remEnvPage(gtx, h)
	}
	l, read := u.remEnvSrc.RemEnvConversations(h.ID)
	q, asked := u.serverAskOf(h.ID)
	if k := u.convKey(h, l, read, q, asked); s.b == nil || k != s.key {
		s.key = k
		s.b = u.NewRows(uiview.PageRemEnvs)
		u.remEnvConversationsRows(s.b, h, l, read, q, asked)
	}
	s.lo, s.hi = -1, -1
	dims := u.LayoutRows(gtx, s.b)
	u.wantPrompts(h, l)
	return dims
}

func (u *UI) remEnvConversationsRows(b *settingsview.PageRows, h core.RemEnv, l core.RemEnvConversations, read bool, q core.ServerRemoveAsk, asked bool) {
	s := &u.remEnvSet.conv
	if asked {
		b.Widget(0, u.serverAskStrip(h, q, l.Again))
	}
	if s.said != "" {
		b.Note(s.said)
	}
	if l.Older {
		b.Note(core.OlderListWords(h.Name, u.updateButtonWords(h)))
	}
	if l.Err == "" && len(l.Rows) > 0 {
		resumes := "its own agent resumes it"
		if k := l.Kinds(); k != "" {
			resumes = k + " resumes it"
		}
		b.Note("Click a row to open it in an agent tab on " + h.Name + ": " + resumes + " there.")
	}
	b.Group("remenv-conversations", "On "+h.Name, u.words("remenv-conversations:count", convCountWords(l, read, h.Name)))
	switch {
	case l.Err != "":
		reading := l.Reading
		b.Row(settingsview.LookRow{ID: "remenv-conversations:down", Label: convDownWords(h.Name), Line: l.Err, Control: func(gtx layout.Context) layout.Dimensions {
			if reading {
				return u.DisabledRowButton(gtx, "btn:remenv-conversations-again", "Try Again", "bento is listing them again.")
			}
			return u.RowButton(gtx, &s.again, "btn:remenv-conversations-again", "Try Again")
		}}, convDownWords(h.Name))
		return
	case !read || l.Reading && len(l.Rows) == 0:
		b.Row(settingsview.LookRow{ID: "remenv-conversations:reading", Label: "Listing the conversations on " + h.Name + "…"}, "")
		return
	case len(l.Rows) == 0:
		b.Row(settingsview.LookRow{ID: "remenv-conversations:none", Label: "No conversations on " + h.Name}, "No conversations on "+h.Name)
		return
	}
	if s.at == nil {
		s.at = map[string]int{}
	}
	clear(s.at)
	for i, r := range l.Rows {
		s.at[r.Session] = b.Len()
		b.InGroup(u.convRow(s.row(r.Session), r, h, i))
	}
}

func (u *UI) convRowLine(r core.RemEnvConversation) string {
	return joinDots(r.Kind.Name(), cmp.Or(r.Worktree, "a worktree this Mac has no record of"), core.SizeWords(r.Size), cmp.Or(uiview.Ago(u.now, r.Written), "just now"))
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
	title := codeview.TruncateRunes(r.Title, convTitleRunes)
	line := u.convRowLine(r)
	tag, warn := convTag(r, h.Name)
	stay := convStayWords(r, h)
	ink, tagInk := theme.Text, theme.TextDim
	if r.NoOpen != "" {
		ink = theme.TextFaint
	}
	if r.Asked && warn {
		tagInk = theme.Danger
	}
	face := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 9, Bottom: 9, Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSize, ink, title)
							l.MaxLines = 1
							return kit.LabelledBox(id+":title", l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if tag == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: 12}.Layout(gtx, kit.LabelledBox(id+":tag", u.Label(theme.FontUI, theme.TextSizeNote, tagInk, tag).Layout))
						}),
					)
				}),
				kit.Vspace(2),
				layout.Rigid(kit.LabelledBox(id+":line", u.NoteColour(line, theme.TextDim))),
			}
			if stay != "" {
				rows = append(rows, kit.Vspace(2), layout.Rigid(kit.LabelledBox(id+":stay", u.NoteColour(stay, theme.TextDim))))
			}
			if r.NoOpen != "" {
				rows = append(rows, kit.Vspace(2), layout.Rigid(kit.LabelledBox(id+":why", u.NoteColour(u.lineSentence(r.NoOpen, r.Worktree), theme.TextDim))))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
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
			kit.FillRect(gtx, dims.Size, theme.Selected)
			u.RowFilled()
		case r.NoOpen == "" && c.Hovered():
			kit.FillRect(gtx, dims.Size, theme.Hover)
		}
		if r.Asked {
			kit.FillRectAt(gtx, image.Rect(0, gtx.Dp(6), gtx.Dp(3), dims.Size.Y-gtx.Dp(6)), theme.Danger)
		}
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		if r.NoOpen != "" {
			kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions { call.Add(gtx.Ops); return dims })
		} else {
			kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
				pointer.CursorPointer.Add(gtx.Ops)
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
