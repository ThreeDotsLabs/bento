package settingsview

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type setupSheet struct {
	env       widget.Editor
	setup     widget.Editor
	folders   []*folderRow
	mounts    widget.Editor
	mountsWas string
	asText    bool
	textBtn   widget.Clickable
	addFolder widget.Clickable

	svcName  widget.Editor
	svcCmd   widget.Editor
	svcURL   widget.Editor
	svcEnv   widget.Editor
	addSvc   widget.Clickable
	newSvc   widget.Clickable
	adding   bool
	services []core.Service
	svcDrops []widget.Clickable
	svcRuns  []widget.Clickable
	svcLogs  []widget.Clickable
	approve  widget.Clickable
}

type folderRow struct {
	id       string
	src, dst widget.Editor
	readOnly bool
	drop     widget.Clickable
}

func (s *setupSheet) folderRowOf(m core.SandboxMount) *folderRow {
	r := &folderRow{readOnly: m.ReadOnly}
	for n := len(s.folders); ; n++ {
		r.id = fmt.Sprint(n)
		if !slices.ContainsFunc(s.folders, func(o *folderRow) bool { return o.id == r.id }) {
			break
		}
	}
	r.src.SingleLine, r.dst.SingleLine = true, true
	r.src.SetText(m.Source)
	if m.Target != m.Source {
		r.dst.SetText(m.Target)
	}
	return r
}

func (r *folderRow) mount() (core.SandboxMount, bool) {
	m := core.SandboxMount{Source: strings.TrimSpace(r.src.Text()), Target: strings.TrimSpace(r.dst.Text()), ReadOnly: r.readOnly}
	return m, m.Source != ""
}

func (s *setupSheet) open(sb core.Sandbox) {
	asText := s.asText
	*s = setupSheet{services: append([]core.Service(nil), sb.Services...), asText: asText}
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
	for _, m := range sb.Mounts {
		s.folders = append(s.folders, s.folderRowOf(m))
	}
	s.sayFolders()
}

func (s *setupSheet) sayFolders() {
	text := mountsText(s.rowMounts())
	if text != s.mountsWas {
		s.mounts.SetText(text)
		s.mountsWas = text
	}
}

func (s *setupSheet) rowMounts() []core.SandboxMount {
	var out []core.SandboxMount
	for _, r := range s.folders {
		if m, ok := r.mount(); ok {
			out = append(out, m)
		}
	}
	return out
}

func (s *setupSheet) syncFolders() {
	if text := s.mounts.Text(); text != s.mountsWas {
		s.folders = nil
		for _, m := range parseMounts(text) {
			s.folders = append(s.folders, s.folderRowOf(m))
		}
		s.mountsWas = text
		return
	}
	s.sayFolders()
}

func mountsText(ms []core.SandboxMount) string {
	quoted := func(p string) string {
		if strings.ContainsAny(p, " \t") || p == "ro" {
			return `"` + p + `"`
		}
		return p
	}
	lines := make([]string, 0, len(ms))
	for _, m := range ms {
		line := quoted(m.Source)
		if m.Target != "" && m.Target != m.Source {
			line += " " + quoted(m.Target)
		}
		if m.ReadOnly {
			line += " ro"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func parseMounts(text string) []core.SandboxMount {
	var out []core.SandboxMount
	for _, line := range strings.Split(text, "\n") {
		words := mountWords(line)
		if len(words) == 0 {
			continue
		}
		m := core.SandboxMount{Source: words[0].text}
		for _, w := range words[1:] {
			if w.text == "ro" && !w.quoted {
				m.ReadOnly = true
			} else {
				m.Target = w.text
			}
		}
		out = append(out, m)
	}
	return out
}

type mountWord struct {
	text   string
	quoted bool
}

func mountWords(line string) []mountWord {
	var out []mountWord
	for {
		line = strings.TrimLeft(line, " \t\r")
		if line == "" {
			return out
		}
		if rest, ok := strings.CutPrefix(line, `"`); ok {
			word, after, _ := strings.Cut(rest, `"`)
			if word != "" {
				out = append(out, mountWord{word, true})
			}
			line = after
			continue
		}
		end := strings.IndexAny(line, " \t\r")
		if end < 0 {
			end = len(line)
		}
		out = append(out, mountWord{line[:end], false})
		line = line[end:]
	}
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
	for _, m := range s.rowMounts() {
		if m.Problem() == "" {
			mounts = append(mounts, m)
		}
	}
	return env, setup, mounts
}

func (s *setupSheet) apply(sb *core.Sandbox) {
	sb.Env, sb.Setup, sb.Mounts = s.parse()
	sb.Services = s.services
}

func (u *SettingsView) setupSheet(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	s := &f.setup
	status, dropped := u.setupInput(gtx, f)
	if dropped {
		return layout.Dimensions{}
	}
	s.syncFolders()
	rows := []layout.Widget{
		u.linesRow("setup-env", "Variables", "field:setup-env", &s.env, "COLORTERM=truecolor", "One a line, NAME=value. A NAME alone passes your Mac's value through."),
		u.linesRow("setup-commands", "Commands before the agent", "field:setup-commands", &s.setup, "gcloud auth activate-service-account --key-file=…", "One a line. They run inside the sandbox at each start."),
	}
	rows = append(rows, u.extraFolderRows(f)...)
	rows = append(rows, u.serviceRows(f, status)...)
	if pending := u.setupPending(f); len(pending) > 0 {
		rows = append(rows, inGroupRow(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("setup-pending", u.NoteColour("Not allowed yet: "+joinAnd(pending)+".", uiview.SbAmber()))),
				kit.Hspace(12),
				layout.Rigid(u.smallButton(&s.approve, "btn:setup-approve", "Allow on This Mac…")),
			)
		}))
	}
	return unfoldedRows(gtx, rows)
}

func (u *SettingsView) setupInput(gtx layout.Context, f *SandboxForm) (status map[string]sandbox.ServiceStatus, dropped bool) {
	s := &f.setup
	if s.textBtn.Clicked(gtx) {
		s.asText = !s.asText
	}
	if s.addFolder.Clicked(gtx) {
		s.folders = append(s.folders, s.folderRowOf(core.SandboxMount{ReadOnly: true}))
	}
	for i, r := range s.folders {
		if r.drop.Clicked(gtx) {
			s.folders = slices.Delete(s.folders, i, i+1)
			break
		}
	}
	if s.newSvc.Clicked(gtx) {
		s.adding = !s.adding
	}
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
			s.adding = false
		}
	}
	if len(s.svcDrops) < len(s.services) {
		s.svcDrops = make([]widget.Clickable, len(s.services)+4)
		s.svcRuns = make([]widget.Clickable, len(s.services)+4)
		s.svcLogs = make([]widget.Clickable, len(s.services)+4)
	}
	status = map[string]sandbox.ServiceStatus{}
	if u.Sandbox() != nil && f.spaceID != "" {
		for _, st := range u.Sandbox().SandboxServices(f.spaceID) {
			status[st.Name] = st
		}
	}
	for i, svc := range s.services {
		if s.svcDrops[i].Clicked(gtx) {
			s.services = append(s.services[:i:i], s.services[i+1:]...)
			return status, true
		}
		if s.svcRuns[i].Clicked(gtx) {
			u.Sink().Push(core.RestartSandboxService{SpaceID: f.spaceID, Name: svc.Name})
		}
		if s.svcLogs[i].Clicked(gtx) && status[svc.Name].Log != "" && u.Pulls() != nil {
			u.Pulls().OpenURL("file://" + status[svc.Name].Log)
		}
	}
	if s.approve.Clicked(gtx) {
		_, _, mounts := s.parse()
		f.Confirm = u.setupConfirm(f, mounts, s.services)
	}
	return status, false
}

func (u *SettingsView) setupPending(f *SandboxForm) []string {
	_, _, mounts := f.setup.parse()
	var out []string
	for _, m := range mounts {
		if !u.granted(f, core.GrantMount, sandbox.MountValue(m)) {
			out = append(out, "folder "+m.Source)
		}
	}
	for _, svc := range f.setup.services {
		if !u.granted(f, core.GrantCommand, svc.Command) {
			out = append(out, "service "+svc.Name)
		}
	}
	return out
}

func (u *SettingsView) linesRow(id, label, field string, ed *widget.Editor, hint, line string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.LookRowView(gtx, LookRow{ID: id, Label: label, Control: u.Field(field, "", ed, hint, false), Line: line})
	}
}

func (u *SettingsView) listHead(id, title, line string, add layout.Widget) layout.Widget {
	return inGroupRow(u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, title).Layout),
					layout.Rigid(u.NoteColour(line, theme.TextDim)),
				)
			}),
			kit.Hspace(12),
			layout.Rigid(add),
		)
	}))
}

const folderModeW unit.Dp = 150

func (u *SettingsView) extraFolderRows(f *SandboxForm) []layout.Widget {
	s := &f.setup
	line := "Folders of your Mac outside the worktree. You allow each on this Mac."
	if len(s.folders) > 0 {
		line += " ~ is the home on each side."
	}
	out := []layout.Widget{u.listHead("setup-folders", "Folders", line, u.smallButton(&s.addFolder, "btn:setup-add-folder", "Add a Folder…"))}
	if f.Sb.Type == core.SandboxMac {
		out = append(out, inGroupRow(u.Area("setup-mounts-mac", u.NoteColour(MacMountAtWhy, theme.TextDim))))
	}
	for _, r := range s.folders {
		out = append(out, inGroupRow(func(gtx layout.Context) layout.Dimensions { return u.folderRowView(gtx, f, r) }))
	}
	words := "Edit as Text"
	if s.asText {
		words = "Hide the Text"
	}
	out = append(out, inGroupRow(func(gtx layout.Context) layout.Dimensions {
		fold := func(gtx layout.Context) layout.Dimensions {
			return u.LinkWith(gtx, &s.textBtn, "btn:setup-mounts-text", words, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
		}
		if !s.asText {
			return fold(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(fold),
			kit.Vspace(6),
			layout.Rigid(u.PathFieldLabelled("field:setup-mounts", "One folder a line: the Mac's path, then a path inside and ro. A path with a space goes in quotes.", &s.mounts, "~/data /data ro", extraFolderOpts)),
		)
	}))
	return out
}

func (u *SettingsView) folderRowView(gtx layout.Context, f *SandboxForm, r *folderRow) layout.Dimensions {
	id := "setup-folder:" + r.id
	mode, state := "Read and write", "write"
	if r.readOnly {
		mode, state = "Read only", "read"
	}
	hint, holds := "the same path inside", kit.FieldCodeAsked
	if src := strings.TrimSpace(r.src.Text()); src != "" {
		hint, holds = src, kit.FieldCode
	}
	problem := ""
	if m, ok := r.mount(); ok && m.Problem() != "" {
		problem = "Not saved, no sandbox can mount it: " + m.Problem() + "."
	}
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(3, u.PathRowField("field:"+id+":mac", &r.src, "~/data", uiview.PathOpts{Kind: filepick.Folder, Title: "A folder agents reach", Button: "Add Folder", Row: true})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, arrowIcon(u.Icons().Collapsed), 12, theme.TextDim)
				})
			}),
			layout.Flexed(2, func(gtx layout.Context) layout.Dimensions {
				if f.Sb.Type == core.SandboxMac {
					gtx = gtx.Disabled()
				}
				return u.RowField("field:"+id+":inside", &r.dst, hint, holds)(gtx)
			}),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.popUpAt(gtx, id+":mode", mode, state, folderModeW, func() []menus.MenuItem {
					return []menus.MenuItem{
						{Id: id + ":read", Label: "Read only", Radio: true, Ticked: r.readOnly, Action: func() { r.readOnly = true }},
						{Id: id + ":write", Label: "Read and write", Line: "Agents change the files on your Mac.", Radio: true, Ticked: !r.readOnly, Action: func() { r.readOnly = false }},
					}
				})
			}),
			kit.Hspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.winTip(gtx, "tip:"+id+":remove", "Remove this folder", func(gtx layout.Context) layout.Dimensions {
					return u.IconButton(gtx, &r.drop, "btn:"+id+":remove", u.Icons().Close, false, 20)
				})
			}),
		)
	}
	if problem == "" {
		return u.Area(id, line)(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Area(id, line)),
		kit.Vspace(4),
		layout.Rigid(u.Area("settings-problem:"+id, u.NoteColour(problem, theme.Danger))),
	)
}

func (u *SettingsView) serviceRows(f *SandboxForm, status map[string]sandbox.ServiceStatus) []layout.Widget {
	s := &f.setup
	add := "Add a Service…"
	if s.adding {
		add = "Cancel"
	}
	out := []layout.Widget{u.listHead("setup-services", "Services on your Mac", "bento starts one from the main checkout when its address doesn't answer, for every agent of the space. Its command runs as you, and you allow its exact text on this Mac.",
		u.smallButton(&s.newSvc, "btn:setup-add-service", add))}
	for i, svc := range s.services {
		st, saved := status[svc.Name]
		out = append(out, func(gtx layout.Context) layout.Dimensions { return u.serviceRow(gtx, s, i, svc, st, saved) })
	}
	if !s.adding {
		return out
	}
	field := func(id, label, line, field string, ed *widget.Editor, hint string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, LookRow{ID: id, Label: label, Line: line, Control: u.RowField(field, ed, hint, kit.FieldCode)})
		}
	}
	return append(out,
		field("service-new-name", "Name", "", "field:service-name", &s.svcName, "relay"),
		field("service-new-command", "Command", "", "field:service-command", &s.svcCmd, "go run acorn/scripts/clipboard-relay/main.go"),
		field("service-new-health", "Address that answers", "Optional. bento starts the command only when it doesn't answer.", "field:service-health", &s.svcURL, "http://localhost:19283/targets"),
		func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, LookRow{ID: "service-new-secrets", Label: "Secrets it gets", Line: "Optional. The space's secrets by name, with commas between.",
				Control: func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.RowField("field:service-secrets", &s.svcEnv, "MAILERLITE_API_KEY", kit.FieldCode)),
						kit.Hspace(8),
						layout.Rigid(u.smallButton(&s.addSvc, "btn:service-add", "Add")),
					)
				}})
		},
	)
}

func (u *SettingsView) serviceRow(gtx layout.Context, s *setupSheet, i int, svc core.Service, st sandbox.ServiceStatus, saved bool) layout.Dimensions {
	t := Thing{ID: "service:" + svc.Name, Name: svc.Name, Beside: svc.Command, BesideMono: true}
	var line []string
	if svc.Health != "" {
		line = append(line, "Answers at "+svc.Health+".")
	}
	if len(svc.Secrets) > 0 {
		line = append(line, "Gets "+joinAnd(svc.Secrets)+".")
	}
	t.Line = strings.Join(line, " ")
	var acts []layout.Widget
	if saved {
		text, ink := serviceState(st)
		t.StateW = func(gtx layout.Context) layout.Dimensions {
			return u.StateWords(gtx, "service-state:"+svc.Name, uiview.UpperFirst(text), "", ink)
		}
		acts = append(acts, u.smallButton(&s.svcRuns[i], "btn:service-restart:"+svc.Name, map[bool]string{true: "Restart", false: "Start"}[st.Running]))
		if st.Log != "" {
			acts = append(acts, u.smallButton(&s.svcLogs[i], "btn:service-log:"+svc.Name, "Log"))
		}
	}
	t.Actions = Actions(append(acts, u.smallButton(&s.svcDrops[i], "btn:service-remove:"+svc.Name, "Remove"))...)
	return u.ThingView(gtx, t)
}

func serviceState(st sandbox.ServiceStatus) (string, color.NRGBA) {
	switch {
	case st.Started.IsZero():
		return "not started by bento", theme.TextDim
	case st.Running && st.Up:
		return "running", theme.TextDim
	case st.Running:
		return "started, not answering", uiview.SbAmber()
	}
	if st.NoCode {
		return "stopped", SbRed()
	}
	return fmt.Sprintf("stopped (exit code %d)", st.Code), SbRed()
}

func arrowIcon(or *widget.Icon) *widget.Icon {
	if kit.NamedIcon != nil {
		if ic := kit.NamedIcon("arrow-right"); ic != nil {
			return ic
		}
	}
	return or
}
