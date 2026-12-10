package ui

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func timesWords(n int) string {
	if n < 2 {
		return ""
	}
	return fmt.Sprintf(" · %d times", n)
}

func (u *UI) BlockShut(pane core.ID, k core.BlockKind) (*widget.Clickable, string) {
	id := "block-dismiss:" + string(k) + ":" + string(pane)
	if u.blockShuts == nil {
		u.blockShuts = map[string]*widget.Clickable{}
	}
	c := u.blockShuts[id]
	if c == nil {
		c = &widget.Clickable{}
		u.blockShuts[id] = c
	}
	return c, id
}

func (u *UI) withShut(gtx layout.Context, v uiview.SlotView, pane core.ID, k core.BlockKind) uiview.SlotView {
	c, id := u.BlockShut(pane, k)
	if c.Clicked(gtx) && !u.AskPressDeafFor(pane, gtx.Now) {
		u.sink.Push(core.DismissBlock{PaneID: pane, Kind: k})
	}
	v.Shut, v.ShutID = c, id
	return v
}

func (u *UI) AddressBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView {
	b, _ := pane.BlockOf(core.BlockAddress)
	sp := r.Sp
	_, port, _ := strings.Cut(b.Detail, ":")
	inside := "host.docker.internal:" + port
	v := uiview.SlotView{Strip: "block-address:" + string(pane.ID), Accent: uiview.SbAmber(), Icon: u.icons.Info, IconInk: uiview.SbAmber(),
		TextID: "block-address:" + string(pane.ID), Text: "Blocked: " + b.Detail + timesWords(b.Count), Ink: theme.Text, Bold: true}
	why := sandbox.PresetOf(r.Sb.Type).Name() + " lets through only the ports you list"
	if b.Local {
		why = "in " + sandbox.PresetOf(r.Sb.Type).Name() + ", localhost is this container, not your Mac"
	}
	n, _ := strconv.Atoi(port)
	switch {
	case b.Local && sp.Sandbox.Network == core.NetNoLocal && !slices.ContainsFunc(sp.Sandbox.Except, func(e core.NetException) bool { return e.Address == inside }):
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-allow-port", Label: "Allow Port " + port + " for " + sp.Name, Primary: true,
			Tip: "Agents of " + sp.Name + " reach port " + port + " on your Mac as " + inside + ", nothing else there; from each tab's next start, until you remove it in " + sp.Name + " Settings › Sandbox.",
			Do:  func() { u.sink.Push(core.LoosenSpaceNetwork{SpaceID: sp.ID, Allow: inside}) }})
	case b.Local && sp.Sandbox.Network == core.NetNoLocal:
		why += " · allowed for " + sp.Name + ": code must say " + inside
	case !b.Local && n > 0 && !slices.ContainsFunc(sp.Sandbox.Ports, func(p core.SandboxPort) bool { return p.Port == n }):
		next := sp.Sandbox
		next.Ports = append(slices.Clone(next.Ports), core.SandboxPort{Port: n})
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-allow-port", Label: "Allow Port " + port + " for " + sp.Name, Primary: true,
			Tip: "Agents of " + sp.Name + " reach localhost:" + port + " on your Mac, nothing else there; from each tab's next start, until you remove it in " + sp.Name + " Settings › Sandbox.",
			Do: func() {
				u.changeSandboxWithUndo(sp, next, sp.Name+" lets localhost:"+port+" through now, for only you")
			}})
	case b.Local:
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-open-network", Label: "Network Settings…",
			Tip: "On the Host network, localhost is your Mac's: " + sp.Name + " Settings › Sandbox › Network.",
			Do:  func() { u.openSpaceSettingsAt(sp, uiview.SpaceTabSandbox, "sandbox.network") }})
	}
	v.Note = uiview.JoinNonEmpty(" · ", why, settingsview.ToldWords(pane, b, ag, hasAgent))
	v.Rows = []asksheet.Row{{ID: "blocked", Kind: "Blocked", Value: b.Detail + timesWords(b.Count), Mono: true}}
	for _, a := range v.Actions {
		if a.Id == "btn:block-allow-port" {
			v.Title, v.Caution = "Let agents in "+sp.Name+" reach port "+port+" on your Mac?", true
			v.Rows = append(v.Rows, asksheet.Row{ID: "reaches", Kind: "Reaches", Value: a.Tip})
		}
	}
	if len(v.Actions) == 0 && hasAgent {
		if act, ok := u.RestartLacksAction(pane, ag); ok {
			v.Actions = append(v.Actions, act)
		}
	}
	return u.withShut(gtx, v, pane.ID, core.BlockAddress)
}

func (u *UI) MemoryBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView {
	b, _ := pane.BlockOf(core.BlockMemory)
	sp := r.Sp
	v := uiview.SlotView{Strip: "block-memory:" + string(pane.ID), Accent: settingsview.SbRed(), Icon: u.icons.Info, IconInk: settingsview.SbRed(),
		TextID: "block-memory:" + string(pane.ID), Text: "Killed: out of memory at " + b.Detail + timesWords(b.Count), Ink: theme.Text, Bold: true}
	v.Note = uiview.JoinNonEmpty(" · ", "the container may use "+b.Detail, settingsview.ToldWords(pane, b, ag, hasAgent))
	if act, ok := u.RestartLacksAction(pane, ag); ok && hasAgent && restart.Holds(u.PaneLacks(pane), "sandbox.limits.memory-mb") {
		v.Actions = append(v.Actions, act)
	} else if next, more, ok := moreMemory(sp.Sandbox); ok {
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:block-more-memory", Label: "Give " + more + " for " + sp.Name, Primary: true,
			Tip: "Each agent of " + sp.Name + " may use " + more + ", from its next start; in space.local.yml, only you.",
			Do: func() {
				u.changeSandboxWithUndo(sp, next, sp.Name+"'s agents may use "+more+" now, for only you")
			}})
	}
	return u.withShut(gtx, v, pane.ID, core.BlockMemory)
}

func moreMemory(sb core.Sandbox) (core.Sandbox, string, bool) {
	if !sb.Type.Containers() {
		return sb, "", false
	}
	l := &sb.Limits
	switch {
	case l.MemoryPct >= 100:
		return sb, "", false
	case l.MemoryPct > 0:
		l.MemoryPct = min(l.MemoryPct*2, 100)
		return sb, fmt.Sprintf("%d%% of the engine's", l.MemoryPct), true
	case l.MemoryMB > 0:
		l.MemoryMB *= 2
	default:
		l.MemoryMB = 16384
	}
	return sb, sandbox.GBWords(l.MemoryMB), true
}

func (u *UI) CommandBlockBar(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool, r *uiview.PaneRun) uiview.SlotView {
	b, _ := pane.BlockOf(core.BlockCommand)
	sp := r.Sp
	if u.blockAdds == nil {
		u.blockAdds, u.blockFull = map[core.ID]*blockAdd{}, map[core.ID]bool{}
	}
	items := b.Items
	if len(items) == 0 {
		items = []core.BlockItem{{Detail: b.Detail, At: b.First}}
	}
	names := core.BlockDetails(b)
	v := uiview.SlotView{Strip: "block-command:" + string(pane.ID), Accent: uiview.SbAmber(), Icon: u.icons.Info, IconInk: uiview.SbAmber(),
		TextID: "block-command:" + string(pane.ID), Text: "Command not in the image: " + strings.Join(names, ", ") + timesWords(b.Count), Ink: theme.Text, Bold: true}
	v.Title = commandBlockTitle(sp, r.Sb, ag, hasAgent, names)
	told := ""
	if b.Told && hasAgent {
		told = kit.CmpOr(ag.Name, "the agent") + " saw the error and was told"
	}
	v.Note = uiview.JoinNonEmpty(" · ", items[0].At.Local().Format("15:04"), "in "+r.Wt.DisplayName(), told)
	full := u.blockFull[pane.ID]
	ran := map[string]bool{}
	for _, it := range items {
		if it.Command == "" || ran[it.Command] {
			continue
		}
		ran[it.Command] = true
		cmd := it.Command
		if !full {
			cmd = cutAround(cmd, it.Detail, commandShown)
		}
		v.Rows = append(v.Rows, asksheet.Row{ID: "ran:" + it.Detail, Kind: "Ran", Value: cmd, Mono: true, Sub: it.Line})
	}
	var adds []core.BlockItem
	for _, it := range items {
		switch {
		case it.Fix.Package():
			v.Rows = append(v.Rows, asksheet.Row{ID: "comes-in:" + it.Detail, Kind: "Comes in", Value: "the Debian package " + it.Fix.Tool, Aside: "for " + it.Detail})
		case it.Fix.Known():
			v.Rows = append(v.Rows, asksheet.Row{ID: "comes-in:" + it.Detail, Kind: "Comes in", Value: "the tool " + it.Fix.Tool + " (bento's catalogue)", Aside: "for " + it.Detail})
		default:
			v.Rows = append(v.Rows, asksheet.Row{ID: "comes-in:" + it.Detail, Kind: "Comes in", Value: "bento's catalogue doesn't know " + it.Detail})
			continue
		}
		adds = append(adds, it)
	}
	image := uiview.StripAction{Id: "btn:block-open-image", Label: "Image Settings…",
		Tip: "Add it with your own image, FROM bento's: " + sp.Name + " Settings › Sandbox › Image.",
		Do:  func() { u.openSpaceSettingsAt(sp, uiview.SpaceTabSandbox, "sandbox.image.dockerfile") }}
	switch add, state := u.blockAddAction(gtx, pane, sp, adds); state {
	case blockAddNone:
		image.Primary = len(adds) == 0
		v.Actions = append(v.Actions, image)
	case blockAddAdded:
		v.Title = "Added " + restart.AndWords(fixTools(adds)) + " to " + sp.Name
		if lacksAny(u.PaneLacks(pane), adds) {
			v.Note = uiview.JoinNonEmpty(" · ", v.Note, "this tab gets it when it restarts")
			if act, ok := u.RestartLacksAction(pane, ag); ok && hasAgent {
				v.Actions = append(v.Actions, act)
			}
		} else {
			v.Note = uiview.JoinNonEmpty(" · ", v.Note, "this tab has it now")
		}
		v.Actions = append(v.Actions, image)
	default:
		v.Rows = append(v.Rows, asksheet.Row{ID: "adds", Kind: "Add puts", Value: add.Tip})
		v.Actions = append(v.Actions, add, image)
	}
	if len(ran) > 0 {
		label := "Show Command"
		if full {
			label = "Shorten Command"
		}
		v.Actions = append(v.Actions, uiview.StripAction{Id: "menu:block-show-command", Label: label,
			Do: func() { u.blockFull[pane.ID] = !full }})
	}
	return u.withShut(gtx, v, pane.ID, core.BlockCommand)
}

const commandShown = 140

func commandBlockTitle(sp core.Space, sb core.Sandbox, ag core.Agent, hasAgent bool, names []string) string {
	where := sp.Name + "'s " + sandbox.PresetOf(sb.Type).Name() + " image"
	if sb.Image.Dockerfile != "" {
		where = sp.Name + "'s image (" + sb.Image.Dockerfile + ")"
	}
	if len(names) > 1 {
		what := strconv.Itoa(len(names)) + " commands that aren't in " + where + ": " + strings.Join(names, ", ")
		if hasAgent {
			return kit.CmpOr(ag.Name, "the agent") + " ran " + what
		}
		return "You ran " + what
	}
	if hasAgent {
		return kit.CmpOr(ag.Name, "the agent") + " ran " + names[0] + ": the command isn't in " + where
	}
	return names[0] + ": the command isn't in " + where
}

func cutAround(line, name string, max int) string {
	r := []rune(line)
	if len(r) <= max {
		return line
	}
	at := len([]rune(line[:max0(strings.Index(line, name))]))
	from := min(max0(at-max/2), len(r)-max)
	out := string(r[from : from+max])
	if from > 0 {
		out = "…" + out
	}
	if from+max < len(r) {
		out += "…"
	}
	return out
}

func max0(n int) int { return max(n, 0) }

func fixTools(items []core.BlockItem) []string {
	var out []string
	for _, it := range items {
		if !slices.Contains(out, it.Fix.Tool) {
			out = append(out, it.Fix.Tool)
		}
	}
	return out
}

type blockAddState int

const (
	blockAddNone blockAddState = iota
	blockAddReady
	blockAddBusy
	blockAddFailed
	blockAddAdded
)

type blockAdd struct {
	space core.ID
	items []core.BlockItem
	err   string
}

func (u *UI) blockAddAction(gtx layout.Context, pane core.Pane, sp core.Space, adds []core.BlockItem) (uiview.StripAction, blockAddState) {
	if len(adds) == 0 {
		return uiview.StripAction{}, blockAddNone
	}
	tools := fixTools(adds)
	if spaceHas(sp.Sandbox, adds) {
		return uiview.StripAction{}, blockAddAdded
	}
	label := "Add " + tools[0] + " to " + sp.Name
	if len(tools) > 1 {
		label = "Add " + strconv.Itoa(len(tools)) + " Packages to " + sp.Name
	}
	act := uiview.StripAction{Id: "btn:block-add-package", Label: label, Primary: true,
		Tip: restart.AndWords(tools) + " in " + sp.Name + "'s space.local.yml, for only you; this tab gets it when it restarts."}
	job := u.blockAdds[pane.ID]
	if job == nil {
		act.Do = func() { u.blockAdds[pane.ID] = &blockAdd{space: sp.ID, items: adds} }
		return act, blockAddReady
	}
	if job.err != "" {
		act.Tip = "Couldn't freeze " + restart.AndWords(tools) + ": " + job.err
		act.Do = func() { u.blockAdds[pane.ID] = &blockAdd{space: sp.ID, items: adds} }
		return act, blockAddFailed
	}
	next, pending, err := u.frozenWith(sp.Sandbox, job.items)
	switch {
	case err != "":
		job.err = err
		return act, blockAddFailed
	case pending:
		act.Busy = true
		u.WakeAt(gtx.Now.Add(200 * time.Millisecond))
		return act, blockAddBusy
	}
	delete(u.blockAdds, pane.ID)
	u.changeSandboxWithUndo(sp, next, "Added "+restart.AndWords(tools)+" to "+sp.Name+", for only you")
	return act, blockAddBusy
}

func lacksAny(lacks []restart.Lack, items []core.BlockItem) bool {
	for _, it := range items {
		key := "packages"
		if !it.Fix.Package() {
			key = "tools." + it.Fix.Tool
		}
		if restart.Holds(lacks, key) {
			return true
		}
	}
	return false
}

func spaceHas(sb core.Sandbox, items []core.BlockItem) bool {
	for _, it := range items {
		if it.Fix.Package() && !slices.Contains(sb.Packages, it.Fix.Tool) {
			return false
		}
		if !it.Fix.Package() && sb.Toolchains[it.Fix.Tool] == "" {
			return false
		}
	}
	return true
}

func (u *UI) frozenWith(sb core.Sandbox, items []core.BlockItem) (core.Sandbox, bool, string) {
	if u.ToolsSrc == nil {
		return sb, false, "bento's catalogue isn't on"
	}
	next := sb
	pkgs := slices.Clone(sb.Packages)
	for _, it := range items {
		if it.Fix.Package() && !slices.Contains(pkgs, it.Fix.Tool) {
			pkgs = append(pkgs, it.Fix.Tool)
		}
	}
	if len(pkgs) > len(sb.Packages) {
		res := u.ToolsSrc.FreezePackages(pkgs)
		switch {
		case res.Pending:
			return sb, true, ""
		case res.Err != "":
			return sb, false, res.Err
		}
		next.Packages, next.FrozenPackages = pkgs, res.Frozen
	}
	for _, it := range items {
		if it.Fix.Package() || next.Toolchains[it.Fix.Tool] != "" {
			continue
		}
		res := u.ToolsSrc.ResolveTool(it.Fix.Tool, it.Fix.Backend, "latest")
		switch {
		case res.Pending:
			return sb, true, ""
		case res.Err != "":
			return sb, false, res.Err
		}
		next.Toolchains = maps.Clone(next.Toolchains)
		if next.Toolchains == nil {
			next.Toolchains = map[string]string{}
		}
		next.Toolchains[it.Fix.Tool] = "latest"
		next.Frozen = maps.Clone(next.Frozen)
		if next.Frozen == nil {
			next.Frozen = map[string]core.FrozenTool{}
		}
		next.Frozen[it.Fix.Tool] = res.Frozen
	}
	return next, false, ""
}

func (u *UI) changeSandboxWithUndo(sp core.Space, next core.Sandbox, title string) {
	u.sink.Push(core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: next})
	u.sink.Push(core.AddNotice{Notice: core.Notice{Kind: core.NetworkNoticeKind, SpaceID: sp.ID, Info: true, Title: title,
		Body: "New agents get it; a running tab gets it when it restarts.", Until: u.now.Add(core.NetworkUndoFor),
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.SetSpaceSandbox{SpaceID: sp.ID, Sandbox: sp.Sandbox}}}}})
}

func (u *UI) openSpaceSettingsAt(sp core.Space, tab uiview.SpaceTab, key string) {
	u.OpenSpaceSettingsOn(sp, tab)
	u.ShowPaneOf(sp, key)
	u.Settings.Win.Jump = uiview.SpaceJump{Pending: true, Space: sp.ID, Tab: tab, Key: key}
}
