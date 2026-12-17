package uiview

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type SandboxTab struct {
	SignIn                     widget.Clickable
	Chip                       widget.Clickable
	Info                       widget.Clickable
	Settings                   widget.Clickable
	Anyway                     widget.Clickable
	AnywayKeep                 widget.Clickable
	Retry                      widget.Clickable
	VMRestart, VMAsIs          widget.Clickable
	EndHelper                  widget.Clickable
	Engine                     widget.Clickable
	ShowLog                    widget.Clickable
	Cancel                     widget.Clickable
	StartNow                   widget.Clickable
	RemEnvCancel, RemEnvTryNow widget.Clickable
	StartCancel, MovedUndo     widget.Clickable
	EditRetry                  widget.Clickable
	HeldRetry                  widget.Clickable
	RemEnvUpdate               widget.Clickable
	LogOpen                    bool
	LogList                    widget.List
	ports                      []widget.Clickable
	Disk                       DiskFix
	Fixes                      []widget.Clickable
	Ask                        widget.Clickable
	ShowErr                    widget.Clickable
	ErrOpen                    bool
	GrantSince                 time.Time
	GrantLeft                  time.Time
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

const NoSandboxTip = "No sandbox: it runs as you on this Mac, with every file you can reach, your network and your credentials."

func TabSandboxTip(tab, space core.SandboxType, spaceName string) string {
	others := spaceName + "'s other tabs run in " + space.Name() + "."
	if space == core.SandboxNone {
		others = spaceName + "'s other tabs run without one."
	}
	if tab == core.SandboxNone {
		return "No sandbox on this tab only: it runs as you on this Mac, with every file you can reach, your network and your credentials. " + others
	}
	return tab.Name() + " on this tab only. " + others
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
	title, line, allow, open := BlockedWords("", sp, ps)
	return JoinNonEmpty(" · ", title, line), allow, open
}

func BlockedWords(who string, sp core.Space, ps core.PaneSandbox) (title, line, allow string, open bool) {
	if len(ps.Blocked) == 0 {
		return "", "", "", false
	}
	first := ps.Blocked[0]
	title = cmp.Or(who, "An agent") + " was kept from " + first.Addr
	var parts []string
	if first.Asked != "" {
		parts = append(parts, "it asked for "+first.Asked)
	}
	parts = append(parts, fmt.Sprintf("%d×", first.Count))
	if more := len(ps.Blocked) - 1; more > 0 {
		parts = append(parts, fmt.Sprintf("and %d more", more))
	}
	if mode := sp.Sandbox.Network; mode != core.NetNoLocal {
		parts = append(parts, "the space is "+sandbox.NetworkName(mode)+" from this tab's next start")
		return title, strings.Join(parts, " · "), "", false
	}
	for _, b := range ps.Blocked {
		if !slices.ContainsFunc(sp.Sandbox.Except, func(e core.NetException) bool { return e.Address == b.Addr }) {
			return title, strings.Join(parts, " · "), b.Addr, true
		}
	}
	parts = append(parts, "allowed for this space from this tab's next start")
	return title, strings.Join(parts, " · "), "", false
}

func SandboxStateShown(pane core.Pane) bool {
	switch pane.Sandbox.Phase {
	case core.PhasePreparing, core.PhaseBuilding, core.PhaseBlocked, core.PhaseNeedsGrant:
		return true
	}
	return false
}
