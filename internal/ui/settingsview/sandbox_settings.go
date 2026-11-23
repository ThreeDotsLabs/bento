package settingsview

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type sandboxConfirm struct {
	id       string
	title    string
	rows     []confirmRow
	button   string
	loses    bool
	grant    core.GrantKind
	value    string
	apply    func(f *SandboxForm)
	Ok, Back widget.Clickable
	scrim    widget.Clickable
	onImage  bool
}

func (c *sandboxConfirm) shownOn(tab uiview.SpaceTab) bool {
	if c.onImage {
		return tab == uiview.SpaceTabImage
	}
	return tab == uiview.SpaceTabSandbox
}

func (c *sandboxConfirm) Words() string {
	var b strings.Builder
	for _, r := range c.rows {
		b.WriteString(r.kind + " " + r.value + "\n")
	}
	return b.String()
}

type confirmRow struct {
	kind, value string
	lost, mono  bool
}

func runsConfirm(id, title string, rows []confirmRow, grant func(f *SandboxForm)) *sandboxConfirm {
	return &sandboxConfirm{id: id, title: title, rows: rows, button: "Allow on This Mac", apply: grant}
}

func RunsUntil(space string) string {
	return "its text changes, or you take it back in " + core.RunsOnMacPage(space)
}

func (u *SettingsView) runsUntil(f *SandboxForm) string {
	if sp, ok := u.State().Space(f.spaceID); ok && sp.Name != "" {
		return RunsUntil(sp.Name)
	}
	return RunsUntil("")
}

func (u *SettingsView) setupConfirm(f *SandboxForm, mounts []core.SandboxMount, services []core.Service) *sandboxConfirm {
	space := u.spaceWords(f)
	var rows []confirmRow
	var cmds, folders []string
	for _, svc := range services {
		if !u.granted(f, core.GrantCommand, svc.Command) {
			cmds = append(cmds, svc.Command)
			rows = append(rows, confirmRow{kind: "Runs", value: svc.Command, mono: true})
		}
	}
	for _, m := range mounts {
		if v := sandbox.MountValue(m); !u.granted(f, core.GrantMount, v) {
			folders = append(folders, v)
			rows = append(rows, confirmRow{kind: "Folder", value: m.Source, mono: true})
		}
	}
	title := space + "'s setup wants "
	switch {
	case len(cmds) > 0 && len(folders) > 0:
		title += "to run " + kit.Plural(len(cmds), "command", "commands") + " on your Mac, as you, outside the sandbox, and its agents to reach " + kit.Plural(len(folders), "folder", "folders") + " of it"
	case len(cmds) > 0:
		title += "to run " + kit.Plural(len(cmds), "command", "commands") + " on your Mac, as you, outside the sandbox"
	default:
		title += "its agents to reach " + kit.Plural(len(folders), "folder", "folders") + " of your Mac"
	}
	rows = append(rows,
		confirmRow{kind: "From", value: "Sandbox › Setup of " + space},
		confirmRow{kind: "For", value: "agents of " + space + ": a service starts from the main checkout when its health URL doesn't answer"},
		confirmRow{kind: "Until", value: u.runsUntil(f)},
	)
	return runsConfirm("sandbox-runs:setup", title, rows, func(f *SandboxForm) {
		for _, c := range cmds {
			f.grant(core.GrantCommand, c)
		}
		for _, v := range folders {
			f.grant(core.GrantMount, v)
		}
	})
}

const BentoImageWords = "Debian 13 slim with git, curl, gcc, make, ripgrep, jq and sudo (the Root (sudo) row allows it); languages are the space's tools, on Image and tools."

const consentUntil = "you take it back here; a changed value asks again"

func SocketConfirm() *sandboxConfirm {
	return &sandboxConfirm{
		id:    "sandbox-socket",
		title: "Give agents in %s your Mac's Docker?",
		rows: []confirmRow{
			{kind: "Gets", value: "your Docker engine's socket, inside the container"},
			{kind: "Reaches", value: "every folder your engine can mount: your files, your keys, other repositories, as with no sandbox"},
			{kind: "Needs", value: "an image with docker: bento's has none (Use a Dockerfile… on Image and tools)"},
			{kind: "Until", value: consentUntil},
		},
		button: "Give the Socket",
		grant:  core.GrantSocket, value: "socket",
		apply: func(f *SandboxForm) { f.Sb.Docker = core.DockerSocket },
	}
}

func hostConfirm() *sandboxConfirm {
	return &sandboxConfirm{
		id:    "sandbox-host",
		title: "Put agents in %s on the host network?",
		rows: []confirmRow{
			{kind: "Gets", value: "your Docker engine's own network: localhost works as on your Mac"},
			{kind: "Reaches", value: "your Mac's localhost services and your local network; servers it starts on 0.0.0.0 show on your network"},
			{kind: "Until", value: consentUntil},
		},
		button: "Use the Host Network",
		grant:  core.GrantHostNetwork, value: "host",
		apply: func(f *SandboxForm) { f.Sb.Network = core.NetHost },
	}
}

func worktreesConfirm(mode core.WorktreesMode) *sandboxConfirm {
	c := &sandboxConfirm{
		id:    "sandbox-worktrees-ask",
		title: "Let agents in %s read the other worktrees?",
		rows: []confirmRow{
			{kind: "Reaches", value: "every worktree of this repository, the main checkout too, as on your Mac: uncommitted work and untracked files included"},
			{kind: "Gets", value: "compare its work with another worktree's, read what another agent does"},
			{kind: "Until", value: consentUntil},
		},
		button: "Let Them Read",
		grant:  core.GrantWorktrees, value: string(mode),
		apply: func(f *SandboxForm) { f.Sb.Worktrees = mode },
	}
	if mode == core.WorktreesWrite {
		c.title = "Let agents in %s change the other worktrees?"
		c.rows = []confirmRow{
			{kind: "Reaches", value: "every worktree's files, the main checkout too: two agents can write the same file"},
			{kind: "Keeps", value: "each worktree's .git pointer, the hooks and .bento read-only; it commits only in its own"},
			{kind: "Until", value: consentUntil},
		}
		c.button = "Let Them Write"
	}
	return c
}

func (u *SettingsView) skillsHelp(f *SandboxForm) string {
	cfg, known := u.macConfig(f)
	return SkillsWords(f.Sb.Skills, u.spaceRunsCodex(f), u.spaceWords(f), cfg, known)
}

func (u *SettingsView) homeHelp(f *SandboxForm) string {
	cfg, known := u.macConfig(f)
	return HomeConfigWords(f.Sb.Home, f.Sb.Worktrees, u.spaceRunsCodex(f), f.Sb.Type == core.SandboxMac, u.spaceWords(f), string(f.spaceID), cfg, known)
}

func (u *SettingsView) spaceRunsCodex(f *SandboxForm) bool {
	sp, ok := u.State().Space(f.spaceID)
	return ok && core.AgentKindOf(kit.CmpOr(u.SpaceConfigOf(sp, u.Now()).Agent.Command, string(core.AgentClaude))) == core.AgentCodex
}

const macConfigEvery = 10 * time.Second

func (u *SettingsView) macConfig(f *SandboxForm) (sandbox.MacConfig, bool) {
	src := u.Sandbox()
	if src == nil {
		return sandbox.MacConfig{}, false
	}
	if now := u.Now(); f.macRead.IsZero() || now.Sub(f.macRead) >= macConfigEvery {
		f.macRead = now
		src.RefreshMacConfig()
	}
	return src.MacConfig()
}

func skillsConfirm() *sandboxConfirm {
	return &sandboxConfirm{
		id:    "sandbox-skills-ask",
		title: "Let agents in %s change the skills in your home folder?",
		rows: []confirmRow{
			{kind: "Reaches", value: "Claude Code's ~/.claude/skills and where its links lead, Codex's ~/.agents/skills and ~/.codex/skills: they can change, add and delete skills there"},
			{kind: "Gets", value: "Claude Code and Codex on your Mac use what they change"},
			{kind: "Keeps", value: "the rest of ~/.claude and ~/.codex as Home config says"},
			{kind: "Until", value: consentUntil},
		},
		button: "Let Them Change Skills",
		grant:  core.GrantSkills, value: string(core.SkillsWrite),
		apply: func(f *SandboxForm) { f.Sb.Skills = core.SkillsWrite },
	}
}

func GitRowHelp(level core.GitLevel) string {
	switch level {
	case core.GitHidden:
		return "No git inside: the agent sees the files only."
	case core.GitCommit:
		return "The agent commits with git, in the main checkout and in worktrees; config, hooks and other worktrees stay read-only. Pushing still asks."
	}
	return "The agent reads history and diffs; each commit waits on a card for you."
}

func MainCheckoutHelp(m core.MainCheckoutMode, space string) string {
	if m == core.MainCheckoutAllowed {
		return "Every agent in " + space + ", now and later: git writes in the main checkout without asking. " + core.MainCheckoutRisk("an agent")
	}
	return "When an agent's git would write in the main checkout, bento asks you first; until you allow it, git there is read-only."
}

func mainCheckoutConfirm() *sandboxConfirm {
	return &sandboxConfirm{
		id:    "sandbox-main-checkout-ask",
		title: "Let agents in %s commit with git in the main checkout without asking?",
		rows: []confirmRow{
			{kind: "Reaches", value: "the main checkout's .git: commits, merges, stashes, branches, rebases, resets and tags, as in a worktree"},
			{kind: "Keeps", value: "config, hooks, info and the other worktrees' folders read-only; pushing still asks"},
			{kind: "Could", value: "by redirecting config, an agent could still add a hook that runs when you use git there"},
			{kind: "Until", value: consentUntil},
		},
		button: "Let Them Commit There",
		grant:  core.GrantMainCheckout, value: string(core.MainCheckoutAllowed),
		apply: func(f *SandboxForm) { f.Sb.MainCheckout = core.MainCheckoutAllowed },
	}
}

func (u *SettingsView) pickedTabsLine(spaceID core.ID) string {
	sp, ok := u.State().Space(spaceID)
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

func (u *SettingsView) optionCell(f *SandboxForm, o sandbox.Option) sandbox.Cell {
	cell := sandbox.Availability(f.Sb.Type, o)
	if o != sandbox.OptGPU || !f.Sb.Type.Containers() || f.Sb.GPU() {
		return cell
	}
	if r := u.sandboxGPU(f.Sb.Type); r.Unreachable != "" {
		return sandbox.Cell{Avail: sandbox.NotAvailable, Text: r.Unreachable}
	}
	return cell
}

func (u *SettingsView) sandboxGPU(t core.SandboxType) sandbox.GPUReport {
	if u.Sandbox() == nil {
		return sandbox.GPUReport{}
	}
	return u.Sandbox().SandboxGPU(t)
}

func (u *SettingsView) sudoInVM(gtx layout.Context) layout.Dimensions {
	why := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Every agent and shell is root inside its container already: the VM holds only this space's folders, so root there reaches nothing of your Mac.")
	why.MaxLines = 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.CheckboxGreyed("checkbox:sandbox-sudo-vm", true, "Allow sudo in the container")),
		kit.Vspace(2),
		layout.Rigid(u.Area("sandbox-sudo-vm-why", why.Layout)),
	)
}

func (u *SettingsView) signInWords(spaceID core.ID) string {
	acc, _, ok := u.State().SpaceAccount(spaceID, core.AgentClaude)
	if !ok || acc.Name == "" {
		return "Claude signs in with no account yet: add one in Settings › Accounts."
	}
	return "Claude signs in with the account " + acc.Name + " (Settings › Accounts); bento adds its key outside the sandbox: agents never see it."
}

func (u *SettingsView) optionEffect(f *SandboxForm, o sandbox.Option) (effect, sub string, amber bool) {
	sb := f.Sb
	switch o {
	case sandbox.OptGit:
		switch sb.Git {
		case core.GitHidden:
			return "Hidden: no git inside", "The agent sees the files only; bento commits for you.", false
		case core.GitCommit:
			return "Commit: the agent commits with git, in the main checkout and in worktrees", "config, hooks and other worktrees stay read-only; pushing still asks", true
		}
		return "Read-only: history and diffs, no commits", "Each commit waits on a card for you; no level lets an agent change .git/config or hooks.", false
	case sandbox.OptWorktrees:
		n := ""
		if sp, ok := u.State().Space(f.spaceID); ok && len(sp.Worktrees) > 1 {
			n = ": " + kit.Plural(len(sp.Worktrees)-1, "worktree", "worktrees") + " now"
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
			return "Copy of ~/.claude: one config for every space on a copy, filled once", "the same folder for Docker and the Private VM; settings merged with the image's defaults; .claude.json copied at every start; conversations stay in ~/.claude/projects on this Mac", false
		case core.HomeNone:
			return "Nothing of ~/.claude", "", false
		}
		return "~/.claude's CLAUDE.md, agents, commands and plugins, read-only and live", "settings as a safe subset; state per space; conversations stay in ~/.claude/projects on this Mac", false
	case sandbox.OptSkills:
		switch sb.Skills {
		case core.SkillsOff:
			return "Off: no skills from your home folder", "the project's own skills stay", false
		case core.SkillsWrite:
			return "Read and write: ~/.claude/skills (Codex: ~/.agents/skills, ~/.codex/skills)", "agents change the skills Claude Code and Codex on your Mac use", true
		}
		return "Read-only: ~/.claude/skills (Codex: ~/.agents/skills, ~/.codex/skills)", "and where their links lead, as they are now", false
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
		return "bento's image", BentoImageWords, false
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
		return kit.CmpOr(words, "claude"), sub, false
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

func (u *SettingsView) gpuEffect(sb core.Sandbox) (effect, sub string, amber bool) {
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

func (f *SandboxForm) editingSecret() bool {
	return f.secrets.editing >= 0
}

func (u *SettingsView) SheetEscape() bool {
	d := u.shownSpaceForms()
	if d == nil || d.SpaceTab() != uiview.SpaceTabSandbox && d.SpaceTab() != uiview.SpaceTabImage {
		return false
	}
	f := d.Sandbox()
	switch {
	case f.Confirm != nil && f.Confirm.shownOn(d.SpaceTab()):
		f.Confirm = nil
	case f.editingSecret() && d.SpaceTab() == uiview.SpaceTabSandbox:
		f.secrets.editing = -1
	default:
		return false
	}
	return true
}

func (u *SettingsView) shownSpaceForms() SettingsDialog {
	if u.ShownDialog().Kind() == uiview.DialogSpaceSettings {
		return u.ShownDialog()
	}
	return nil
}

func InSheetOf(d SettingsDialog) bool {
	return d.SpaceTab() == uiview.SpaceTabSandbox && d.Sandbox().Confirm != nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (u *SettingsView) networkLists(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	if f.netVerify.Clicked(gtx) && u.Sandbox() != nil && f.spaceID != "" {
		u.Sandbox().VerifySandbox(f.spaceID)
		w := &u.Settings.Win.Sp
		if w.Open == nil {
			w.Open = map[string]bool{}
		}
		w.Open["btn:compare"] = true
	}
	if f.addPort.Clicked(gtx) {
		if n, err := strconv.Atoi(strings.TrimSpace(f.portNum.Text())); err == nil && n > 0 && n < 65536 {
			f.Sb.Ports = append(f.Sb.Ports, core.SandboxPort{Port: n, Name: strings.TrimSpace(f.portName.Text())})
			f.portNum.SetText("")
			f.portName.SetText("")
		}
	}
	if len(f.portKeeps) < len(f.Sb.Ports) {
		f.portKeeps = make([]widget.Clickable, len(f.Sb.Ports)+4)
		f.portDrops = make([]widget.Clickable, len(f.Sb.Ports)+4)
	}
	for i := range f.Sb.Ports {
		if f.portKeeps[i].Clicked(gtx) {
			f.Sb.Ports[i].Keep = !f.Sb.Ports[i].Keep
		}
		if f.portDrops[i].Clicked(gtx) {
			f.Sb.Ports = append(f.Sb.Ports[:i:i], f.Sb.Ports[i+1:]...)
			break
		}
	}
	if f.addExcept.Clicked(gtx) {
		if fields := strings.Fields(f.except.Text()); len(fields) > 0 {
			f.Sb.Except = append(f.Sb.Except, core.NetException{Address: fields[0], Note: strings.Join(fields[1:], " ")})
			f.except.SetText("")
		}
	}
	if len(f.exDrops) < len(f.Sb.Except) {
		f.exDrops = make([]widget.Clickable, len(f.Sb.Except)+4)
	}
	for i := range f.Sb.Except {
		if f.exDrops[i].Clicked(gtx) {
			f.Sb.Except = append(f.Sb.Except[:i:i], f.Sb.Except[i+1:]...)
			break
		}
	}
	var children []layout.FlexChild
	if f.Sb.Network == core.NetNoLocal || f.Sb.Network == core.NetListed {
		children = append(children,
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Addresses let through anyway").Layout), kit.Vspace(4))
		for i, e := range f.Sb.Except {
			status, col := "any port", theme.TextDim
			if u.Sandbox() != nil {
				switch s := u.Sandbox().ExceptionStatus(e.Address); s {
				case "reachable":
					status, col = s, uiview.SbGreen()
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
					layout.Rigid(u.Area("net-exception:"+e.Address, u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, e.Address).Layout)),
					kit.Hspace(8),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, e.Note).Layout),
					kit.Hspace(8),
					layout.Rigid(u.Area("net-exception-status:"+e.Address, u.Label(theme.FontUI, theme.TextSizeSmall, col, status).Layout)),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.exDrops[i], "btn:net-exception-remove:"+e.Address, "Remove")
					}),
				)
			}), kit.Vspace(3))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Field("field:net-exception", "", &f.except, "192.168.1.50:8123 home assistant, or host.docker.internal:5432 for a port of this Mac", false)),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &f.addExcept, "btn:net-exception-add", "Allow", false)
				}),
			)
		}))
	}
	if f.Sb.Type.Containers() && f.Sb.Network != core.NetHost {
		children = append(children, kit.Vspace(12),
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Ports of servers the agent starts").Layout), kit.Vspace(4))
		for i, p := range f.Sb.Ports {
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
					layout.Rigid(u.Area("port:"+strconv.Itoa(p.Port), u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, label).Layout)),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.portKeeps[i], "btn:port-keep:"+strconv.Itoa(p.Port), keep)
					}),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.portDrops[i], "btn:port-remove:"+strconv.Itoa(p.Port), "Remove")
					}),
				)
			}), kit.Vspace(3))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(90)
					return u.Field("field:port-number", "", &f.portNum, "4321", false)(gtx)
				}),
				kit.Hspace(8),
				layout.Flexed(1, u.Field("field:port-name", "", &f.portName, "what it is, e.g. dev server", false)),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &f.addPort, "btn:port-add", "Add", false)
				}),
			)
		}), kit.Vspace(4), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Mapped to a free port on your Mac's 127.0.0.1 and shown as a link on the tab.").Layout))
	}
	if u.Sandbox() != nil && f.spaceID != "" {
		note := "Verify tries this space's network from inside its sandbox: your Mac's localhost, your network, the exceptions."
		if sp, ok := u.State().Space(f.spaceID); ok && !reflect.DeepEqual(sp.Sandbox, f.Sb) {
			note = "Verify tries the settings as saved: what you just changed applies first."
		}
		children = append(children, kit.Vspace(12), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note)
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &f.netVerify, "btn:network-verify", "Verify…")
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) sandboxConfirmView(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	c := f.Confirm
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	c.scrim.Layout(gtx, u.Area("sandbox-confirm:scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	}))
	return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(sandboxConfirmWidth), size.X-gtx.Dp(24))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		gtx.Constraints.Max.Y = size.Y - gtx.Dp(24)
		return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.confirmPanel(gtx, f)
		})
	})
}

const sandboxConfirmWidth unit.Dp = 520

func (u *SettingsView) confirmPanel(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	c := f.Confirm
	ok := func() {
		if c.grant != "" {
			f.grant(c.grant, c.value)
		}
		c.apply(f)
		f.Confirm = nil
	}
	if c.Back.Clicked(gtx) {
		f.Confirm = nil
		return layout.Dimensions{}
	}
	for {
		ev, has := gtx.Event(key.Filter{Name: key.NameReturn, Required: keymap.Shortcut()}, key.Filter{Focus: &u.Settings.Find.Ed, Name: key.NameReturn, Required: keymap.Shortcut()})
		if !has {
			break
		}
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press && !e.Repeat {
			ok()
			return layout.Dimensions{}
		}
	}
	a := asksheet.Ask{ID: c.id, Title: strings.Replace(c.title, "%s", u.spaceWords(f), 1), Caution: !c.loses,
		No:  asksheet.Button{Label: "Cancel"},
		Yes: asksheet.Button{Label: c.button, Chord: "⌘↩", Kind: kit.ButtonPrimary}}
	if c.loses {
		a.Fact = "This can't be undone."
		a.Yes.Kind = kit.ButtonDanger
	}
	for i, r := range c.rows {
		a.Rows = append(a.Rows, asksheet.Row{ID: strconv.Itoa(i), Kind: r.kind, Value: r.value, KindLost: r.lost, Mono: r.mono})
	}
	var press asksheet.Press
	dims := kit.LabelledBox("dialog:"+c.id, func(gtx layout.Context) layout.Dimensions {
		d, p := u.AskSheet(gtx, &a)
		press = p
		return d
	})(gtx)
	switch press.Kind {
	case asksheet.PressNo:
		f.Confirm = nil
	case asksheet.PressYes:
		ok()
	}
	return dims
}

func (u *SettingsView) spaceWords(f *SandboxForm) string {
	if sp, ok := u.State().Space(f.spaceID); ok && sp.Name != "" {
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
