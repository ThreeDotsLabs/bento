package settingsview

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func SandboxStartAsk(sp core.Space, pending []core.GrantItem, refused bool, reach string) asksheet.Ask {
	title := sandboxStartTitle(sp.Name, pending)
	if reach != "" {
		title += " for " + reach
	}
	a := asksheet.Ask{ID: "sandbox-ask", Title: title, Caution: true,
		No:  asksheet.Button{Label: "Don't Allow"},
		Yes: asksheet.Button{Label: "Allow and Start", Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary},
		More: []asksheet.Item{{ID: "always", Label: "Always Allow in " + sp.Name, Caution: true,
			Line: "Every agent tab in " + sp.Name + ", these exact texts, until a text changes or you revoke it in Settings › " + sp.Name + " › Runs on your Mac. Nothing else of the sandbox."}},
	}
	if refused {
		a.Dots = append(a.Dots, asksheet.Item{ID: "turn-off", Label: "Turn Off in " + sp.Name,
			Line: "Its agent tabs start without these and don't ask again, until you change it in Settings › " + sp.Name + " › Runs on your Mac."})
	}
	a.Dots = append(a.Dots,
		asksheet.Item{ID: "cancel", Label: "Cancel the Start"},
		asksheet.Item{ID: "settings", Label: "Space Settings…"},
	)
	for i, g := range pending {
		id := fmt.Sprintf("%s:%d", g.Kind, i)
		if g.Kind == core.GrantCommand {
			a.Rows = append(a.Rows, asksheet.Row{ID: id, Kind: "Runs", Value: g.Value, Mono: true})
			if g.Bounds != "" {
				a.Rows = append(a.Rows, asksheet.Row{ID: id + ":reaches", Kind: "Reaches", Value: g.Bounds})
			}
			continue
		}
		kind, value := grantRowWords(g)
		a.Rows = append(a.Rows, asksheet.Row{ID: id, Kind: kind, Value: value, Caution: true})
	}
	return a
}

func SheetReach(s *core.State, pane core.ID) string {
	ids := s.PanesAskingAlike(pane)
	if len(ids) < 2 {
		return ""
	}
	what := "agent tabs"
	for _, id := range ids {
		if _, _, p, ok := s.Pane(id); ok && p.Kind != core.PaneAgent {
			what = "tabs"
		}
	}
	return fmt.Sprintf("%d\u00a0%s", len(ids), what)
}

func sandboxStartTitle(space string, pending []core.GrantItem) string {
	var parts []string
	n, where := 0, "on your Mac"
	for _, g := range pending {
		if g.Kind == core.GrantCommand {
			n++
			if g.Where != "" {
				where = g.Where
			}
		}
	}
	switch {
	case n == 1:
		parts = append(parts, "run a command "+where)
	case n > 1:
		parts = append(parts, fmt.Sprintf("run %d commands %s", n, where))
	}
	seen := map[string]bool{}
	for _, g := range pending {
		p := grantPhrase(g)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return core.Possessive(space) + " sandbox wants to start"
	}
	return core.Possessive(space) + " sandbox wants to " + joinAnd(parts)
}

func grantPhrase(g core.GrantItem) string {
	switch g.Kind {
	case core.GrantSocket:
		if g.Value == "vm" {
			return "use its VM's own Docker"
		}
		return "use your Docker"
	case core.GrantHostNetwork:
		return "use the host network"
	case core.GrantImage:
		return "build its own image"
	case core.GrantMount:
		return "reach a folder on your Mac"
	case core.GrantWorktrees:
		if g.Value == string(core.WorktreesWrite) {
			return "change the other worktrees"
		}
		return "read the other worktrees"
	case core.GrantSkills:
		return "change the skills in your home folder"
	case core.GrantCacheMac:
		return "write your Mac's " + g.Value + " cache"
	case core.GrantToolsAll:
		return "know your other spaces"
	case core.GrantExtra:
		kind, _ := grantRowWords(g)
		if strings.IndexFunc(kind, unicode.IsLower) < 0 {
			return "use the " + kind
		}
		return "use " + kit.LowerFirst(kind)
	}
	return ""
}

func grantRowWords(g core.GrantItem) (kind, value string) {
	if k, v, ok := strings.Cut(g.Line, ": "); ok {
		return k, v
	}
	return g.Line, ""
}

func joinAnd(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func (u *SettingsView) sandboxAskChild(pane core.Pane, sp core.Space, refused bool, since time.Time) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		a := SandboxStartAsk(sp, pane.Sandbox.Pending, refused, SheetReach(u.State(), pane.ID))
		a.Deaf, _ = uiview.JustCameForPress(since, gtx.Now)
		dims, press := u.AskSheet(gtx, &a)
		u.sandboxAskAnswer(pane, sp, press, refused)
		return dims
	})
}

func (u *SettingsView) sandboxAskAnswer(pane core.Pane, sp core.Space, press asksheet.Press, refused bool) {
	answer := func(a core.ScriptAnswer) {
		if len(pane.Sandbox.Pending) > 0 {
			u.Sink().Push(core.AnswerPaneScripts{PaneID: pane.ID, Answer: a})
		}
	}
	switch press.Kind {
	case asksheet.PressYes:
		answer(core.RunOnce)
	case asksheet.PressNo:
		answer(core.DontRun)
	case asksheet.PressMore:
		if press.ID == "always" {
			answer(core.RunAlways)
		}
	case asksheet.PressDots:
		switch press.ID {
		case "turn-off":
			if refused {
				answer(core.DontAskAgain)
			}
		case "cancel":
			u.Sink().Push(core.CancelSandboxStart{PaneID: pane.ID})
		case "settings":
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabScripts)
		}
	}
}
