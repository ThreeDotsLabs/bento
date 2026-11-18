package uiview

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type SandboxTab struct {
	Chip     widget.Clickable
	Info     widget.Clickable
	Settings widget.Clickable
	Anyway   widget.Clickable
	Retry    widget.Clickable
	Engine   widget.Clickable
	ShowLog  widget.Clickable
	Cancel   widget.Clickable
	StartNow widget.Clickable
	LogOpen  bool
	LogList  widget.List
	ports    []widget.Clickable
	Disk     DiskFix
}

type PaneRun struct {
	Sp            core.Space
	Wt            core.Worktree
	Sb            core.Sandbox
	Picked, Shown bool
}

func SandboxBars(pane core.Pane, r *PaneRun) (runs, network int8) {
	if !r.Shown {
		return 0, 0
	}
	ps := pane.Sandbox
	runs = SlotQuiet
	if r.Picked || ps.Unsandboxed || len(ps.Amber) > 0 || !r.Sb.On() {
		runs = SlotNote
	}
	if len(ps.Blocked) > 0 && !ps.Unsandboxed && r.Sb.On() {
		network = SlotNote
		if _, allow, open := BlockedOffer(r.Sp, ps); allow != "" || open {
			network = SlotBlocks
		}
	}
	return runs, network
}

func SandboxName(pane core.Pane, r *PaneRun) (name string, amber bool, facts string) {
	sb, ps := r.Sb, pane.Sandbox
	if !sb.On() && !ps.Unsandboxed {
		return "No sandbox · skips permissions", true, "runs as you and asks for nothing"
	}
	name, amber = sb.Type.Name(), len(ps.Amber) > 0
	switch {
	case r.Picked:
		name, amber = sb.Type.Name()+" · this tab only", true
	case ps.Unsandboxed:
		name, amber = "No sandbox · this once", true
	default:
		if pr := sb.Preset; pr != "" {
			name += " · " + PresetWord(pr)
		}
	}
	facts = strings.Join(ps.Facts, " · ")
	if len(ps.Amber) > 0 {
		facts = barFacts(InfoStartedIn(pane, *r), ps.Amber)
	}
	return name, amber, facts
}

func PresetWord(n string) string {
	return strings.TrimSuffix(PresetLabel(n), "…")
}

func barFacts(sb core.Sandbox, amber []string) string {
	short := map[string]string{}
	for _, l := range sandbox.Loosenings(sb, "") {
		short[l.Line] = l.Short
	}
	var words []string
	for _, a := range amber {
		w, ok := short[a]
		if !ok {
			w, _, _ = strings.Cut(a, ":")
		}
		if !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	const shown = 2
	if len(words) <= shown {
		return strings.Join(words, " · ")
	}
	return strings.Join(words[:shown], " · ") + fmt.Sprintf(" and %d more", len(words)-shown)
}

func BlockedTotal(pane core.Pane) int {
	n := 0
	for _, b := range pane.Sandbox.Blocked {
		n += b.Count
	}
	return n
}

func BlockedOffer(sp core.Space, ps core.PaneSandbox) (text, allow string, open bool) {
	var tried []string
	for i, b := range ps.Blocked {
		if i == 3 {
			tried = append(tried, fmt.Sprintf("%d more", len(ps.Blocked)-3))
			break
		}
		tried = append(tried, fmt.Sprintf("%s (%d×)", b.Addr, b.Count))
	}
	text = "No local network turned away " + strings.Join(tried, ", ")
	if mode := sp.Sandbox.Network; mode != core.NetNoLocal {
		return text + " · the space is " + sandbox.NetworkName(mode) + " from this tab's next start", "", false
	}
	for _, b := range ps.Blocked {
		if !slices.ContainsFunc(sp.Sandbox.Except, func(e core.NetException) bool { return e.Address == b.Addr }) {
			return text, b.Addr, true
		}
	}
	return text + " · allowed for this space from this tab's next start", "", false
}

func SandboxStateShown(pane core.Pane) bool {
	switch pane.Sandbox.Phase {
	case core.PhasePreparing, core.PhaseBuilding, core.PhaseBlocked, core.PhaseNeedsGrant:
		return true
	}
	return false
}
