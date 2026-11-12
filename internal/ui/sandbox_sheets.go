package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type secretsSheet struct {
	list     []core.Secret
	editing  int
	tests    []widget.Clickable
	edits    []widget.Clickable
	drops    []widget.Clickable
	add      widget.Clickable
	testAll  widget.Clickable
	name     widget.Editor
	values   []widget.Editor
	kinds    [][4]widget.Clickable
	srcKinds []core.SecretSourceKind
	srcDrops []widget.Clickable
	approves []widget.Clickable
	fallback widget.Clickable
	delivery [5]widget.Clickable
	deliver  core.SecretDelivery
	path     widget.Editor
	group    [2]widget.Clickable
	grp      core.SecretGroup
	failure  [2]widget.Clickable
	required bool
	setup    widget.Editor
	done     widget.Clickable
	cancel   widget.Clickable
	test     widget.Clickable
	err      string
}

func (s *secretsSheet) open(sb core.Sandbox) {
	*s = secretsSheet{list: append([]core.Secret(nil), sb.Secrets...), editing: -1}
}

func (s *secretsSheet) result() []core.Secret { return s.list }

var sourceKinds = []core.SecretSourceKind{core.SourceCommand, core.SourceEnv, core.SourceKeychain, core.SourceFile}

func sourceKindName(k core.SecretSourceKind) string {
	switch k {
	case core.SourceCommand:
		return "Command on this Mac"
	case core.SourceEnv:
		return "Environment variable"
	case core.SourceKeychain:
		return "bento's Keychain item"
	}
	return "File"
}

func (s *secretsSheet) edit(i int) {
	s.editing, s.err = i, ""
	var sec core.Secret
	if i < len(s.list) {
		sec = s.list[i]
	}
	for _, ed := range []*widget.Editor{&s.name, &s.path, &s.setup} {
		ed.SingleLine = true
	}
	s.name.SetText(sec.Name)
	s.path.SetText(sec.Path)
	s.setup.SetText(sec.Setup)
	s.deliver, s.grp, s.required = sec.Delivery, sec.Group, sec.Required
	s.srcKinds, s.values = nil, nil
	for _, src := range sec.Sources {
		s.addSource(src)
	}
	if len(s.srcKinds) == 0 {
		s.addSource(core.SecretSource{Kind: core.SourceEnv})
	}
}

func (s *secretsSheet) addSource(src core.SecretSource) {
	var ed widget.Editor
	ed.SingleLine = true
	ed.SetText(src.Value)
	s.values = append(s.values, ed)
	s.srcKinds = append(s.srcKinds, src.Kind)
	s.kinds = append(s.kinds, [4]widget.Clickable{})
	s.srcDrops = append(s.srcDrops, widget.Clickable{})
	s.approves = append(s.approves, widget.Clickable{})
}

func (s *secretsSheet) editorSecret() core.Secret {
	sec := core.Secret{Name: strings.TrimSpace(s.name.Text()), Group: s.grp, Delivery: s.deliver, Required: s.required,
		Path: strings.TrimSpace(s.path.Text()), Setup: strings.TrimSpace(s.setup.Text())}
	for i, k := range s.srcKinds {
		if v := strings.TrimSpace(s.values[i].Text()); v != "" {
			sec.Sources = append(sec.Sources, core.SecretSource{Kind: k, Value: v})
		}
	}
	return sec
}

func (s *secretsSheet) commit() bool {
	sec := s.editorSecret()
	switch {
	case !validName(sec.Name):
		s.err = "The name is the variable the agent gets: letters, digits and _."
	case len(sec.Sources) == 0:
		s.err = "Add where the value comes from."
	case sec.Delivery == core.DeliverFile && !strings.HasPrefix(sec.Path, "/"):
		s.err = "A file needs an absolute path inside the sandbox."
	default:
		if s.editing < len(s.list) {
			s.list[s.editing] = sec
		} else {
			s.list = append(s.list, sec)
		}
		s.editing = -1
		return true
	}
	return false
}

func (u *UI) approvedCommands(f *sandboxForm, sec core.Secret) map[string]bool {
	out := map[string]bool{}
	for _, src := range sec.Sources {
		if src.Kind == core.SourceCommand && u.granted(f, core.GrantCommand, src.Value) {
			out[src.Value] = true
		}
	}
	return out
}

func (u *UI) secretsSheet(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	s := &f.secrets
	if s.editing >= 0 {
		return u.secretEditor(gtx, f)
	}
	if n := len(s.list); len(s.tests) < n {
		s.tests, s.edits, s.drops = make([]widget.Clickable, n+4), make([]widget.Clickable, n+4), make([]widget.Clickable, n+4)
	}
	if s.add.Clicked(gtx) {
		s.edit(len(s.list))
		return u.secretEditor(gtx, f)
	}
	for i := range s.list {
		if s.edits[i].Clicked(gtx) {
			s.edit(i)
			return u.secretEditor(gtx, f)
		}
		if s.tests[i].Clicked(gtx) && u.sandbox != nil {
			u.sandbox.TestSecret(f.spaceID, s.list[i], u.approvedCommands(f, s.list[i]))
		}
		if s.drops[i].Clicked(gtx) {
			s.list = append(s.list[:i:i], s.list[i+1:]...)
			return layout.Dimensions{}
		}
	}
	if s.testAll.Clicked(gtx) && u.sandbox != nil {
		for _, sec := range s.list {
			u.sandbox.TestSecret(f.spaceID, sec, u.approvedCommands(f, sec))
		}
	}
	scope := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Set once for this space: every agent tab in every worktree gets them, whatever the agent command or the sandbox. Values are never shown, stored or logged; bento resolves them once per run.")
	scope.MaxLines = 0
	children := []layout.FlexChild{layout.Rigid(scope.Layout), vspace(10)}
	hasSignIn := false
	for _, group := range []core.SecretGroup{core.SecretSignIn, core.SecretProject} {
		title := "The agent's sign-in"
		if group == core.SecretProject {
			title = "The project's secrets"
		}
		children = append(children, layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout), vspace(4))
		n := 0
		for i, sec := range s.list {
			if sec.Group != group {
				continue
			}
			n++
			if group == core.SecretSignIn {
				hasSignIn = true
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.secretRow(gtx, f, i, sec) }), vspace(4))
		}
		if n == 0 && group == core.SecretSignIn {
			children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "None here. "+u.signInWords(f.spaceID)).Layout), vspace(4))
		}
		children = append(children, vspace(8))
	}
	_ = hasSignIn
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &s.add, "btn:secret-add", "+ Add a secret…")
			}),
			hspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(s.list) == 0 {
					return layout.Dimensions{}
				}
				return u.link(gtx, &s.testAll, "btn:secret-test-all", "Test all")
			}),
		)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) secretRow(gtx layout.Context, f *sandboxForm, i int, sec core.Secret) layout.Dimensions {
	s := &f.secrets
	from := "no source"
	if len(sec.Sources) > 0 {
		from = sourceSummary(sec.Sources[0])
		if len(sec.Sources) > 1 {
			from += fmt.Sprintf(", then %d more", len(sec.Sources)-1)
		}
	}
	var st sandbox.SecretStatus
	if u.sandbox != nil && f.spaceID != "" {
		st = u.sandbox.SecretStatus(f.spaceID, sec.Name)
	}
	status, colour := "Not tested", theme.TextDim
	switch {
	case st.Testing:
		status, colour = "Resolving…", theme.TextDim
	case st.Resolved:
		status, colour = "Resolved · "+resolvedAgo(st.At), sbGreen()
	case st.Err != "":
		status, colour = "Not resolved", sbAmber()
	}
	return u.area("secret:"+sec.Name, func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, sec.Name).Layout),
					hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						who := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, from+" · "+deliveryName(sec))
						if !readableByOthers(f.sb.Type, sec) {
							return who.Layout(gtx)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(who.Layout),
							layout.Rigid(u.area("secret-readable:"+sec.Name, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · your other programs can read it").Layout)),
						)
					}),
					hspace(8),
					layout.Rigid(u.area("secret-status:"+sec.Name, u.label(theme.FontUI, theme.TextSizeSmall, colour, status).Layout)),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &s.tests[i], "secret-test:"+sec.Name, "Test")
					}),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &s.edits[i], "btn:secret-edit:"+sec.Name, "Edit")
					}),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &s.drops[i], "btn:secret-remove:"+sec.Name, "Remove")
					}),
				)
			}),
		}
		if st.Err != "" && !st.Resolved {
			rows = append(rows, layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, st.Err).Layout))
		}
		if w := githubTokenWarning(sec); w != "" {
			rows = append(rows, layout.Rigid(u.area("secret-writes:"+sec.Name, u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), w).Layout)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

func githubTokenWarning(sec core.Secret) string {
	if !sec.InSandbox() || sec.Name != "GH_TOKEN" && sec.Name != "GITHUB_TOKEN" {
		return ""
	}
	return sec.Name + " lets agents comment, push and merge as you without a card"
}

func sourceSummary(src core.SecretSource) string {
	switch src.Kind {
	case core.SourceCommand:
		return "runs " + truncate(firstLineOf(src.Value), 40)
	case core.SourceEnv:
		return "$" + src.Value + " on your Mac"
	case core.SourceKeychain:
		return "Keychain item " + src.Value
	}
	return "file " + src.Value
}

func readableByOthers(t core.SandboxType, sec core.Secret) bool {
	return t == core.SandboxMac && (sec.Delivery == core.DeliverAgent || sec.Delivery == core.DeliverAll)
}

func deliveryName(sec core.Secret) string {
	switch sec.Delivery {
	case core.DeliverAll:
		return "everything in the sandbox"
	case core.DeliverFile:
		return "a file at " + sec.Path
	case core.DeliverServices:
		return "services on your Mac only"
	case core.DeliverTools:
		return "bento's downloads of the space's own tools only"
	}
	return "the agent and what it runs"
}

func resolvedAgo(t time.Time) string {
	if t.IsZero() {
		return "just now"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	}
	return fmt.Sprintf("%d h ago", int(d.Hours()))
}

func (u *UI) secretEditor(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	s := &f.secrets
	if s.cancel.Clicked(gtx) {
		s.editing = -1
		return layout.Dimensions{}
	}
	if s.fallback.Clicked(gtx) {
		s.addSource(core.SecretSource{Kind: core.SourceEnv})
	}
	for i := range s.srcKinds {
		for k := range sourceKinds {
			if s.kinds[i][k].Clicked(gtx) {
				s.srcKinds[i] = sourceKinds[k]
			}
		}
		if s.approves[i].Clicked(gtx) {
			if v := strings.TrimSpace(s.values[i].Text()); v != "" {
				f.grant(core.GrantCommand, v)
			}
		}
		if s.srcDrops[i].Clicked(gtx) && len(s.srcKinds) > 1 {
			s.srcKinds = append(s.srcKinds[:i:i], s.srcKinds[i+1:]...)
			s.values = append(s.values[:i:i], s.values[i+1:]...)
			s.kinds = append(s.kinds[:i:i], s.kinds[i+1:]...)
			s.srcDrops = append(s.srcDrops[:i:i], s.srcDrops[i+1:]...)
			s.approves = append(s.approves[:i:i], s.approves[i+1:]...)
			return layout.Dimensions{}
		}
	}
	for i, d := range []core.SecretDelivery{core.DeliverAgent, core.DeliverAll, core.DeliverFile, core.DeliverServices, core.DeliverTools} {
		if s.delivery[i].Clicked(gtx) {
			s.deliver = d
		}
	}
	for i, g := range []core.SecretGroup{core.SecretSignIn, core.SecretProject} {
		if s.group[i].Clicked(gtx) {
			s.grp = g
		}
	}
	for i, req := range []bool{false, true} {
		if s.failure[i].Clicked(gtx) {
			s.required = req
		}
	}
	if s.test.Clicked(gtx) && u.sandbox != nil && f.spaceID != "" {
		sec := s.editorSecret()
		u.sandbox.TestSecret(f.spaceID, sec, u.approvedCommands(f, sec))
	}
	if s.done.Clicked(gtx) && s.commit() {
		return layout.Dimensions{}
	}
	radio := func(c *widget.Clickable, id, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.radioButton(gtx, c, id, label, "", on)
			})
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.field("field:secret-name", "Variable", &s.name, "CLAUDE_CODE_OAUTH_TOKEN", false)),
		vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				radio(&s.group[0], "secret-group:signin", "The agent's sign-in", s.grp == core.SecretSignIn),
				radio(&s.group[1], "secret-group:project", "The project's secrets", s.grp == core.SecretProject),
			)
		}),
		vspace(10),
		layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Where the value comes from, in order").Layout),
		vspace(4),
	}
	for i := range s.srcKinds {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sourceRow(gtx, f, i) }), vspace(6))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, &s.fallback, "btn:secret-fallback", "+ Add a fallback")
		}),
		vspace(10),
		layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Who gets it").Layout),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				radio(&s.delivery[0], "secret-delivery:agent", "The agent and what it runs", s.deliver == core.DeliverAgent),
				radio(&s.delivery[1], "secret-delivery:all", "Everything in the sandbox, shells you open in it too", s.deliver == core.DeliverAll),
				radio(&s.delivery[2], "secret-delivery:file", "A file at a path, with the variable holding the path", s.deliver == core.DeliverFile),
				radio(&s.delivery[3], "secret-delivery:services", "Only the services on your Mac that name it, never the sandbox", s.deliver == core.DeliverServices),
				radio(&s.delivery[4], "secret-delivery:tools", "Only bento's downloads of the space's own tools, never the sandbox", s.deliver == core.DeliverTools),
			)
		}),
	)
	if f.sb.Type == core.SandboxMac {
		children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "In the Mac sandbox a variable is readable by your other programs, other spaces' agents included: macOS lets any program of yours read another's environment. A file isn't, from other spaces' sandboxes.")
			l.MaxLines = 0
			return u.area("secret-delivery-mac", l.Layout)(gtx)
		}))
	}
	if s.deliver == core.DeliverFile {
		children = append(children, vspace(6), layout.Rigid(u.field("field:secret-path", "Path inside the sandbox", &s.path, "/home/claude/.config/gcp-sa-key.json", false)))
	}
	children = append(children,
		vspace(10),
		layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "When it can't be resolved").Layout),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				radio(&s.failure[0], "secret-failure:start", "Start anyway, badge on the tab", !s.required),
				radio(&s.failure[1], "secret-failure:stop", "Don't start", s.required),
			)
		}),
		vspace(10),
		layout.Rigid(u.field("field:secret-setup", "Then run inside, before the agent (optional)", &s.setup, "gcloud auth activate-service-account --key-file=$GOOGLE_APPLICATION_CREDENTIALS", false)),
	)
	if s.err != "" {
		children = append(children, vspace(8), layout.Rigid(u.area("secret-problem", u.label(theme.FontUI, theme.TextSizeSmall, sbRed(), s.err).Layout)))
	}
	if u.sandbox != nil && f.spaceID != "" {
		st := u.sandbox.SecretStatus(f.spaceID, strings.TrimSpace(s.name.Text()))
		line, c := "", theme.TextDim
		switch {
		case st.Testing:
			line = "Resolving…"
		case st.Resolved:
			line, c = "Last test: resolved from "+st.From+", "+resolvedAgo(st.At), sbGreen()
		case st.Err != "":
			line, c = "Last test: "+st.Err, sbAmber()
		}
		if line != "" {
			children = append(children, vspace(8), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, line).Layout))
		}
	}
	children = append(children, vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if f.spaceID == "" {
					return layout.Dimensions{}
				}
				return u.button(gtx, &s.test, "btn:secret-test", "Test", false)
			}),
			hspace(10),
			layout.Flexed(1, u.area("sheet:keys", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc cancels, back to Secrets").Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &s.cancel, "btn:secret-cancel", "Cancel", false)
			}),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &s.done, "btn:secret-done", "Done", true)
			}),
		)
	}))
	return labelledBox("dialog:secret", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		ok := r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9'
		if !ok {
			return false
		}
	}
	return true
}

func (u *UI) sourceRow(gtx layout.Context, f *sandboxForm, i int) layout.Dimensions {
	s := &f.secrets
	kind := s.srcKinds[i]
	hint := map[core.SecretSourceKind]string{
		core.SourceCommand:  "gcloud secrets versions access latest --secret=… --project=…",
		core.SourceEnv:      "CLAUDE_CODE_OAUTH_TOKEN",
		core.SourceKeychain: "claude-token",
		core.SourceFile:     "~/.config/app/token",
	}[kind]
	chips := []layout.FlexChild{}
	for k, sk := range sourceKinds {
		chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.chip(gtx, &s.kinds[i][k], fmt.Sprintf("secret-source-kind:%d:%s", i, sk), sourceKindName(sk), kind == sk)
			})
		}))
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append(chips,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(s.srcKinds) < 2 {
						return layout.Dimensions{}
					}
					return u.link(gtx, &s.srcDrops[i], fmt.Sprintf("btn:secret-source-remove:%d", i), "Remove")
				}),
			)...)
		}),
		vspace(4),
		layout.Rigid(u.field(fmt.Sprintf("field:secret-source:%d", i), "", &s.values[i], hint, false)),
	}
	if kind == core.SourceCommand {
		v := strings.TrimSpace(s.values[i].Text())
		rows = append(rows, vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v == "" {
				return layout.Dimensions{}
			}
			if u.granted(f, core.GrantCommand, v) {
				return u.label(theme.FontUI, theme.TextSizeSmall, sbGreen(), "Approved on this Mac, for exactly this text.").Layout(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), "Runs on your Mac as you, from the main checkout, when agents start.").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &s.approves[i], fmt.Sprintf("btn:secret-approve:%d", i), "Approve on this Mac")
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

type cachesSheet struct {
	found             []caches.Found
	folders           []caches.Folder
	strategies        [][]widget.Clickable
	offs              []widget.Clickable
	folderBox         []widget.Bool
	again             widget.Clickable
	add, addOK, empty widget.Clickable
	adding            bool
	addPath, addEnv   widget.Editor
	addProblem        string
}

func (c *cachesSheet) open(u *UI, f *sandboxForm) {
	*c = cachesSheet{}
	if u.sandbox != nil && f.spaceID != "" {
		c.found, c.folders = u.sandbox.SandboxCaches(f.spaceID)
		u.sandbox.RefreshSandboxCaches(f.spaceID)
	}
	f.sb.Caches = caches.Choices(f.sb.Caches, c.found)
	c.folderBox = make([]widget.Bool, len(c.folders))
	for i, fo := range c.folders {
		c.folderBox[i].Value = containsString(f.sb.Folders, fo.Path)
	}
}

func (c *cachesSheet) from(name string) string {
	for _, fo := range c.found {
		if fo.Name == name {
			return fo.From
		}
	}
	return "added by you"
}

func (u *UI) cachesSheet(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	c := &f.caches
	if c.again.Clicked(gtx) {
		c.open(u, f)
	}
	if c.empty.Clicked(gtx) {
		f.confirm = &sandboxConfirm{
			id:      "sandbox-empty-caches",
			title:   "Empty this space's caches?",
			message: "What its builds downloaded and compiled goes, and the next build starts from nothing. Shared caches and your Mac's own stay as they are.",
			button:  "Empty",
			apply: func(f *sandboxForm) {
				if u.sandbox != nil {
					u.sandbox.EmptySandboxCaches(f.spaceID)
				}
			},
		}
		return layout.Dimensions{}
	}
	if c.add.Clicked(gtx) {
		c.adding, c.addProblem = !c.adding, ""
		c.addPath.SetText("")
		c.addEnv.SetText("")
	}
	if c.addOK.Clicked(gtx) {
		own, err := caches.Own(c.addPath.Text(), c.addEnv.Text(), f.sb.Caches)
		if err != nil {
			c.addProblem = err.Error()
		} else {
			f.sb.Caches = append(f.sb.Caches, own)
			c.adding, c.addProblem = false, ""
		}
	}
	list := f.sb.Caches
	if len(c.strategies) < len(list) {
		c.strategies = make([][]widget.Clickable, len(list))
		c.offs = make([]widget.Clickable, len(list))
		for i := range c.strategies {
			c.strategies[i] = make([]widget.Clickable, 6)
		}
	}
	for i, ch := range list {
		k := caches.KindOf(ch)
		for j, st := range k.Strategies {
			if !c.strategies[i][j].Clicked(gtx) {
				continue
			}
			if st == core.CacheMac && !u.granted(f, core.GrantCacheMac, ch.Name) {
				idx := i
				name := ch.Name
				f.confirm = &sandboxConfirm{
					id:    "sandbox-cache-mac",
					title: "Let agents write your Mac's own " + k.Label + "?",
					message: "Your Mac's tools read this cache as they build. Whatever an agent writes into it, a build on your Mac " +
						"trusts: a cache is only as trustworthy as its least trusted writer.",
					gives:  "What you get: no second copy and no first-build wait.",
					button: "Share my cache",
					grant:  core.GrantCacheMac, value: name,
					apply: func(f *sandboxForm) { f.sb.Caches[idx].Strategy = core.CacheMac },
				}
				return layout.Dimensions{}
			}
			f.sb.Caches[i].Strategy = st
		}
		if c.offs[i].Clicked(gtx) {
			f.sb.Caches[i].Off = !f.sb.Caches[i].Off
		}
	}
	for i := range c.folderBox {
		if c.folderBox[i].Update(gtx) {
			var out []string
			for j, fo := range c.folders {
				if c.folderBox[j].Value {
					out = append(out, fo.Path)
				}
			}
			f.sb.Folders = out
		}
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Found in this repository").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &c.again, "btn:caches-look-again", "Look again")
				}),
				hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &c.add, "btn:caches-add", "Add a folder…")
				}),
			)
		}),
		vspace(4),
	}
	if c.adding {
		children = append(children,
			layout.Rigid(u.field("field:cache-path", "Folder inside the sandbox", &c.addPath, "/home/agent/.cache/pip", false)),
			vspace(6),
			layout.Rigid(u.field("field:cache-env", "Variable that points tools at it (optional; the Mac sandbox needs it)", &c.addEnv, "PIP_CACHE_DIR", false)),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &c.addOK, "btn:cache-add-ok", "Add", true)
					}),
					hspace(8),
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, sbRed(), c.addProblem).Layout),
				)
			}),
			vspace(10),
		)
	}
	if len(list) == 0 {
		children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "No go.mod or package.json here: no caches needed.").Layout))
	}
	for i, ch := range list {
		k := caches.KindOf(ch)
		path := ch.Path
		if path == "" {
			path = k.Path
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var chips []layout.FlexChild
			for j, st := range k.Strategies {
				on := ch.Strategy == st
				chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 4, Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.chip(gtx, &c.strategies[i][j], "cache-strategy:"+ch.Name+":"+string(st), cacheStrategyName(st), on)
					})
				}))
			}
			offLabel := "Turn off"
			if ch.Off {
				offLabel = "Turn on"
			}
			return u.area("cache:"+ch.Name, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						colour := theme.Text
						if ch.Off {
							colour = theme.TextFaint
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, colour, k.Label).Layout),
							hspace(8),
							layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.from(ch.Name)+" · "+path).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &c.offs[i], "btn:cache-off:"+ch.Name, offLabel)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if ch.Off {
							return layout.Dimensions{}
						}
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, chips...)
					}),
				)
			})(gtx)
		}), vspace(8))
	}
	costs := []string{
		"Fresh per space: the first build downloads and compiles everything; nothing of your Mac is readable.",
		"Per space + your Go downloads, read-only: the first build downloads nothing Go has on your Mac, private modules included; go checks each against go.sum.",
		"Copied from your Mac once: fast first build, a second copy on disk.",
		"Shared by all spaces: one copy; an agent in one space can poison another space's builds.",
		"Your Mac's own, writable: no copy, no wait; whatever an agent writes, your Mac's builds trust. Asks first.",
	}
	children = append(children, vspace(4), layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "What each choice costs").Layout), vspace(4))
	for _, line := range costs {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line)
		l.MaxLines = 0
		children = append(children, layout.Rigid(l.Layout), vspace(2))
	}
	if u.sandbox != nil && f.spaceID != "" && (f.sb.Type == core.SandboxDocker || f.sb.Type == core.SandboxMac) {
		st := u.sandbox.SandboxCacheState(f.spaceID)
		size := "Reading…"
		switch {
		case st.Doing == "Emptying":
			size = "Emptying…"
		case st.Problem != "":
			size = st.Problem
		case !st.At.IsZero():
			size = bytesText(st.Bytes) + " on disk, this space's own caches"
		}
		children = append(children, vspace(8),
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "This space's caches").Layout), vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, size)
						l.MaxLines = 0
						return u.area("caches-size", l.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &c.empty, "btn:caches-empty", "Empty…")
					}),
				)
			}))
	}
	if len(c.folders) > 0 {
		children = append(children, vspace(8), layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Folders built on your Mac").Layout), vspace(4))
		for i, fo := range c.folders {
			children = append(children, layout.Rigid(u.checkbox("checkbox:folder:"+fo.Path, &c.folderBox[i], fo.Path+": its own copy in the sandbox ("+fo.Why+")")))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

type imageSheet struct {
	own       [2]widget.Clickable
	custom    bool
	dockerfil widget.Editor
	context   widget.Editor
	tag       widget.Editor
	args      widget.Editor
	fresh     widget.Editor
	user      widget.Editor
	ownClaude widget.Bool
	was       []core.ImageFresh
}

func (m *imageSheet) open(sb core.Sandbox) {
	*m = imageSheet{custom: sb.Image.Dockerfile != ""}
	for _, ed := range []*widget.Editor{&m.dockerfil, &m.context, &m.tag, &m.user} {
		ed.SingleLine = true
	}
	m.dockerfil.SetText(sb.Image.Dockerfile)
	m.context.SetText(sb.Image.Context)
	m.tag.SetText(sb.Image.Tag)
	m.user.SetText(sb.Image.User)
	var args []string
	for _, kv := range sb.Image.Args {
		args = append(args, kv.Key+"="+kv.Value)
	}
	m.args.SetText(strings.Join(args, "\n"))
	m.was = sb.Image.Fresh
	m.fresh.SetText(sandbox.FreshLines(sb.Image.Fresh))
	m.ownClaude.Value = sb.Image.OwnClaude
}

func (m *imageSheet) apply(sb *core.Sandbox) {
	img := core.SandboxImage{User: strings.TrimSpace(m.user.Text()), OwnClaude: m.ownClaude.Value}
	if m.custom {
		img.Dockerfile = strings.TrimSpace(m.dockerfil.Text())
		img.Context = strings.TrimSpace(m.context.Text())
		img.Tag = strings.TrimSpace(m.tag.Text())
		for _, line := range strings.Split(m.args.Text(), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && k != "" {
				img.Args = append(img.Args, core.KeyValue{Key: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
			}
		}
		img.Fresh = sandbox.ParseFreshLines(m.fresh.Text(), m.was)
	}
	sb.Image = img
}

func (u *UI) imageSheet(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	m := &f.image
	if m.own[0].Clicked(gtx) {
		m.custom = false
	}
	if m.own[1].Clicked(gtx) {
		m.custom = true
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.radioButton(gtx, &m.own[0], "image:bento", "bento's image", bentoImageWords+" Built on this Mac the first time.", !m.custom)
		}),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.radioButton(gtx, &m.own[1], "image:dockerfile", "This space's own Dockerfile", "Built from the main checkout, never from an agent's worktree. bento asks before the first build and whenever the Dockerfile or its folder changes.", m.custom)
		}),
	}
	if m.custom {
		children = append(children, vspace(8),
			layout.Rigid(u.field("field:image-dockerfile", "Dockerfile, relative to the main checkout", &m.dockerfil, "acorn/docker/claude/Dockerfile", false)),
			vspace(6),
			layout.Rigid(u.field("field:image-context", "Build folder (empty: the Dockerfile's)", &m.context, "acorn/docker/claude", false)),
			vspace(6),
			layout.Rigid(u.field("field:image-tag", "Tag (empty: bento names it)", &m.tag, "acme/claude-code", false)),
			vspace(6),
			layout.Rigid(u.field("field:image-args", "Build arguments, KEY=value per line", &m.args, "CLAUDE_CODE_VERSION=2.1.277", false)),
			vspace(6),
			layout.Rigid(u.field("field:image-fresh", "Rebuild when this changes: ARG=command on your Mac, one per line", &m.fresh, "CLAUDE_CODE_VERSION=curl -fsS --max-time 5 https://registry.npmjs.org/@anthropic-ai/claude-code/latest | jq -r .version", false)),
		)
	}
	children = append(children, vspace(10),
		layout.Rigid(u.field("field:image-user", "Run as (empty: the image's USER; never root)", &m.user, "claude", false)),
		vspace(8),
		layout.Rigid(u.checkbox("checkbox:image-own-claude", &m.ownClaude, "Use the image's own agent instead of the version on your Mac")),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

type setupSheet struct {
	env      widget.Editor
	setup    widget.Editor
	mounts   widget.Editor
	svcName  widget.Editor
	svcCmd   widget.Editor
	svcURL   widget.Editor
	svcEnv   widget.Editor
	addSvc   widget.Clickable
	services []core.Service
	svcDrops []widget.Clickable
	svcRuns  []widget.Clickable
	svcLogs  []widget.Clickable
	approve  widget.Clickable
}

func (s *setupSheet) open(sb core.Sandbox) {
	*s = setupSheet{services: append([]core.Service(nil), sb.Services...)}
	for _, ed := range []*widget.Editor{&s.svcName, &s.svcCmd, &s.svcURL, &s.svcEnv} {
		ed.SingleLine = true
	}
	var env []string
	for _, e := range sb.Env {
		if e.FromMac {
			env = append(env, e.Name)
		} else {
			env = append(env, e.Name+"="+e.Value)
		}
	}
	s.env.SetText(strings.Join(env, "\n"))
	s.setup.SetText(strings.Join(sb.Setup, "\n"))
	var mounts []string
	for _, m := range sb.Mounts {
		line := m.Source
		if m.Target != "" && m.Target != m.Source {
			line += " " + m.Target
		}
		if m.ReadOnly {
			line += " ro"
		}
		mounts = append(mounts, line)
	}
	s.mounts.SetText(strings.Join(mounts, "\n"))
}

func (s *setupSheet) parse() (env []core.EnvVar, setup []string, mounts []core.SandboxMount) {
	for _, line := range strings.Split(s.env.Text(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			env = append(env, core.EnvVar{Name: strings.TrimSpace(k), Value: v})
		} else {
			env = append(env, core.EnvVar{Name: line, FromMac: true})
		}
	}
	for _, line := range strings.Split(s.setup.Text(), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			setup = append(setup, line)
		}
	}
	for _, line := range strings.Split(s.mounts.Text(), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		m := core.SandboxMount{Source: fields[0]}
		for _, x := range fields[1:] {
			if x == "ro" {
				m.ReadOnly = true
			} else {
				m.Target = x
			}
		}
		mounts = append(mounts, m)
	}
	return env, setup, mounts
}

func (s *setupSheet) apply(sb *core.Sandbox) {
	sb.Env, sb.Setup, sb.Mounts = s.parse()
	sb.Services = s.services
}

func (u *UI) setupSheet(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	s := &f.setup
	if s.addSvc.Clicked(gtx) {
		if name, cmd := strings.TrimSpace(s.svcName.Text()), strings.TrimSpace(s.svcCmd.Text()); name != "" && cmd != "" {
			svc := core.Service{Name: name, Command: cmd, Health: strings.TrimSpace(s.svcURL.Text())}
			for _, n := range strings.FieldsFunc(s.svcEnv.Text(), func(r rune) bool { return r == ',' || r == ' ' }) {
				svc.Secrets = append(svc.Secrets, n)
			}
			s.services = append(s.services, svc)
			for _, ed := range []*widget.Editor{&s.svcName, &s.svcCmd, &s.svcURL, &s.svcEnv} {
				ed.SetText("")
			}
		}
	}
	if len(s.svcDrops) < len(s.services) {
		s.svcDrops = make([]widget.Clickable, len(s.services)+4)
		s.svcRuns = make([]widget.Clickable, len(s.services)+4)
		s.svcLogs = make([]widget.Clickable, len(s.services)+4)
	}
	status := map[string]sandbox.ServiceStatus{}
	if u.sandbox != nil && f.spaceID != "" {
		for _, st := range u.sandbox.SandboxServices(f.spaceID) {
			status[st.Name] = st
		}
	}
	for i, svc := range s.services {
		if s.svcDrops[i].Clicked(gtx) {
			s.services = append(s.services[:i:i], s.services[i+1:]...)
			return layout.Dimensions{}
		}
		if s.svcRuns[i].Clicked(gtx) {
			u.sink.Push(core.RestartSandboxService{SpaceID: f.spaceID, Name: svc.Name})
		}
		if s.svcLogs[i].Clicked(gtx) && status[svc.Name].Log != "" && u.pulls != nil {
			u.pulls.OpenURL("file://" + status[svc.Name].Log)
		}
	}
	_, _, mounts := s.parse()
	var pending []string
	for _, m := range mounts {
		if !u.granted(f, core.GrantMount, sandbox.MountValue(m)) {
			pending = append(pending, "folder "+m.Source)
		}
	}
	for _, svc := range s.services {
		if !u.granted(f, core.GrantCommand, svc.Command) {
			pending = append(pending, "service "+svc.Name)
		}
	}
	if s.approve.Clicked(gtx) {
		for _, m := range mounts {
			f.grant(core.GrantMount, sandbox.MountValue(m))
		}
		for _, svc := range s.services {
			f.grant(core.GrantCommand, svc.Command)
		}
	}
	help := func(text string) layout.FlexChild {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 0
		return layout.Rigid(l.Layout)
	}
	children := []layout.FlexChild{
		layout.Rigid(u.field("field:setup-env", "Environment, NAME=value per line; a NAME alone passes your Mac's value through", &s.env, "COLORTERM=truecolor", false)),
		vspace(8),
		layout.Rigid(u.field("field:setup-commands", "Commands inside, before the agent, one per line", &s.setup, "gcloud auth activate-service-account --key-file=…", false)),
		vspace(8),
		layout.Rigid(u.field("field:setup-mounts", "Extra folders: the Mac's path, then a path inside and ro, per line", &s.mounts, "/Users/me/data /data ro", false)),
		help("Each extra folder is approved on this Mac: it is outside the worktree."),
		vspace(12),
		layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Services on your Mac").Layout),
		help("Started from the main checkout when their health URL doesn't answer, shared by the space's agents. Each command runs as you and is approved on this Mac for its exact text."),
		vspace(4),
	}
	for i, svc := range s.services {
		st, saved := status[svc.Name]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			row := []layout.FlexChild{
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, svc.Name).Layout),
				hspace(8),
				layout.Flexed(1, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, truncate(svc.Command, 54)+"  "+svc.Health).Layout),
			}
			if saved {
				text, col := serviceState(st)
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.area("service-state:"+svc.Name, u.label(theme.FontUI, theme.TextSizeSmall, col, text).Layout)(gtx)
				}), hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &s.svcRuns[i], "btn:service-restart:"+svc.Name, map[bool]string{true: "Restart", false: "Start"}[st.Running])
				}))
				if st.Log != "" {
					row = append(row, hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &s.svcLogs[i], "btn:service-log:"+svc.Name, "Log")
					}))
				}
				row = append(row, hspace(8))
			}
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &s.svcDrops[i], "btn:service-remove:"+svc.Name, "Remove")
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, row...)
		}), vspace(3))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = gtx.Dp(140)
						return u.field("field:service-name", "", &s.svcName, "name", false)(gtx)
					}),
					hspace(6),
					layout.Flexed(1, u.field("field:service-command", "", &s.svcCmd, "go run acorn/scripts/clipboard-relay/main.go", false)),
				)
			}),
			vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Flexed(1, u.field("field:service-health", "", &s.svcURL, "http://localhost:19283/targets", false)),
					hspace(6),
					layout.Flexed(1, u.field("field:service-secrets", "", &s.svcEnv, "secrets it gets: MAILERLITE_API_KEY, …", false)),
					hspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &s.addSvc, "btn:service-add", "Add", false)
					}),
				)
			}),
		)
	}))
	if len(pending) > 0 {
		children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), "Not approved yet: "+strings.Join(pending, ", ")).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &s.approve, "btn:setup-approve", "Approve on this Mac")
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func serviceState(st sandbox.ServiceStatus) (string, color.NRGBA) {
	switch {
	case st.Started.IsZero():
		return "not started by bento", theme.TextDim
	case st.Running && st.Up:
		return "running", sbGreen()
	case st.Running:
		return "started, not answering", sbAmber()
	}
	return fmt.Sprintf("stopped (exit code %d)", st.Code), sbRed()
}
