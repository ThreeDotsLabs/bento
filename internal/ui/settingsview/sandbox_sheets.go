package settingsview

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	case slices.ContainsFunc(sec.Sources, func(src core.SecretSource) bool {
		return src.Kind == core.SourceFile && !strings.HasPrefix(src.Value, "/") && !strings.HasPrefix(src.Value, "~/")
	}):
		s.err = "A file on your Mac starts with / or ~/."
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

func (u *SettingsView) approvedCommands(f *SandboxForm, sec core.Secret) map[string]bool {
	out := map[string]bool{}
	for _, src := range sec.Sources {
		if src.Kind == core.SourceCommand && u.granted(f, core.GrantCommand, src.Value) {
			out[src.Value] = true
		}
	}
	return out
}

func (u *SettingsView) secretsSheet(gtx layout.Context, f *SandboxForm) layout.Dimensions {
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
		if s.tests[i].Clicked(gtx) && u.Sandbox() != nil {
			u.Sandbox().TestSecret(f.spaceID, s.list[i], u.approvedCommands(f, s.list[i]))
		}
		if s.drops[i].Clicked(gtx) {
			s.list = append(s.list[:i:i], s.list[i+1:]...)
			return layout.Dimensions{}
		}
	}
	if s.testAll.Clicked(gtx) && u.Sandbox() != nil {
		for _, sec := range s.list {
			u.Sandbox().TestSecret(f.spaceID, sec, u.approvedCommands(f, sec))
		}
	}
	scope := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Applied once for this space across all agent tabs and worktrees. Values are never shown, stored, or logged; bento resolves them once per run.")
	scope.MaxLines = 0
	children := []layout.FlexChild{layout.Rigid(scope.Layout), kit.Vspace(10)}
	hasSignIn := false
	for _, group := range []core.SecretGroup{core.SecretSignIn, core.SecretProject} {
		title := "The agent's sign-in"
		if group == core.SecretProject {
			title = "The project's secrets"
		}
		children = append(children, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout), kit.Vspace(4))
		n := 0
		for i, sec := range s.list {
			if sec.Group != group {
				continue
			}
			n++
			if group == core.SecretSignIn {
				hasSignIn = true
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.secretRow(gtx, f, i, sec) }), kit.Vspace(4))
		}
		if n == 0 && group == core.SecretSignIn {
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "None here. "+u.signInWords(f.spaceID)).Layout), kit.Vspace(4))
		}
		children = append(children, kit.Vspace(8))
	}
	_ = hasSignIn
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &s.add, "btn:secret-add", "+ Add a secret…")
			}),
			kit.Hspace(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(s.list) == 0 {
					return layout.Dimensions{}
				}
				return u.Link(gtx, &s.testAll, "btn:secret-test-all", "Test all")
			}),
		)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) secretRow(gtx layout.Context, f *SandboxForm, i int, sec core.Secret) layout.Dimensions {
	s := &f.secrets
	from := "no source"
	if len(sec.Sources) > 0 {
		from = sourceSummary(sec.Sources[0])
		if len(sec.Sources) > 1 {
			from += fmt.Sprintf(", then %d more", len(sec.Sources)-1)
		}
	}
	var st sandbox.SecretStatus
	if u.Sandbox() != nil && f.spaceID != "" {
		st = u.Sandbox().SecretStatus(f.spaceID, sec.Name)
	}
	status, colour := "Not tested", theme.TextDim
	switch {
	case st.Testing:
		status, colour = "Resolving…", theme.TextDim
	case st.Resolved:
		status, colour = "Resolved · "+resolvedAgo(st.At), uiview.SbGreen()
	case st.Err != "":
		status, colour = "Not resolved", uiview.SbAmber()
	}
	return u.Area("secret:"+sec.Name, func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, sec.Name).Layout),
					kit.Hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						who := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, from+" · "+deliveryName(sec))
						if !readableByOthers(f.Sb.Type, sec) {
							return who.Layout(gtx)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(who.Layout),
							layout.Rigid(u.Area("secret-readable:"+sec.Name, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · your other programs can read it").Layout)),
						)
					}),
					kit.Hspace(8),
					layout.Rigid(u.Area("secret-status:"+sec.Name, u.Label(theme.FontUI, theme.TextSizeSmall, colour, status).Layout)),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &s.tests[i], "secret-test:"+sec.Name, "Test")
					}),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &s.edits[i], "btn:secret-edit:"+sec.Name, "Edit")
					}),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &s.drops[i], "btn:secret-remove:"+sec.Name, "Remove")
					}),
				)
			}),
		}
		if st.Err != "" && !st.Resolved {
			rows = append(rows, kit.Vspace(4), layout.Rigid(u.SaidTerm("secret-said:"+sec.Name, st.Err, 1)))
		}
		if w := githubTokenWarning(sec); w != "" {
			rows = append(rows, layout.Rigid(u.Area("secret-writes:"+sec.Name, u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), w).Layout)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})(gtx)
}

func githubTokenWarning(sec core.Secret) string {
	if !sec.InSandbox() || sec.Name != "GH_TOKEN" && sec.Name != "GITHUB_TOKEN" {
		return ""
	}
	return sec.Name + " lets agents comment, push and merge as you without asking"
}

func sourceSummary(src core.SecretSource) string {
	switch src.Kind {
	case core.SourceCommand:
		return "runs " + uiview.Truncate(uiview.FirstLineOf(src.Value), 40)
	case core.SourceEnv:
		return "$" + src.Value + " on your Mac"
	case core.SourceKeychain:
		return "Keychain item " + src.Value
	}
	return "file " + src.Value
}

const MacBuiltInsideWhy = "Not available · " + sandbox.MacNoBuiltInside + "."

const MacMountAtWhy = "A path inside is for Docker and a Private VM only: " + sandbox.MacNoMountPoints + ", so an agent there finds each folder at its path on your Mac."

const MacSecretPathWhy = "In Docker and a Private VM only: " + sandbox.MacNoSecretPaths + ", so it writes the file in a folder of bento's for the space, and the variable holds where."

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

func (u *SettingsView) secretEditor(gtx layout.Context, f *SandboxForm) layout.Dimensions {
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
				name := kit.CmpOr(strings.TrimSpace(s.name.Text()), "a secret")
				f.Confirm = runsConfirm("sandbox-runs:secret", u.spaceWords(f)+"'s command for "+name+" wants to run on your Mac, as you, outside the sandbox", []confirmRow{
					{kind: "Runs", value: v, mono: true},
					{kind: "From", value: "Sandbox › Secrets › " + name},
					{kind: "For", value: name + "'s value, when agents of " + u.spaceWords(f) + " start: from the main checkout"},
					{kind: "Until", value: u.runsUntil(f)},
				}, func(f *SandboxForm) { f.grant(core.GrantCommand, v) })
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
	if s.test.Clicked(gtx) && u.Sandbox() != nil && f.spaceID != "" {
		sec := s.editorSecret()
		u.Sandbox().TestSecret(f.spaceID, sec, u.approvedCommands(f, sec))
	}
	if s.done.Clicked(gtx) && s.commit() {
		return layout.Dimensions{}
	}
	u.Choices(gtx, []*widget.Clickable{&s.group[0], &s.group[1]}, kit.ChosenOf(s.grp == core.SecretSignIn, s.grp == core.SecretProject), kit.ArrowChooses)
	u.Choices(gtx, []*widget.Clickable{&s.delivery[0], &s.delivery[1], &s.delivery[2], &s.delivery[3], &s.delivery[4]},
		kit.ChosenOf(s.deliver == core.DeliverAgent, s.deliver == core.DeliverAll, s.deliver == core.DeliverFile, s.deliver == core.DeliverServices, s.deliver == core.DeliverTools), kit.ArrowChooses)
	u.Choices(gtx, []*widget.Clickable{&s.failure[0], &s.failure[1]}, kit.ChosenOf(!s.required, s.required), kit.ArrowChooses)
	radio := func(c *widget.Clickable, id, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.RadioButton(gtx, c, id, label, "", on)
			})
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(u.Field("field:secret-name", "Variable", &s.name, "CLAUDE_CODE_OAUTH_TOKEN", false)),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				radio(&s.group[0], "secret-group:signin", "The agent's sign-in", s.grp == core.SecretSignIn),
				radio(&s.group[1], "secret-group:project", "The project's secrets", s.grp == core.SecretProject),
			)
		}),
		kit.Vspace(10),
		layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Where the value comes from, in order").Layout),
		kit.Vspace(4),
	}
	for i := range s.srcKinds {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sourceRow(gtx, f, i) }), kit.Vspace(6))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Link(gtx, &s.fallback, "btn:secret-fallback", "+ Add a fallback")
		}),
		kit.Vspace(10),
		layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Who gets it").Layout),
		kit.Vspace(4),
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
	if f.Sb.Type == core.SandboxMac {
		children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "In the Mac sandbox, environment variables are readable by your other programs (including agents in other spaces), while secret files are isolated from other spaces' sandboxes.")
			l.MaxLines = 0
			return u.Area("secret-delivery-mac", l.Layout)(gtx)
		}))
	}
	if s.deliver == core.DeliverFile {
		children = append(children, kit.Vspace(6), layout.Rigid(u.Field("field:secret-path", "Path inside the sandbox", &s.path, "/home/claude/.config/gcp-sa-key.json", false)))
		if f.Sb.Type == core.SandboxMac {
			children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, MacSecretPathWhy)
				l.MaxLines = 0
				return u.Area("secret-path-mac", l.Layout)(gtx)
			}))
		}
	}
	children = append(children,
		kit.Vspace(10),
		layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "When it can't be resolved").Layout),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				radio(&s.failure[0], "secret-failure:start", "Start anyway, badge on the tab", !s.required),
				radio(&s.failure[1], "secret-failure:stop", "Don't start", s.required),
			)
		}),
		kit.Vspace(10),
		layout.Rigid(u.Field("field:secret-setup", "Then run inside, before the agent (optional)", &s.setup, "gcloud auth activate-service-account --key-file=$GOOGLE_APPLICATION_CREDENTIALS", false)),
	)
	if s.err != "" {
		children = append(children, kit.Vspace(8), layout.Rigid(u.Area("secret-problem", u.Label(theme.FontUI, theme.TextSizeSmall, SbRed(), s.err).Layout)))
	}
	if u.Sandbox() != nil && f.spaceID != "" {
		st := u.Sandbox().SecretStatus(f.spaceID, strings.TrimSpace(s.name.Text()))
		line, c := "", theme.TextDim
		switch {
		case st.Testing:
			line = "Resolving…"
		case st.Resolved:
			line, c = "Last test: resolved from "+st.From+", "+resolvedAgo(st.At), uiview.SbGreen()
		case st.Err != "":
			line, c = "Last test: "+st.Err, uiview.SbAmber()
		}
		if line != "" {
			children = append(children, kit.Vspace(8), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, line).Layout))
		}
	}
	children = append(children, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if f.spaceID == "" {
					return layout.Dimensions{}
				}
				return u.Button(gtx, &s.test, "btn:secret-test", "Test", false)
			}),
			kit.Hspace(10),
			layout.Flexed(1, u.Area("sheet:keys", u.FootRoom("secret"))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.cancel, "btn:secret-cancel", "Cancel", false)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &s.done, "btn:secret-done", "Done", true)
			}),
		)
	}))
	return kit.LabelledBox("dialog:secret", func(gtx layout.Context) layout.Dimensions {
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

func (u *SettingsView) sourceRow(gtx layout.Context, f *SandboxForm, i int) layout.Dimensions {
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
				return u.Chip(gtx, &s.kinds[i][k], fmt.Sprintf("secret-source-kind:%d:%s", i, sk), sourceKindName(sk), kind == sk)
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
					return u.Link(gtx, &s.srcDrops[i], fmt.Sprintf("btn:secret-source-remove:%d", i), "Remove")
				}),
			)...)
		}),
		kit.Vspace(4),
		layout.Rigid(u.Field(fmt.Sprintf("field:secret-source:%d", i), "", &s.values[i], hint, false)),
	}
	if kind == core.SourceCommand {
		v := strings.TrimSpace(s.values[i].Text())
		rows = append(rows, kit.Vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v == "" {
				return layout.Dimensions{}
			}
			if u.granted(f, core.GrantCommand, v) {
				return u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbGreen(), "Approved on this Mac, for exactly this text.").Layout(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), "Runs on your Mac as you, from the main checkout, when agents start.").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &s.approves[i], fmt.Sprintf("btn:secret-approve:%d", i), "Allow on This Mac…")
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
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

func (u *SettingsView) imageSheet(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	m := &f.image
	if m.own[0].Clicked(gtx) {
		m.custom = false
	}
	if m.own[1].Clicked(gtx) {
		m.custom = true
	}
	u.Choices(gtx, []*widget.Clickable{&m.own[0], &m.own[1]}, kit.ChosenOf(!m.custom, m.custom), kit.ArrowChooses)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.RadioButton(gtx, &m.own[0], "image:bento", "bento's image", BentoImageWords+" Built on this Mac the first time.", !m.custom)
		}),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.RadioButton(gtx, &m.own[1], "image:dockerfile", "This space's own Dockerfile", "Built from the main checkout, never a worktree. bento asks before the first build and whenever the Dockerfile or its folder changes.", m.custom)
		}),
	}
	if m.custom {
		children = append(children, kit.Vspace(8),
			layout.Rigid(u.Field("field:image-dockerfile", "Dockerfile, relative to the main checkout", &m.dockerfil, "acorn/docker/claude/Dockerfile", false)),
			kit.Vspace(6),
			layout.Rigid(u.Field("field:image-context", "Build folder (empty: the Dockerfile's)", &m.context, "acorn/docker/claude", false)),
			kit.Vspace(6),
			layout.Rigid(u.Field("field:image-tag", "Tag (empty: bento names it)", &m.tag, "acme/claude-code", false)),
			kit.Vspace(6),
			layout.Rigid(u.Field("field:image-args", "Build arguments, KEY=value per line", &m.args, "CLAUDE_CODE_VERSION=2.1.277", false)),
			kit.Vspace(6),
			layout.Rigid(u.Field("field:image-fresh", "Rebuild when this changes: ARG=command on your Mac, one per line", &m.fresh, "CLAUDE_CODE_VERSION=curl -fsS --max-time 5 https://registry.npmjs.org/@anthropic-ai/claude-code/latest | jq -r .version", false)),
		)
	}
	children = append(children, kit.Vspace(10),
		layout.Rigid(u.Field("field:image-user", "Run as (empty: the image's USER; never root)", &m.user, "claude", false)),
		kit.Vspace(8),
		layout.Rigid(u.Checkbox("checkbox:image-own-claude", &m.ownClaude, "Use the image's own agent instead of the version on your Mac")),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

var extraFolderOpts = uiview.PathOpts{Kind: filepick.Folder, Lines: true, Title: "A folder agents reach, read-only", Button: "Add Folder", Take: AddExtraFolder}

func AddExtraFolder(text, picked string) string {
	line := mountsText([]core.SandboxMount{{Source: picked, Target: picked, ReadOnly: true}})
	if !strings.ContainsAny(picked, " \t") {
		line = picked + " " + picked + " ro"
	}
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return line
	}
	return text + "\n" + line
}
