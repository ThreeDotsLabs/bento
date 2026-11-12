package ui

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type sandboxConfirm struct {
	id       string
	title    string
	message  string
	gives    string
	accept   string
	ticked   widget.Bool
	button   string
	grant    core.GrantKind
	value    string
	apply    func(f *sandboxForm)
	ok, back widget.Clickable
}

const bentoImageWords = "Debian 13 slim with git, curl, gcc, make, ripgrep, jq and sudo (the Root (sudo) row allows it); languages are the space's tools, on Image and tools."

func socketConfirm() *sandboxConfirm {
	return &sandboxConfirm{
		id:    "sandbox-socket",
		title: "Give these agents your Docker?",
		message: "The Docker socket controls your Docker engine, and your engine can mount any folder on your Mac. " +
			"An agent with the socket can read and change your files, your keys and other repositories: " +
			"for everything it touches, it is the same as running with no sandbox.",
		gives:  "What you get: your engine's socket inside. bento's image has no docker command: docker, compose and tests that start containers need an image with it (Use a Dockerfile… on Image and tools). The tab shows an amber \"Docker · socket\" badge.",
		accept: "I understand: these agents can reach my files",
		button: "Give the socket",
		grant:  core.GrantSocket, value: "socket",
		apply: func(f *sandboxForm) { f.sb.Docker = core.DockerSocket },
	}
}

func hostConfirm() *sandboxConfirm {
	return &sandboxConfirm{
		id:    "sandbox-host",
		title: "Use the host network?",
		message: "The agent shares your Docker engine's own network: it reaches your Mac's localhost services and your local network " +
			"directly, and servers it starts on 0.0.0.0 are visible on your network. Two agents can't use the same port.",
		gives:  "What you get: code that says localhost works as on your Mac, as most test suites expect.",
		button: "Use the host network",
		grant:  core.GrantHostNetwork, value: "host",
		apply: func(f *sandboxForm) { f.sb.Network = core.NetHost },
	}
}

func toolsAllConfirm() *sandboxConfirm {
	return &sandboxConfirm{
		id:    "sandbox-tools",
		title: "Let these agents reach every space?",
		message: "bento's tools will read every space's agents, worktrees and pull requests, and stage prompts to agents in other spaces " +
			"(never to one that runs less sandboxed).",
		button: "Allow every space",
		grant:  core.GrantToolsAll, value: "all",
		apply: func(f *sandboxForm) { f.sb.Tools = core.ToolsAll },
	}
}

func worktreesConfirm(mode core.WorktreesMode) *sandboxConfirm {
	c := &sandboxConfirm{
		id:    "sandbox-worktrees-ask",
		title: "Let these agents read the other worktrees?",
		message: "An agent will read every worktree of this repository, the main checkout too, as they are on your Mac: " +
			"uncommitted work included, and whatever untracked files lie in them.",
		gives:  "What you get: an agent can compare its work with another worktree's, or read what another agent is doing.",
		button: "Let them read",
		grant:  core.GrantWorktrees, value: string(mode),
		apply: func(f *sandboxForm) { f.sb.Worktrees = mode },
	}
	if mode == core.WorktreesWrite {
		c.title = "Let these agents change the other worktrees?"
		c.message = "An agent will read and change files in every worktree of this repository, the main checkout too. " +
			"Two agents can then write the same file, and nothing stops the second one. " +
			"Each worktree's .git pointer, the hooks and .bento stay read-only."
		c.gives = "What you get: one agent can work across worktrees. It still commits only in its own."
		c.button = "Let them write"
	}
	return c
}

func (u *UI) planNotes(d *dialogState) []string {
	f := &d.sandbox
	if f.sb.Git == core.GitCommit && f.sb.Type.Containers() {
		return []string{"Commit works in worktrees only: in the main checkout, git stays read-only."}
	}
	return nil
}

func (u *UI) pickedTabsLine(spaceID core.ID) string {
	sp, ok := u.state.Space(spaceID)
	if !ok {
		return ""
	}
	byType := map[core.SandboxType]int{}
	n := 0
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if sandbox.PickedByPane(sp, p) {
					byType[*p.SandboxPick]++
					n++
				}
			}
		}
	}
	if n == 0 {
		return ""
	}
	var where []string
	for _, t := range core.SandboxTypes {
		if c := byType[t]; c > 0 {
			where = append(where, fmt.Sprintf("%d in %s", c, t.Name()))
		}
	}
	if n == 1 {
		return fmt.Sprintf("1 tab runs in a sandbox of its own: %s. It keeps it until it is closed.", strings.Join(where, ", "))
	}
	return fmt.Sprintf("%d tabs run in sandboxes of their own: %s. They keep them until they are closed.", n, strings.Join(where, ", "))
}

func (u *UI) optionCell(f *sandboxForm, o sandbox.Option) sandbox.Cell {
	cell := sandbox.Availability(f.sb.Type, o)
	if o != sandbox.OptGPU || !f.sb.Type.Containers() || f.sb.GPU() {
		return cell
	}
	if r := u.sandboxGPU(f.sb.Type); r.Unreachable != "" {
		return sandbox.Cell{Avail: sandbox.NotAvailable, Text: r.Unreachable}
	}
	return cell
}

func (u *UI) sandboxGPU(t core.SandboxType) sandbox.GPUReport {
	if u.sandbox == nil {
		return sandbox.GPUReport{}
	}
	return u.sandbox.SandboxGPU(t)
}

func (u *UI) sudoInVM(gtx layout.Context) layout.Dimensions {
	why := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Every agent and shell is root inside its container already: the VM holds only this space's folders, so root there reaches nothing of your Mac.")
	why.MaxLines = 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.checkboxGreyed("checkbox:sandbox-sudo-vm", true, "Allow sudo in the container")),
		vspace(2),
		layout.Rigid(u.area("sandbox-sudo-vm-why", why.Layout)),
	)
}

func (u *UI) signInWords(spaceID core.ID) string {
	acc, _, ok := u.state.SpaceAccount(spaceID, core.AgentClaude)
	if !ok || acc.Name == "" {
		return "Claude signs in with no account yet: add one in Settings › Accounts."
	}
	return "Claude signs in with the account " + acc.Name + " (Settings › Accounts); bento adds its key outside the sandbox: agents never see it."
}

func (u *UI) optionEffect(f *sandboxForm, o sandbox.Option) (effect, sub string, amber bool) {
	sb := f.sb
	switch o {
	case sandbox.OptGit:
		switch sb.Git {
		case core.GitHidden:
			return "Hidden: no git inside", "The agent sees the files only; bento commits for you.", false
		case core.GitCommit:
			return "Commit: the agent commits in worktrees", "config, hooks and other worktrees stay read-only; in the main checkout git is read-only", true
		}
		return "Read-only: history and diffs, no commits", "You commit from bento; no level lets an agent change .git/config or hooks.", false
	case sandbox.OptWorktrees:
		n := ""
		if sp, ok := u.state.Space(f.spaceID); ok && len(sp.Worktrees) > 1 {
			n = ": " + plural(len(sp.Worktrees)-1, "worktree", "worktrees") + " now"
		}
		switch sb.Worktrees {
		case core.WorktreesRead:
			return "Read-only" + n, "The agent reads the other worktrees, uncommitted work included.", true
		case core.WorktreesWrite:
			return "Read and write" + n, "An agent can change files another agent is working on. Their .git pointers, hooks and .bento stay read-only.", true
		}
		return "Hidden: the agent's own worktree only", "", false
	case sandbox.OptHome:
		switch sb.Home {
		case core.HomeShared:
			return "Shared config: one config, seeded from ~/.claude", "the same folder for Docker and the Private VM; settings merged with the image's defaults; .claude.json copied at every start", false
		case core.HomeNone:
			return "Nothing of your ~/.claude", "", false
		}
		return "Your CLAUDE.md, skills, agents, commands and plugins, read-only and live", "settings as a safe subset; state per space; this worktree's transcripts shared, so resume works", false
	case sandbox.OptCaches:
		var names []string
		for _, c := range sb.Caches {
			if !c.Off {
				names = append(names, c.Name+" ("+cacheStrategyName(c.Strategy)+")")
			}
		}
		if len(names) == 0 {
			return "Per space, found when an agent starts", "Go and Node caches are detected from go.mod and package.json.", false
		}
		return strings.Join(names, ", "), "", hasMacCache(sb)
	case sandbox.OptNetwork:
		if sb.Network == core.NetUnset {
			return "Not chosen: choose one to start agents", "", true
		}
		sub := ""
		if len(sb.Ports) > 0 {
			var ps []string
			for _, p := range sb.Ports {
				ps = append(ps, strconv.Itoa(p.Port))
			}
			sub = "Ports " + strings.Join(ps, ", ") + ", mapped to free ports on 127.0.0.1"
		}
		if len(sb.Except) > 0 {
			sub = strings.TrimPrefix(sub+" · ", " · ") + fmt.Sprintf("%d addresses allowed", len(sb.Except))
		}
		if sb.Type == core.SandboxVM && sb.Network == core.NetHost {
			return "Host: the VM's network", strings.TrimPrefix(sub+" · ", " · ") + "ports it opens appear on your Mac's localhost; your Mac's services it needs are forwarded; like Docker, it still reaches your Mac's other services and your network", true
		}
		return sandbox.NetworkName(sb.Network), sub, sb.Network == core.NetHost
	case sandbox.OptSecrets:
		if len(sb.Secrets) == 0 {
			return "None listed", u.signInWords(f.spaceID), false
		}
		var names []string
		for _, s := range sb.Secrets {
			names = append(names, s.Name)
		}
		for _, s := range sb.Secrets {
			if w := githubTokenWarning(s); w != "" {
				return strings.Join(names, ", "), w, true
			}
		}
		return strings.Join(names, ", "), "Set once for this space, for every agent tab in every worktree.", false
	case sandbox.OptDocker:
		if sb.Docker == core.DockerSocket && sb.Type == core.SandboxVM {
			return "The VM's own Docker", "docker, compose and tests that start containers work; the VM, not your Mac, is what they reach", false
		}
		if sb.Docker == core.DockerSocket {
			return "Your Docker's socket: any folder on your Mac", "the same as no sandbox for everything the agent does with Docker", true
		}
		if sb.Type == core.SandboxVM {
			return "None", "The VM's own Docker is one choice away: it never reaches your Mac's.", false
		}
		return "None", "Docker through bento comes later.", false
	case sandbox.OptTools:
		switch sb.Tools {
		case core.ToolsAll:
			return "Every space", "", true
		case core.ToolsOff:
			return "Off", "", false
		}
		return "This space only", "Never steers an agent that runs less sandboxed.", false
	case sandbox.OptImage:
		if sb.Image.Dockerfile != "" {
			sub := "from the main checkout, after your approval, and again when it changes"
			if args := sandbox.FreshArgs(sb.Image.Fresh); args != "" {
				sub += " · rebuilt when " + args + " changes"
			}
			return "Built from " + sb.Image.Dockerfile, sub, true
		}
		return "bento's image", bentoImageWords, false
	case sandbox.OptAgent:
		command := ""
		if f.command != nil {
			command = f.command()
		}
		words, from := core.SandboxAgentCommand(sb, command)
		if from == core.CommandFromSandboxing {
			return words, "sandbox.agent in the space's file, over the Agent tab's Command: change it there.", true
		}
		sub := "The Agent tab's Command, one for every agent tab. The selected agent in the version on your Mac."
		if sb.Image.OwnClaude {
			sub = "The Agent tab's Command, one for every agent tab. The image's own agent."
		}
		return cmpOr(words, "claude"), sub, false
	case sandbox.OptSetup:
		n := fmt.Sprintf("%d variables · %d commands before the agent · %d services on your Mac", len(sb.Env), len(sb.Setup), len(sb.Services))
		if len(sb.Env)+len(sb.Setup)+len(sb.Services)+len(sb.Mounts) == 0 {
			return "Nothing extra", "", false
		}
		if len(sb.Mounts) > 0 {
			n += fmt.Sprintf(" · %d extra folders", len(sb.Mounts))
		}
		return n, "", len(sb.Services) > 0 || len(sb.Mounts) > 0
	case sandbox.OptLimits:
		mem := "8 GB or half the engine's memory"
		if sb.Limits.MemoryMB > 0 {
			mem = fmt.Sprintf("%d MB", sb.Limits.MemoryMB)
		}
		cpu := "all CPUs"
		if sb.Limits.CPUs > 0 {
			cpu = strconv.FormatFloat(sb.Limits.CPUs, 'f', -1, 64) + " CPUs"
		}
		return "Memory " + mem + " · " + cpu, "", false
	case sandbox.OptExtras:
		var extras []string
		for _, x := range sb.Extras {
			if x != core.ExtraGPU {
				extras = append(extras, x)
			}
		}
		if len(extras) == 0 {
			return "None", "", false
		}
		return strings.Join(extras, ", "), "", true
	case sandbox.OptGPU:
		return u.gpuEffect(sb)
	case sandbox.OptSudo:
		if sb.AllowSudo {
			return "Allowed: root inside the container", "Install packages and change system files; never your Mac or other containers. A tab gets it when it starts again.", true
		}
		return "Not allowed: the agent is never root", "", false
	}
	return "", "", false
}

func (u *UI) gpuEffect(sb core.Sandbox) (effect, sub string, amber bool) {
	if sb.Type == core.SandboxMac {
		if sb.GPU() {
			return "Metal, for tests that draw", "", true
		}
		return "Off", "", false
	}
	r := u.sandboxGPU(sb.Type)
	found := gpuFound(r)
	if !sb.GPU() {
		return "Off", found, false
	}
	if r.Unreachable != "" {
		return "On, but none can be reached", r.Unreachable + " Agents start without it.", true
	}
	return "On: the engine host's GPU", found, true
}

func gpuFound(r sandbox.GPUReport) string {
	switch {
	case r.At.IsZero():
		return "Looked for when an agent starts: NVIDIA with its Container Toolkit, or /dev/dri."
	case r.Found.Available():
		return "Found at the last start: " + r.Found.String() + "."
	}
	return "None found at the last start: " + r.Why + "."
}

func hasMacCache(sb core.Sandbox) bool {
	for _, c := range sb.Caches {
		if c.Strategy == core.CacheMac && !c.Off {
			return true
		}
	}
	return false
}

func cacheStrategyName(s core.CacheStrategy) string {
	switch s {
	case core.CacheGoMac:
		return "per space + your Go downloads, read-only"
	case core.CacheCopy:
		return "copied from your Mac once"
	case core.CacheShared:
		return "shared by all spaces"
	case core.CacheMac:
		return "your Mac's own, writable"
	}
	return "fresh per space"
}

func (f *sandboxForm) editingSecret() bool {
	return f.secrets.editing >= 0
}

func (u *UI) sheetEscape() bool {
	d := u.shownSpaceForms()
	if d == nil || d.spaceTab != spaceTabSandbox {
		return false
	}
	f := &d.sandbox
	switch {
	case f.confirm != nil:
		f.confirm = nil
	case f.editingSecret():
		f.secrets.editing = -1
	default:
		return false
	}
	return true
}

func (u *UI) shownSpaceForms() *dialogState {
	if u.dialog.kind == dialogSpaceSettings {
		return u.dialog
	}
	return nil
}

func (d *dialogState) inSheet() bool {
	return d.spaceTab == spaceTabSandbox && d.sandbox.confirm != nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (u *UI) networkLists(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	if f.netVerify.Clicked(gtx) && u.sandbox != nil && f.spaceID != "" {
		u.sandbox.VerifySandbox(f.spaceID)
		w := &u.settings.win.sp
		if w.open == nil {
			w.open = map[string]bool{}
		}
		w.open["btn:compare"] = true
	}
	if f.addPort.Clicked(gtx) {
		if n, err := strconv.Atoi(strings.TrimSpace(f.portNum.Text())); err == nil && n > 0 && n < 65536 {
			f.sb.Ports = append(f.sb.Ports, core.SandboxPort{Port: n, Name: strings.TrimSpace(f.portName.Text())})
			f.portNum.SetText("")
			f.portName.SetText("")
		}
	}
	if len(f.portKeeps) < len(f.sb.Ports) {
		f.portKeeps = make([]widget.Clickable, len(f.sb.Ports)+4)
		f.portDrops = make([]widget.Clickable, len(f.sb.Ports)+4)
	}
	for i := range f.sb.Ports {
		if f.portKeeps[i].Clicked(gtx) {
			f.sb.Ports[i].Keep = !f.sb.Ports[i].Keep
		}
		if f.portDrops[i].Clicked(gtx) {
			f.sb.Ports = append(f.sb.Ports[:i:i], f.sb.Ports[i+1:]...)
			break
		}
	}
	if f.addExcept.Clicked(gtx) {
		if fields := strings.Fields(f.except.Text()); len(fields) > 0 {
			f.sb.Except = append(f.sb.Except, core.NetException{Address: fields[0], Note: strings.Join(fields[1:], " ")})
			f.except.SetText("")
		}
	}
	if len(f.exDrops) < len(f.sb.Except) {
		f.exDrops = make([]widget.Clickable, len(f.sb.Except)+4)
	}
	for i := range f.sb.Except {
		if f.exDrops[i].Clicked(gtx) {
			f.sb.Except = append(f.sb.Except[:i:i], f.sb.Except[i+1:]...)
			break
		}
	}
	var children []layout.FlexChild
	if f.sb.Network == core.NetNoLocal || f.sb.Network == core.NetListed {
		children = append(children,
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Addresses let through anyway").Layout), vspace(4))
		for i, e := range f.sb.Except {
			status, col := "any port", theme.TextDim
			if u.sandbox != nil {
				switch s := u.sandbox.ExceptionStatus(e.Address); s {
				case "reachable":
					status, col = s, sbGreen()
				case "":
					if strings.Contains(e.Address, ":") {
						status = "checking…"
					}
				default:
					status = s
				}
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.area("net-exception:"+e.Address, u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, e.Address).Layout)),
					hspace(8),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, e.Note).Layout),
					hspace(8),
					layout.Rigid(u.area("net-exception-status:"+e.Address, u.label(theme.FontUI, theme.TextSizeSmall, col, status).Layout)),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &f.exDrops[i], "btn:net-exception-remove:"+e.Address, "Remove")
					}),
				)
			}), vspace(3))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.field("field:net-exception", "", &f.except, "192.168.1.50:8123 home assistant, or host.docker.internal:5432 for a port of this Mac", false)),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &f.addExcept, "btn:net-exception-add", "Allow", false)
				}),
			)
		}))
	}
	if f.sb.Type.Containers() && f.sb.Network != core.NetHost {
		children = append(children, vspace(12),
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Ports of servers the agent starts").Layout), vspace(4))
		for i, p := range f.sb.Ports {
			label := strconv.Itoa(p.Port)
			if p.Name != "" {
				label += " · " + p.Name
			}
			keep := "keep this number"
			if p.Keep {
				keep = "✓ keep this number"
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.area("port:"+strconv.Itoa(p.Port), u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, label).Layout)),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &f.portKeeps[i], "btn:port-keep:"+strconv.Itoa(p.Port), keep)
					}),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &f.portDrops[i], "btn:port-remove:"+strconv.Itoa(p.Port), "Remove")
					}),
				)
			}), vspace(3))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(90)
					return u.field("field:port-number", "", &f.portNum, "4321", false)(gtx)
				}),
				hspace(8),
				layout.Flexed(1, u.field("field:port-name", "", &f.portName, "what it is, e.g. dev server", false)),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &f.addPort, "btn:port-add", "Add", false)
				}),
			)
		}), vspace(4), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Mapped to a free port on your Mac's 127.0.0.1 and shown as a link on the tab.").Layout))
	}
	if u.sandbox != nil && f.spaceID != "" {
		note := "Verify tries this space's network from inside its sandbox: your Mac's localhost, your network, the exceptions."
		if sp, ok := u.state.Space(f.spaceID); ok && !reflect.DeepEqual(sp.Sandbox, f.sb) {
			note = "Verify tries the settings as saved: what you just changed applies first."
		}
		children = append(children, vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &f.netVerify, "btn:network-verify", "Verify…")
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) confirmPanel(gtx layout.Context, f *sandboxForm) layout.Dimensions {
	c := f.confirm
	if c.back.Clicked(gtx) {
		f.confirm = nil
		return layout.Dimensions{}
	}
	if c.ok.Clicked(gtx) && (c.accept == "" || c.ticked.Value) {
		f.grant(c.grant, c.value)
		c.apply(f)
		f.confirm = nil
		return layout.Dimensions{}
	}
	msg := u.label(theme.FontUI, theme.TextSize, theme.Text, c.message)
	msg.MaxLines = 0
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.warningTriangle(gtx, gtx.Dp(22)) }),
				hspace(10),
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, c.title).Layout),
			)
		}),
		vspace(10),
		layout.Rigid(msg.Layout),
	}
	if c.gives != "" {
		g := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.gives)
		g.MaxLines = 0
		children = append(children, vspace(8), layout.Rigid(g.Layout))
	}
	children = append(children, vspace(6), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Approved on this Mac for this space; a changed value asks again.").Layout))
	if c.accept != "" {
		children = append(children, vspace(10), layout.Rigid(u.checkbox("checkbox:"+c.id+"-accept", &c.ticked, c.accept)))
	}
	children = append(children, vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &c.back, "btn:"+c.id+"-cancel", "Cancel", false)
			}),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if c.accept != "" && !c.ticked.Value {
					return u.disabledButton(gtx, "btn:"+c.id+"-ok", c.button, "Tick “"+c.accept+"” first")
				}
				return u.dangerButton(gtx, &c.ok, "btn:"+c.id+"-ok", c.button)
			}),
		)
	}))
	return labelledBox("dialog:"+c.id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) spaceWords(f *sandboxForm) string {
	if sp, ok := u.state.Space(f.spaceID); ok && sp.Name != "" {
		return sp.Name
	}
	return "this space"
}

func dockerChoice(t core.SandboxType) string {
	if t == core.SandboxVM {
		return "The VM's own Docker"
	}
	return "Your Docker's socket"
}

func dockerChoiceWhy(t core.SandboxType) string {
	if t == core.SandboxVM {
		return "docker, compose and tests that start containers work, against the VM's Docker: what they mount comes from the VM, never from your Mac."
	}
	return "The agent controls your engine: any folder on your Mac. Asks first."
}
