package codeview

import (
	"cmp"
	"fmt"
	"image/color"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type LangSource interface {
	LangStatus(wt core.ID, path string) lang.Status
	InstallServer(langID string)
	DeclineServer(langID string)
	CheckServer(langID string)
	NavHint(wt core.ID, path string) string
	UseOutdated(langID string)
	RestartServer(wt core.ID, path string)
	StopServer(wt core.ID, path string)
	GetRuntime(wt core.ID, path string)
	CancelRuntime(wt core.ID, path string)
	LangRuntimes() []lang.Download
	RemoveRuntime(r server.Runtime)
	AnswerServer(wt core.ID, path, title string)
	DismissProblem(wt core.ID, path, source string)
	Diagnostics(wt core.ID, path string) []lang.Diagnostic
	WorktreeDiagnostics(wt core.ID, path string) []lang.Diagnostic
	OpenDocument(wt core.ID, path, text string)
	ChangeDocument(wt core.ID, path, text string)
	SavedDocument(wt core.ID, path string)
	CloseDocument(wt core.ID, path string)
	Navigate(kind lang.Kind, wt core.ID, path string, line, col int) int
	NavResult(id int) (locs []lang.Location, done bool, errMsg string)
	Symbols(query string) int
	SymbolResult(id int) (locs []lang.Location, done bool, failed string, loading []string)
	SelectionLadder(wt core.ID, path string, version uint64, line, col int) (lang.Ladder, bool)
	SemanticSpans(wt core.ID, path string, version uint64) ([][]highlight.Span, bool)
	Arrows(wt core.ID, path string, version uint64) (map[int]lang.Arrow, bool)
	Hover(wt core.ID, path string, line, col int) int
	HoverResult(id int) (lang.Hover, bool, string)
	Format(wt core.ID, path string, part *lang.Span) int
	FormatResult(id int) ([]lang.Edit, bool, string)
	LinkTarget(wt core.ID, path, link string) int
	CancelAsk(id int)
	UsualAnswer(wt core.ID, path, what string) time.Duration
}

func (u *CodeView) SetLangSource(s LangSource) { u.LangSrc = s }

const docChangeDebounce = 150 * time.Millisecond

type navRequest struct {
	id           int
	sent         bool
	kind         lang.Kind
	from         buffer.Pos
	at           buffer.Pos
	version      uint64
	word         string
	inFile       bool
	link         string
	asked, again time.Time
	byClick      bool
	cancel       func()
}

func (st *EditorState) NavText() string {
	if st.nav == nil || st.navMovedOn() {
		return ""
	}
	switch st.nav.kind {
	case lang.Definition:
		return "Finding declaration…"
	case lang.TypeDefinition:
		return "Finding type declaration…"
	case lang.Implementation:
		return "Finding implementations…"
	case lang.References:
		return "Finding usages…"
	}
	return "Finding…"
}

func (u *CodeView) LangStatus(st *EditorState) lang.Status {
	if u.LangSrc == nil || st.Path == "" {
		return lang.Status{State: "none", Language: highlight.Language(st.Path)}
	}
	return u.LangSrc.LangStatus(st.Wt, st.Path)
}

func LangText(s lang.Status) string {
	if s.RemEnv != "" && s.State == "loading" && s.Detail != "" {
		return s.Detail
	}
	t := langText(s)
	if w := serverWhere(s); t != "" && w != "" && s.State != "none" {
		t += " · " + w
	}
	return t
}

func serverWhere(s lang.Status) string {
	if s.RemEnv == "" {
		return ""
	}
	return RemEnvWhere(s.RemEnv)
}

func LangClock(s lang.Status, now time.Time) string {
	if s.Since.IsZero() || now.Sub(s.Since) < core.WaitShownAfter {
		return ""
	}
	_, clock := core.WaitWords(core.StepWait{Since: s.Since, Typical: s.Typical, Forecast: s.Forecast}, now)
	return clock
}

func langText(s lang.Status) string {
	if s.Server == "" {
		return ""
	}
	name := s.Server
	if s.Version != "" {
		name += " " + s.Version
	}
	if s.Fix != nil && s.Fix.Busy != "" {
		if s.Fix.Command != "" {
			return s.Server + " · " + s.Fix.Title + " runs"
		}
		_, far, _ := strings.Cut(s.Fix.Busy, ": ")
		return strings.TrimSuffix(s.Server+" · getting "+s.Fix.Title+" · "+strings.TrimPrefix(far, "downloading "), " · ")
	}
	switch s.State {
	case "none":
		if s.RemEnv != "" {
			return s.Server + " · " + remEnvNone(s)
		}
	case "ready":
		if s.Problem != "" {
			return name + " · problem"
		}
		return name + " · ready"
	case "loading":
		if s.Detail != "" {
			return name + " · " + s.Detail
		}
		return name + " · loading…"
	case "starting":
		return name + " · starting…"
	case "installing":
		return name + " · installing…"
	case "locating":
		return s.Server + " · looking…"
	case "missing":
		return s.Server + " · not installed"
	case "needs":
		if s.Needs != nil && s.Needs.Short != "" {
			return s.Server + " · needs " + s.Needs.Short
		}
		return s.Server + " · needs something"
	case "off":
		return s.Server + " · off in Settings"
	case "outdated":
		return name + " · outdated"
	case "failed":
		return name + " · failed"
	case "stopped":
		return name + " · stopped"
	}
	return name + " · off"
}

func RemEnvNoServer(host string) string {
	return "on " + host + " there is no language server in this build"
}

func RemEnvNotInImage(host, space, server string) string {
	return space + "'s image on " + host + " has no " + server
}

func RemEnvWhere(host string) string { return "on " + host }

func remEnvNone(s lang.Status) string {
	if s.NotInImage {
		return RemEnvNotInImage(s.RemEnv, s.Space, s.Server)
	}
	return RemEnvNoServer(s.RemEnv)
}

func serverName(s lang.Status) string {
	if s.Title != "" {
		return s.Title
	}
	return s.Server
}

func groupName(s lang.Status) string {
	if s.Group != "" {
		return s.Group
	}
	return s.Language
}

func NoServerWords(s lang.Status) (title, body string) {
	settings := "Settings › Editor › Language servers"
	switch s.State {
	case "none":
		if s.RemEnv != "" && s.NotInImage {
			return "No language server for " + s.Language, remEnvNone(s) + "."
		}
		if s.RemEnv != "" {
			return "No language server for " + s.Language, upperFirst(remEnvNone(s)) + "."
		}
		if strings.EqualFold(s.Language, lang.Plain.Name) {
			return "Nothing to look up in plain text", "Definitions and usages come from a language server, and bento reads this file as plain text."
		}
		return "No language server for " + s.Language, settings + " lists the languages that have one."
	case "missing":
		if s.Declined {
			return serverName(s) + " isn't installed", "Not Now hid its strip: " + settings + " installs it."
		}
		return serverName(s) + " isn't installed", "Install it in " + settings + ", or from the strip above the file in an editor tab."
	case "needs":
		if s.Needs == nil {
			break
		}
		body := upperFirst(s.Needs.Found) + "."
		if s.Needs.Command != "" {
			body += " " + s.Needs.Command + " installs it."
		}
		return serverName(s) + " needs " + s.Needs.What, body
	case "off":
		return s.Server + " is off", settings + " turns it on."
	case "failed":
		if LangExpired(s) {
			return s.Server + " has expired", upperFirst(langExpiredWhy(s))
		}
		body := cmp.Or(s.Detail, LangText(s))
		if s.ServerOlder != "" {
			if !strings.HasSuffix(body, ".") {
				body += "."
			}
			body += " " + s.ServerOlder
		}
		return serverName(s) + " stopped", body
	}
	return "No language server", LangText(s)
}

func (u *CodeView) noServer(st *EditorState, s lang.Status) {
	title, body := NoServerWords(s)
	n := core.Notice{Title: title, Body: body, Line: core.NoticeLineFailed, Until: u.Now().Add(EditorBalloonTime)}
	if s.State == "failed" {
		n.Until = time.Time{}
	}
	switch {
	case s.RemEnv != "":
	case s.State == "missing":
		n.Kind = core.LangServerNoticeKind
		n.Actions = []core.NoticeAction{{Label: "Install", Cmd: core.LangServerAction{Op: core.LangServerInstall, LangID: lang.ForPath(st.Path).ID}}}
	case s.State == "needs" && s.Needs != nil && s.Needs.Button != "":
		n.Kind = core.LangServerNoticeKind
		n.Actions = []core.NoticeAction{{Label: s.Needs.Button, Cmd: core.LangServerAction{Op: core.LangServerInstall, LangID: lang.ForPath(st.Path).ID}}}
	case s.State == "failed":
		n.Kind = core.LangServerNoticeKind
		update := core.NoticeAction{Label: LangUpdateLabel(s), Cmd: core.LangServerAction{Op: core.LangServerInstall, LangID: lang.ForPath(st.Path).ID}}
		restart := core.NoticeAction{Label: "Restart", Cmd: core.LangServerAction{Op: core.LangServerRestart, WorktreeID: st.Wt, Path: st.Path}}
		switch {
		case LangExpired(s) && s.Managed:
			n.Actions = []core.NoticeAction{update}
		case s.Newer != "":
			n.Actions = []core.NoticeAction{update, restart}
		default:
			n.Actions = append(fixNotice(st.Wt, st.Path, s.Fix), restart)
		}
	case s.State == "off", s.State == "needs", s.State == "none" && !strings.EqualFold(s.Language, lang.Plain.Name):
		n.Kind = core.LangServerNoticeKind
	}
	u.Sink().Push(core.AddNotice{Notice: n})
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (v *EditorPane) openDocument(u *CodeView, st *EditorState) {
	if u.LangSrc == nil || st.Buf == nil || st.docOpen {
		return
	}
	st.docOpen = true
	u.LangSrc.OpenDocument(st.Wt, st.Path, st.Buf.Text())
	st.docVersion = st.Buf.Version()
}

func (v *EditorPane) syncDocument(u *CodeView, st *EditorState, gtx layout.Context) {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen || st.docVersion == st.Buf.Version() {
		return
	}
	due := st.lastEdit.Add(docChangeDebounce)
	if gtx.Now.Before(due) {
		u.WakeAt(due)
		return
	}
	st.docVersion = st.Buf.Version()
	u.LangSrc.ChangeDocument(st.Wt, st.Path, st.Buf.Text())
}

func (v *EditorPane) closeDocument(u *CodeView, st *EditorState) {
	if u.LangSrc == nil || !st.docOpen {
		return
	}
	st.docOpen = false
	u.LangSrc.CloseDocument(st.Wt, st.Path)
}

const copiedFor = 2 * time.Second

func (v *EditorPane) layoutLangStrips(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	s := u.LangStatus(st)
	l := lang.ForPath(st.Path)
	group := lang.ServerGroup(l)
	install := uiview.StripAction{Id: "editor:lsp-install-" + group, Label: "Install", Primary: true, Do: func() { u.LangSrc.InstallServer(l.ID) }}
	notNow := uiview.StripAction{Id: "editor:lsp-install-no", Label: "Not Now", Do: func() { u.LangSrc.DeclineServer(l.ID) }}
	check := uiview.StripAction{Id: "editor:lsp-check-" + group, Label: "Check Again", Do: func() { u.LangSrc.CheckServer(l.ID) }}
	name := strings.TrimSpace(serverName(s) + " " + s.Pinned)
	if s.InASpacesImage() {
		return v.layoutRemEnvLangStrip(u, gtx, st, s, l)
	}
	switch s.State {
	case "missing":
		if s.Declined {
			return layout.Dimensions{}
		}
		if s.Failed != "" {
			install.Label = "Try Again"
			return u.langStrip(gtx, theme.Danger, s.Failed, []uiview.StripAction{install, notNow})
		}
		text := fmt.Sprintf("Navigation for %s needs %s", groupName(s), name)
		if s.Install != "" {
			text += " · " + s.Install
		}
		if s.Detail != "" {
			text = fmt.Sprintf("Navigation for %s needs %s: %s", groupName(s), serverName(s), s.Detail)
		}
		return u.langStrip(gtx, theme.Accent, text, []uiview.StripAction{install, notNow})
	case "needs":
		if s.Declined || s.Needs == nil {
			return layout.Dimensions{}
		}
		n := s.Needs
		text := fmt.Sprintf("Navigation for %s needs %s, which %s %s · %s", groupName(s), serverName(s), n.How, n.What, n.Found)
		if n.Command == "" {
			install.Off = "Nothing to install until this Mac has " + n.What + ": " + n.Found + "."
			return u.langStrip(gtx, theme.Caution, text, []uiview.StripAction{install, check, notNow})
		}
		text += " · " + n.Command
		copyCmd := uiview.StripAction{Id: "editor:lsp-copy-" + group, Label: "Copy Command", Tip: "Run in a terminal, then Check Again",
			Do: func() { u.SetPendingCopy(n.Command); u.langCopied = gtx.Now; u.WakeAt(gtx.Now.Add(copiedFor)) }}
		if !u.langCopied.IsZero() && gtx.Now.Sub(u.langCopied) < copiedFor {
			copyCmd.Label = "Copied"
		}
		actions := []uiview.StripAction{copyCmd, check, notNow}
		if n.Button != "" {
			install.Label, install.Tip = n.Button, "Opens its installer; Check Again when it is done"
			actions = append([]uiview.StripAction{install}, actions...)
		}
		return u.langStrip(gtx, theme.Caution, text, actions)
	case "locating":
		if !s.Again || s.Declined {
			return layout.Dimensions{}
		}
		check.Busy = true
		return u.langStrip(gtx, theme.Caution, "Looking for "+serverName(s)+"…", []uiview.StripAction{check, notNow})
	case "installing":
		if s.Declined {
			return layout.Dimensions{}
		}
		text := "Installing " + name
		if s.Detail != "" {
			text += " · " + s.Detail
		}
		return u.langStrip(gtx, theme.Accent, text, nil)
	case "outdated":
		text := fmt.Sprintf("%s %s on your PATH %s", s.Server, s.Version, s.Detail)
		return u.stripBar(gtx, "editor:lsp-outdated", theme.StatusColor(core.Working), text, []uiview.StripAction{
			{Id: "editor:lsp-update", Label: "Update to " + s.Pinned, Primary: true, Do: func() { u.LangSrc.InstallServer(l.ID) }},
			{Id: "editor:lsp-keep", Label: "Keep", Do: func() { u.LangSrc.UseOutdated(l.ID) }},
		})
	case "failed":
		return v.layoutLangFailed(u, gtx, st, s, l)
	case "starting", "loading", "ready":
		return v.layoutLangProblem(u, gtx, st, s)
	}
	return layout.Dimensions{}
}

func (v *EditorPane) layoutLangProblem(u *CodeView, gtx layout.Context, st *EditorState, s lang.Status) layout.Dimensions {
	if s.Problem == "" {
		return layout.Dimensions{}
	}
	actions, text := u.fixActions(st, s)
	text = strings.TrimSpace(s.Problem + " " + text)
	if s.Fix != nil && (s.Fix.Busy != "" || s.Fix.Failed != "") {
		_, text = u.fixActions(st, s)
	}
	for i, title := range s.ProblemAsk {
		actions = append(actions, uiview.StripAction{Id: "editor:lsp-answer-" + title, Label: title, Primary: i == 0,
			Do: func() { u.LangSrc.AnswerServer(st.Wt, st.Path, title) }})
	}
	actions = append(actions, u.showLogActions(st, s)...)
	if s.Fix == nil || s.Fix.Busy == "" {
		actions = append(actions, uiview.StripAction{Id: "editor:lsp-problem-close", Label: "×", Tip: "Close until " + s.Server + " says something else",
			Do: func() { u.LangSrc.DismissProblem(st.Wt, st.Path, s.ProblemSource) }})
	}
	tone := theme.Caution
	if s.Fix != nil && s.Fix.Busy != "" {
		tone = theme.Accent
	} else if s.Fix != nil && s.Fix.Failed != "" {
		tone = theme.Danger
	}
	return u.stripBarLines(gtx, "editor:lsp-problem", tone, text, actions, false, 3)
}

func (u *CodeView) fixActions(st *EditorState, s lang.Status) ([]uiview.StripAction, string) {
	f := s.Fix
	if f == nil {
		return nil, ""
	}
	get := uiview.StripAction{Id: "editor:lsp-fix", Label: f.Label, Primary: true, Do: func() { u.LangSrc.GetRuntime(st.Wt, st.Path) }}
	var tab []uiview.StripAction
	if f.Tab != "" {
		tab = []uiview.StripAction{{Id: "editor:lsp-fix-tab", Label: "Show Tab", Do: func() { u.Sink().Push(core.SelectTab{ID: core.ID(f.Tab)}) }}}
	}
	switch {
	case f.Busy != "" && f.Command != "":
		return tab, f.Busy + "."
	case f.Busy != "":
		return []uiview.StripAction{{Id: "editor:lsp-fix-cancel", Label: "Cancel", Do: func() { u.LangSrc.CancelRuntime(st.Wt, st.Path) }}}, f.Busy + "."
	case f.Failed != "":
		get.Label = "Retry"
		return append([]uiview.StripAction{get}, tab...), f.Failed
	case f.None != "":
		return nil, f.None + "."
	}
	if f.Command != "" {
		return []uiview.StripAction{get}, f.Note + "."
	}
	return []uiview.StripAction{get}, f.Label + " " + f.Note + "."
}

func fixNotice(wt core.ID, path string, f *lang.Fix) []core.NoticeAction {
	if f == nil || f.Busy != "" || f.None != "" {
		return nil
	}
	return []core.NoticeAction{{Label: f.Label, Cmd: core.LangServerAction{Op: core.LangServerFix, WorktreeID: wt, Path: path}}}
}

func (u *CodeView) showLogActions(st *EditorState, s lang.Status) []uiview.StripAction {
	if s.Log == "" {
		return nil
	}
	return []uiview.StripAction{{Id: "editor:lsp-log", Label: "Show Log", Of: keymap.ServerLog, Do: func() { u.ShowServerLog(st.Wt, s) }}}
}

func (u *CodeView) ShowServerLog(wt core.ID, s lang.Status) {
	if s.Log == "" {
		u.editorSaid("No log yet", cmp.Or(s.Server, "This file's language server")+" hasn't started, so it has said nothing.")
		return
	}
	u.Sink().Push(core.OpenFile{WorktreeID: wt, Path: s.Log, Scratch: true, Pin: true, ReadOnly: true, Title: s.Server + " Log"})
}

func (u *CodeView) LangMenu(st *EditorState, s lang.Status) []menus.MenuItem {
	items := []menus.MenuItem{
		{Id: "lsp-log", Label: "Show " + s.Server + " Log", Of: keymap.ServerLog, Disabled: s.Log == "", Action: func() { u.ShowServerLog(st.Wt, s) }},
	}
	if word, _ := ProblemsWord(s); word != "" {
		items = append(items, menus.MenuItem{Id: "lsp-problems", Label: "Show Problems in Code", Of: keymap.CodeProblems, Action: func() { u.ShowCodeProblems(st) }})
	}
	if f := s.Fix; f != nil && f.Busy == "" && f.None == "" {
		items = append(items, menus.MenuItem{Id: "lsp-fix", Label: f.Label, Action: func() { u.LangSrc.GetRuntime(st.Wt, st.Path) }})
	}
	switch s.State {
	case "starting", "loading", "ready", "failed", "stopped":
		items = append(items, menus.MenuItem{Id: "lsp-restart", Label: "Restart " + s.Server, Action: func() { u.LangSrc.RestartServer(st.Wt, st.Path) }})
	}
	return items
}

func LangTone(s lang.Status) color.NRGBA {
	switch {
	case s.State == "failed":
		return theme.Danger
	case s.Problem != "":
		return theme.Caution
	}
	return theme.TextDim
}

func (v *EditorPane) layoutLangFailed(u *CodeView, gtx layout.Context, st *EditorState, s lang.Status, l lang.Language) layout.Dimensions {
	group := lang.ServerGroup(l)
	update := uiview.StripAction{Id: "editor:lsp-update", Label: LangUpdateLabel(s), Primary: true, Do: func() { u.LangSrc.InstallServer(l.ID) }}
	restart := uiview.StripAction{Id: "editor:lsp-restart", Label: "Restart", Primary: true, Do: func() { u.LangSrc.RestartServer(st.Wt, st.Path) }}
	if LangExpired(s) {
		text := LangExpiredText(s)
		switch {
		case s.Managed && s.Failed != "":
			update.Label = "Try Again"
			return u.stripBarLines(gtx, "editor:lsp-failed", theme.Danger, text, []uiview.StripAction{update}, false, 2)
		case s.Managed:
			return u.stripBarLines(gtx, "editor:lsp-failed", theme.Danger, text, []uiview.StripAction{update}, false, 2)
		}
		actions := []uiview.StripAction{restart}
		if cmd := langUpgradeCommand(s); cmd != "" {
			restart.Primary = false
			copyCmd := uiview.StripAction{Id: "editor:lsp-copy-" + group, Label: "Copy Command", Primary: true, Tip: "Run in a terminal, then Restart",
				Do: func() { u.SetPendingCopy(cmd); u.langCopied = gtx.Now; u.WakeAt(gtx.Now.Add(copiedFor)) }}
			if !u.langCopied.IsZero() && gtx.Now.Sub(u.langCopied) < copiedFor {
				copyCmd.Label = "Copied"
			}
			actions = []uiview.StripAction{copyCmd, restart}
		}
		return u.stripBarLines(gtx, "editor:lsp-failed", theme.Danger, text, actions, false, 2)
	}
	lines := 2
	if s.ServerOlder != "" {
		lines = 3
	}
	actions := []uiview.StripAction{restart}
	if s.Newer != "" {
		restart.Primary = false
		actions = []uiview.StripAction{update, restart}
	}
	text := LangFailedText(s)
	if fix, more := u.fixActions(st, s); more != "" {
		restart.Primary = false
		actions[len(actions)-1] = restart
		actions = append(fix, actions...)
		text, lines = strings.TrimSuffix(text, ".")+". "+more, 3
		if s.Fix.Busy != "" || s.Fix.Failed != "" {
			text = more
		}
	}
	actions = append(actions, u.showLogActions(st, s)...)
	return u.stripBarLines(gtx, "editor:lsp-failed", theme.Danger, text, actions, false, lines)
}

func LangExpired(s lang.Status) bool {
	return s.State == "failed" && !s.InASpacesImage() &&
		(strings.Contains(s.Detail, "has expired") || strings.Contains(s.Output, "has expired"))
}

func LangUpdateLabel(s lang.Status) string {
	if s.Newer != "" {
		return "Update to " + s.Newer
	}
	return "Update"
}

func langExpiredWhy(s lang.Status) string {
	why := "its builds stop working about a month after they're built."
	switch {
	case !s.Managed:
		if cmd := langUpgradeCommand(s); cmd != "" {
			return why + " It isn't bento's install: " + cmd + " updates it."
		}
		return why + " It isn't bento's install: update it where it came from, " + s.Where + "."
	case s.Install != "":
		return why + " Update " + strings.TrimSuffix(s.Install, ".") + "."
	}
	return why
}

func LangExpiredText(s lang.Status) string {
	who := strings.TrimSpace(s.Server + " " + s.Version)
	if s.Managed && s.Failed != "" {
		failed := s.Failed
		if !strings.HasSuffix(failed, ".") {
			failed += "."
		}
		return who + " has expired. " + failed
	}
	return who + " has expired: " + langExpiredWhy(s)
}

func langUpgradeCommand(s lang.Status) string {
	if strings.Contains(s.Where, "/homebrew/") || strings.HasPrefix(s.Where, "/usr/local/") {
		return "brew upgrade " + s.Server
	}
	return ""
}

func RemEnvAddLabel(s lang.Status) string {
	return "Add to " + s.Space + "'s Tools…"
}

func RemEnvLangStripText(s lang.Status) string {
	switch {
	case s.State == "none" && s.NotInImage:
		return fmt.Sprintf("Navigation for %s needs %s · %s", groupName(s), serverName(s), RemEnvNotInImage(s.RemEnv, s.Space, s.Server))
	case s.State == "outdated":
		return fmt.Sprintf("%s %s in %s's image on %s %s", s.Server, s.Version, s.Space, s.RemEnv, s.Detail)
	}
	return ""
}

func (v *EditorPane) layoutRemEnvLangStrip(u *CodeView, gtx layout.Context, st *EditorState, s lang.Status, l lang.Language) layout.Dimensions {
	if s.State == "failed" {
		lines := 1
		if s.ServerOlder != "" {
			lines = 3
		}
		return u.stripBarLines(gtx, "editor:lsp-failed", theme.Danger, LangFailedText(s), append([]uiview.StripAction{
			{Id: "editor:lsp-restart", Label: "Restart", Primary: true, Do: func() { u.LangSrc.RestartServer(st.Wt, st.Path) }},
		}, u.showLogActions(st, s)...), false, lines)
	}
	if dims := v.layoutLangProblem(u, gtx, st, s); dims.Size.Y > 0 {
		return dims
	}
	text := RemEnvLangStripText(s)
	if text == "" || s.Declined && s.State != "outdated" {
		return layout.Dimensions{}
	}
	add := uiview.StripAction{Id: "editor:lsp-add-tools", Label: RemEnvAddLabel(s), Primary: true, Do: func() { u.OpenSpaceToolSearch(core.ID(s.SpaceID), s.AddTool) }}
	if s.AddOff != "" {
		add.Off = upperFirst(s.AddOff) + "."
	}
	if s.State == "outdated" {
		if s.Pinned != "" {
			add.Label = "Add " + s.Server + " " + s.Pinned + " to " + s.Space + "'s Tools…"
		}
		keep := uiview.StripAction{Id: "editor:lsp-keep", Label: "Keep", Do: func() { u.LangSrc.UseOutdated(l.ID) }}
		return u.stripBar(gtx, "editor:lsp-outdated", theme.StatusColor(core.Working), text, []uiview.StripAction{add, keep})
	}
	notNow := uiview.StripAction{Id: "editor:lsp-install-no", Label: "Not Now", Do: func() { u.LangSrc.DeclineServer(l.ID) }}
	return u.langStrip(gtx, theme.Accent, text, []uiview.StripAction{add, notNow})
}

func LangFailedText(s lang.Status) string {
	text := s.Who() + " stopped"
	switch r, _ := utf8.DecodeRuneInString(s.Detail); {
	case strings.HasPrefix(s.Detail, s.Server+" stopped"):
		text = s.Detail
	case s.Detail == "":
		text += "."
	case unicode.IsUpper(r):
		text += ". " + s.Detail
	default:
		text += ": " + s.Detail
	}
	if s.ServerOlder == "" {
		return text
	}
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text + " " + s.ServerOlder
}

func (u *CodeView) nothingFound(st *EditorState, at buffer.Pos, title, word string) {
	if s := u.LangStatus(st); s.Problem != "" {
		n := core.Notice{Title: title + " for " + word, Body: s.Problem, Line: core.NoticeLineFailed, Kind: core.LangServerNoticeKind, Until: u.Now().Add(EditorBalloonTime)}
		if s.Log != "" {
			n.Actions = append(fixNotice(st.Wt, st.Path, s.Fix), core.NoticeAction{Label: "Show Log", Cmd: core.LangServerAction{Op: core.LangServerShowLog, WorktreeID: st.Wt, Path: st.Path}})
		}
		u.Sink().Push(core.AddNotice{Notice: n})
		return
	}
	if hint := u.LangSrc.NavHint(st.Wt, st.Path); hint != "" {
		u.saidAtCaret(st, at, title+" for "+word, hint)
		return
	}
	u.saidAtCaret(st, at, title, "for "+word)
}

func (st *EditorState) wordAt(p buffer.Pos) string {
	if st.Buf == nil {
		return ""
	}
	r := st.Buf.WordAt(p)
	if r.Empty() {
		return ""
	}
	return st.Buf.Slice(r)
}

func (v *EditorPane) navigate(u *CodeView, st *EditorState, kind lang.Kind, at buffer.Pos, inFile bool) {
	if u.LangSrc == nil || st.Buf == nil || st.rev != "" {
		return
	}
	if n := st.nav; n != nil && !st.navMovedOn() && n.kind == kind && n.at == at && n.inFile == inFile && n.link == "" {
		n.again = u.Now()
		return
	}
	st.dropNav()
	req := &navRequest{kind: kind, from: st.Caret(), at: at, version: st.Buf.Version(), word: st.wordAt(at), inFile: inFile, asked: u.Now()}
	switch s := u.LangStatus(st); s.State {
	case "ready", "loading":
		v.sendNav(u, st, req)
	case "starting", "locating", "installing":
	case "stopped":
		u.LangSrc.RestartServer(st.Wt, st.Path)
	default:
		u.noServer(st, s)
		return
	}
	st.nav = req
	u.WakeAt(time.Now().Add(30 * time.Millisecond))
}

func (v *EditorPane) sendNav(u *CodeView, st *EditorState, req *navRequest) {
	id := u.LangSrc.Navigate(req.kind, st.Wt, st.Path, req.at.Line, req.at.Col)
	req.id, req.sent = id, true
	src := u.LangSrc
	req.cancel = func() { src.CancelAsk(id) }
}

func (st *EditorState) dropNav() {
	if st.nav != nil && st.nav.cancel != nil {
		st.nav.cancel()
	}
	st.nav = nil
}

func (st *EditorState) navMovedOn() bool {
	return st.Buf == nil || st.Caret() != st.nav.from || st.Buf.Version() != st.nav.version
}

func (v *EditorPane) pollNav(u *CodeView, st *EditorState, wt core.Worktree, gtx layout.Context) {
	if st.nav == nil || u.LangSrc == nil {
		return
	}
	if st.navMovedOn() {
		if st.Buf != nil && st.Caret() == st.nav.from && st.Buf.Version() != st.nav.version && st.nav.sent {
			at, server := st.nav.at, serverName(u.LangStatus(st))
			st.dropNav()
			u.saidAtCaret(st, at, "Not looked up", "the file changed while "+server+" worked")
			return
		}
		st.dropNav()
		return
	}
	if s := u.LangStatus(st); st.nav.sent && (s.State == "failed" || s.State == "stopped") {
		st.dropNav()
		return
	}
	if !st.nav.sent {
		switch s := u.LangStatus(st); s.State {
		case "ready", "loading":
			v.sendNav(u, st, st.nav)
		case "starting", "locating", "installing":
			u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
			return
		default:
			st.dropNav()
			u.noServer(st, s)
			return
		}
	}
	locs, done, errMsg := u.LangSrc.NavResult(st.nav.id)
	if !done {
		u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
		return
	}
	req := *st.nav
	st.nav = nil
	if strings.Contains(errMsg, "didn't answer within") {
		v.failAt(u, st, req, "Could not find the "+req.kind.String(), errMsg)
		return
	}
	if req.link != "" {
		v.landLink(u, st, req, locs, errMsg)
		return
	}
	if errMsg != "" {
		v.failAt(u, st, req, "Could not find the "+req.kind.String(), errMsg)
		return
	}
	if len(locs) == 1 && locs[0].OutsideOn != "" {
		u.editorSaid("No "+req.kind.String()+" to open", u.OutsideWords(req.kind.String(), locs[0]))
		return
	}
	if req.inFile {
		var kept []lang.Location
		for _, l := range locs {
			if l.WorktreeID == string(st.Wt) && l.Path == st.Path {
				kept = append(kept, l)
			}
		}
		locs = kept
	}
	if req.kind == lang.References {
		v.showUsages(u, st, wt, req, locs)
		return
	}
	switch len(locs) {
	case 0:
		u.nothingFound(st, req.at, "No "+req.kind.String()+" found", req.word)
	case 1:
		if req.kind == lang.Definition && v.atLocation(st, locs[0], req.at) {
			v.navigate(u, st, lang.References, req.at, false)
			return
		}
		u.countNav(req.kind)
		v.jumpTo(u, st, locs[0])
	default:
		u.countNav(req.kind)
		u.openNavChooser(v, st, req, locs)
	}
}

func (u *CodeView) countNav(kind lang.Kind) {
	switch kind {
	case lang.Definition:
		u.CountUse(func(c *reportpb.Usage) { c.Editor.WentToDeclaration++ })
	case lang.Implementation:
		u.CountUse(func(c *reportpb.Usage) { c.Editor.WentToImplementation++ })
	case lang.References:
		u.CountUse(func(c *reportpb.Usage) { c.Editor.UsagesFound++ })
	case lang.TypeDefinition:
	}
}

func (v *EditorPane) atLocation(st *EditorState, l lang.Location, at buffer.Pos) bool {
	if l.Path != st.Path || (l.WorktreeID != "" && l.WorktreeID != string(st.Wt)) {
		return false
	}
	if l.Line-1 != at.Line {
		return false
	}
	if l.EndCol > l.Col && (at.Col < l.Col || at.Col > l.EndCol) {
		return false
	}
	return true
}

func (v *EditorPane) jumpTo(u *CodeView, st *EditorState, l lang.Location) {
	if !v.hosted && l.WorktreeID == string(st.Wt) && l.Path == st.Path && st.Buf != nil {
		from := st.Caret()
		st.SetCaret(buffer.Pos{Line: l.Line - 1, Col: l.Col})
		st.PendingReveal, st.PendingCentre = true, true
		st.revealInDoc(l.Line)
		if tab := u.tabOfPane(st.paneID); tab != "" {
			u.Sink().Push(core.NavJump{TabID: tab, FromLine: from.Line + 1, FromCol: from.Col, Line: l.Line, Col: l.Col})
		}
		return
	}
	if l.WorktreeID != "" {
		u.Sink().Push(core.OpenFile{WorktreeID: core.ID(l.WorktreeID), Path: l.Path, Line: l.Line, Col: l.Col})
		return
	}
	u.Sink().Push(core.OpenFile{WorktreeID: st.Wt, Path: l.Path, Line: l.Line, Col: l.Col, Scratch: true, Pin: true})
}

func (v *EditorPane) showUsages(u *CodeView, st *EditorState, wt core.Worktree, req navRequest, locs []lang.Location) {
	if len(locs) == 0 {
		u.nothingFound(st, req.at, "No usages found", req.word)
		return
	}
	u.countNav(req.kind)
	if u.State().Settings.Editor.UsagesPopup {
		u.openNavChooser(v, st, req, locs)
		return
	}
	var matches []grep.Match
	for _, l := range locs {
		wtID := l.WorktreeID
		if wtID == "" {
			wtID = string(st.Wt)
		}
		end := l.EndCol
		if l.EndLine != l.Line || end <= l.Col {
			end = l.Col + len([]rune(req.word))
		}
		matches = append(matches, grep.Match{Worktree: wtID, Path: l.Path, Line: l.Line, Col: l.Col, Text: l.Text, Spans: [][2]int{{l.Col, end}}})
	}
	u.ShowUsages(req.word, matches)
}

type NavPopup struct {
	Nav      *navChooser
	symQuery string
	symDue   time.Time
	symID    int
}

type NavPopupRef struct {
	*NavPopup
	*uiview.PopupList
}

type navChooser struct {
	pane     core.ID
	host     *EditorState
	code     *EditorPane
	title    string
	Locs     []lang.Location
	headings bool
	failed   string
	loading  []string
}

func (u *CodeView) openNavChooser(v *EditorPane, st *EditorState, req navRequest, locs []lang.Location) {
	title := fmt.Sprintf("%ss of %s · %d", strings.ToUpper(req.kind.String()[:1])+req.kind.String()[1:], req.word, len(locs))
	if req.kind == lang.Definition {
		title = fmt.Sprintf("Declaration of %s · %d targets", req.word, len(locs))
	}
	c := &navChooser{pane: st.paneID, title: title, Locs: locs}
	if v.hosted {
		c.host, c.code = st, v
	}
	u.OpenNavPopup(NavPopup{Nav: c}, uiview.PopupList{Kind: uiview.PopupNavChooser})
}

func (u *CodeView) LayoutNavChooser(gtx layout.Context) {
	p := u.NavPopupRef()
	c := p.Nav
	code := &u.Code
	st, ok := u.Code.States[c.pane]
	if c.host != nil {
		code, st, ok = c.code, c.host, true
	}
	if c == nil || !ok {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	n := len(c.Locs)
	pick := func() {
		if p.Selected < 0 || p.Selected >= n {
			return
		}
		l := c.Locs[p.Selected]
		u.ClearPopup()
		code.jumpTo(u, st, l)
		u.SetFocusArea(uiview.AreaPane)
		u.SetRefocus()
	}
	for {
		ev, ok := gtx.Event(DigitFilters(&p.Tag,
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn, Optional: keymap.Shortcut()},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := u.PopupDigitRow(uiview.FieldDigit(e, "")); i >= 0 {
			p.Selected = i
			pick()
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.Escape()
			return
		case key.NameDownArrow:
			p.Selected = (p.Selected + 1) % n
		case key.NameUpArrow:
			p.Selected = (p.Selected - 1 + n) % n
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range c.Locs {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			pick()
			return
		}
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, p.Selected, GotoFileRows, n)
	u.Overlay(gtx, layout.N, 120, 640, "popup:nav", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.LabelledBox("nav:title", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, c.title).Layout)),
					)
				})
			}),
		}
		for i := p.Scroll; i < min(p.Scroll+GotoFileRows, n); i++ {
			children = append(children, layout.Rigid(u.navRow(c, i)))
		}
		children = append(children, kit.Vspace(6))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *CodeView) navRow(c *navChooser, i int) layout.Widget {
	p := u.NavPopupRef()
	l := c.Locs[i]
	where := fmt.Sprintf("%s:%d", l.Path, l.Line)
	if l.WorktreeID != "" {
		if w, ok := u.WorktreeByID(core.ID(l.WorktreeID)); ok && w.ID != u.State().ActiveWorktreeID {
			where = w.DisplayName() + " · " + where
		}
	}
	text := strings.TrimSpace(l.Text)
	if l.Name != "" {
		text = l.Name
		if l.Detail != "" {
			where = l.Detail + " · " + where
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		return u.ClickRow(gtx, &p.Clicks[i], fmt.Sprintf("nav:%s:%d", l.Path, l.Line), i == p.Selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					u.RowNumber(fmt.Sprintf("nav:%s:%d", l.Path, l.Line), u.PopupRowKey(i)),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, text).Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, where).Layout),
				)
			})
		})
	}
}

func (u *CodeView) openSymbols() {
	st, _, ok := u.ActiveEditor()
	if !ok {
		return
	}
	headings := core.IsMarkdownPath(st.Path) && st.Buf != nil
	if u.LangSrc == nil && !headings {
		return
	}
	u.OpenNavPopup(NavPopup{Nav: &navChooser{pane: st.paneID, title: "Go to Symbol", headings: headings}}, uiview.PopupList{Kind: uiview.PopupSymbols})
	u.PopupList().Query.SingleLine, u.PopupList().Query.Submit = true, true
}

func (u *CodeView) symbolsProblem(gtx layout.Context, st *EditorState, s lang.Status, why string) layout.Dimensions {
	actions, more := u.fixActions(st, s)
	for i := range actions {
		actions[i].Id = strings.Replace(actions[i].Id, "editor:", "symbols:", 1)
	}
	why = strings.TrimSpace(why + " " + more)
	if s.Log != "" {
		actions = append(actions, uiview.StripAction{Id: "symbols:lsp-log", Label: "Show Log", Of: keymap.ServerLog, Do: func() {
			u.Escape()
			u.ShowServerLog(st.Wt, s)
		}})
	}
	return u.stripBarLines(gtx, "symbols:lsp-problem", theme.Caution, why, actions, false, 3)
}

func (u *CodeView) LayoutSymbols(gtx layout.Context) {
	p := u.NavPopupRef()
	c := p.Nav
	st, ok := u.Code.States[c.pane]
	if c == nil || !ok {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	q := strings.TrimSpace(p.Query.Text())
	if c.headings {
		if q != p.symQuery || c.Locs == nil {
			p.symQuery = q
			c.Locs = mdHeadings(st, q)
			p.Selected, p.Scroll = 0, 0
		}
	} else if q != p.symQuery {
		p.symQuery = q
		p.symDue = gtx.Now.Add(100 * time.Millisecond)
	}
	if !p.symDue.IsZero() {
		if gtx.Now.Before(p.symDue) {
			u.WakeAt(p.symDue)
		} else {
			p.symDue = time.Time{}
			if q != "" {
				p.symID = u.LangSrc.Symbols(q)
			} else {
				c.Locs, p.symID = nil, 0
			}
		}
	}
	if p.symID != 0 {
		locs, done, failed, loading := u.LangSrc.SymbolResult(p.symID)
		if done {
			c.failed, c.loading = failed, loading
			c.Locs, p.symID, p.Selected, p.Scroll = locs, 0, 0, 0
		} else {
			u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
		}
	}
	n := len(c.Locs)
	pick := func() {
		if p.Selected < 0 || p.Selected >= n {
			return
		}
		l := c.Locs[p.Selected]
		u.ClearPopup()
		u.CountUse(func(c *reportpb.Usage) { c.Editor.WentToSymbol++ })
		u.Code.jumpTo(u, st, l)
		u.SetFocusArea(uiview.AreaPane)
		u.SetRefocus()
	}
	if p.PickNow {
		p.PickNow = false
		pick()
		return
	}
	for {
		ev, ok := gtx.Event(DigitFilters(&p.Query,
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameReturn},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := u.PopupDigitRow(uiview.FieldDigit(e, p.Query.Text())); i >= 0 {
			p.Selected = i
			pick()
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.Escape()
			return
		case key.NameDownArrow:
			if n > 0 {
				p.Selected = (p.Selected + 1) % n
			}
		case key.NameUpArrow:
			if n > 0 {
				p.Selected = (p.Selected - 1 + n) % n
			}
		case key.NameReturn:
			pick()
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range c.Locs {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			pick()
			return
		}
	}
	p.Scroll = kit.ScrollToShow(p.Scroll, p.Selected, GotoFileRows, n)
	u.Overlay(gtx, layout.N, 120, 640, "popup:symbols", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Search, theme.IconInline, theme.TextDim)
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, u.Area("field:symbols", func(gtx layout.Context) layout.Dimensions {
							hint := "Go to Symbol · a type, function or method name"
							if c.headings {
								hint = "Go to Heading"
							}
							return u.Editor(&p.Query, hint).Layout(gtx)
						})),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
		}
		if n == 0 {
			msg := "type to search the workspace symbols"
			if p.symID != 0 {
				msg = "searching…"
			} else if q != "" {
				msg = "nothing found"
				if s := u.LangStatus(st); !c.headings && (s.Problem != "" || c.failed != "") {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.symbolsProblem(gtx, st, s, cmp.Or(s.Problem, c.failed))
					}))
				}
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx, kit.LabelledBox("symbols:empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
			}))
		}
		for i := p.Scroll; i < min(p.Scroll+GotoFileRows, n); i++ {
			children = append(children, layout.Rigid(u.navRow(c, i)))
		}
		if line := SymbolsLoadingLine(c.loading); line != "" && !c.headings && q != "" && p.symID == 0 {
			children = append(children, layout.Rigid(u.symbolsLoadingRow(line)))
		}
		children = append(children, kit.Vspace(6))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *EditorPane) semanticSpans(u *CodeView, st *EditorState) [][]highlight.Span {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen {
		return st.Spans
	}
	version := st.docVersion
	fresh := st.semVer == version && st.semSpansGen == st.spansGen && st.sem != nil
	if fresh && !st.semStale {
		return st.sem
	}
	sem, ok := u.LangSrc.SemanticSpans(st.Wt, st.Path, version)
	if !ok {
		if fresh {
			return st.sem
		}
		if st.semServer != nil && len(st.semServer) == st.Buf.LineCount() {
			st.sem = mergeSpans(st.Spans, st.semServer)
			st.semVer, st.semSpansGen, st.semStale = version, st.spansGen, true
			return st.sem
		}
		return st.Spans
	}
	st.semServer, st.semStale = sem, false
	st.sem = mergeSpans(st.Spans, sem)
	st.semVer, st.semSpansGen = version, st.spansGen
	return st.sem
}

func mergeSpans(base, sem [][]highlight.Span) [][]highlight.Span {
	n := max(len(base), len(sem))
	out := make([][]highlight.Span, n)
	for i := range n {
		var b, s []highlight.Span
		if i < len(base) {
			b = base[i]
		}
		if i < len(sem) {
			s = sem[i]
		}
		if len(s) == 0 {
			out[i] = b
			continue
		}
		var merged []highlight.Span
		for _, sp := range b {
			keep := sp.Kind == highlight.Comment || sp.Kind == highlight.String || sp.Kind == highlight.Escape
			if keep {
				merged = append(merged, sp)
				continue
			}
			cur := sp.Start
			for _, ss := range s {
				if ss.End <= cur || ss.Start >= sp.End {
					continue
				}
				if ss.Start > cur {
					merged = append(merged, highlight.Span{Start: cur, End: ss.Start, Kind: sp.Kind})
				}
				cur = max(cur, ss.End)
			}
			if cur < sp.End {
				merged = append(merged, highlight.Span{Start: cur, End: sp.End, Kind: sp.Kind})
			}
		}
		merged = append(merged, s...)
		sortSpans(merged)
		out[i] = merged
	}
	return out
}

func sortSpans(spans []highlight.Span) {
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j].Start < spans[j-1].Start; j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
}

func (v *EditorPane) arrows(u *CodeView, st *EditorState) map[int]lang.Arrow {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen {
		return nil
	}
	arrows, _ := u.LangSrc.Arrows(st.Wt, st.Path, st.docVersion)
	return arrows
}

func (v *EditorPane) prefetchLadder(u *CodeView, st *EditorState) {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen || st.docVersion != st.Buf.Version() {
		return
	}
	c := st.ladderPos()
	u.LangSrc.SelectionLadder(st.Wt, st.Path, st.docVersion, c.Line, c.Col)
}

func (u *CodeView) extendSelectionLSP(st *EditorState) bool {
	if u.LangSrc == nil || st.Buf == nil || !st.docOpen || st.docVersion != st.Buf.Version() || len(st.Sels) != 1 {
		return false
	}
	c := st.ladderPos()
	ladder, ok := u.LangSrc.SelectionLadder(st.Wt, st.Path, st.docVersion, c.Line, c.Col)
	if !ok {
		return false
	}
	cur := st.Sels[0].Range()
	for _, r := range ladder {
		next := buffer.Range{Start: buffer.Pos{Line: r[0], Col: r[1]}, End: buffer.Pos{Line: r[2], Col: r[3]}}
		if Encloses(next, cur) {
			st.Sels = []buffer.Selection{{Anchor: next.Start, Head: next.End, Goal: -1}}
			st.Primary = 0
			return true
		}
	}
	return false
}

func (u *CodeView) langStrip(gtx layout.Context, accent color.NRGBA, text string, actions []uiview.StripAction) layout.Dimensions {
	return u.stripBarLines(gtx, "editor:lsp-install", accent, text, actions, false, 2)
}
