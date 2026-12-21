package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func (a *App) stopOf(s *sandboxStart, err error, log string) *core.StartStop {
	var te tools.StopError
	if !errors.As(err, &te) {
		return a.packageStopOf(s, err.Error()+"\n"+log)
	}
	side := core.SideTeam
	if s.sp.Path != "" {
		if f, rerr := spacefile.Read(a.Files, expandPath(a.Files, s.sp.Path)); rerr == nil && f.IsMine("tools", te.Name) {
			side = core.SideYou
		}
	}
	var find sandbox.RegistryFind
	if te.Problem.Kind == tools.UnknownTool {
		find = a.registryFind(te.Name)
	}
	st := sandbox.ToolStop(s.sp.Name, te.Name, s.sb.Toolchains[te.Name], side, te.Problem, find)
	if st.Setting != nil {
		st.Read = sandbox.ToolsRead(s.sb)
		t := &a.sbx.tools
		t.mu.Lock()
		if t.stops == nil {
			t.stops = map[core.ID]map[string]core.StartStop{}
		}
		t.stops[s.sp.ID] = map[string]core.StartStop{te.Name: st}
		t.mu.Unlock()
	}
	return &st
}

func (a *App) restartStopped(now time.Time, spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	read := sandbox.ToolsRead(sp.Sandbox)
	went := false
	for _, id := range a.State.StoppedOnSettings(spaceID) {
		if _, _, p, ok := a.State.Pane(id); ok && p.Sandbox.Stop.Read != "" && p.Sandbox.Stop.Read != read && a.sbx.wentFor[id] != read {
			if a.sbx.wentFor == nil {
				a.sbx.wentFor = map[core.ID]string{}
			}
			a.sbx.wentFor[id] = read
			a.apply(now, core.RestartPane{PaneID: id, Cause: core.RestartAfterSetting})
			went = true
		}
	}
	anyPane(sp, func(p core.Pane) bool {
		if p.Sandbox.Phase == core.PhaseBlocked && p.Sandbox.VMRestart != nil {
			a.apply(now, core.RestartPane{PaneID: p.ID})
		}
		return false
	})
	if went && !a.sbx.fixing[spaceID] {
		a.count(func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Then.SettingFixedElsewhere++ })
	}
}

const stopFixTimeout = 5 * time.Minute

const StopFixNoticeKind = "stop-fix"

func (a *App) fixStop(now time.Time, ev core.StopFixRequested) {
	end := func(failed string) { a.apply(a.clock(), core.EndStopFix{PaneID: ev.PaneID, Failed: failed}) }
	sp, ok := a.State.Space(ev.SpaceID)
	name, isTool := strings.CutPrefix(ev.Fix.Key, "tools.")
	if ok && sp.Path != "" && ev.Fix.Key == "packages" && ev.Fix.Tool != "" {
		a.fixStopPackage(sp, ev)
		return
	}
	if !ok || sp.Path == "" || !isTool {
		end("bento can't make this change from here: open its page in Settings")
		return
	}
	_, _, pane, _ := a.State.Pane(ev.PaneID)
	side := core.SideTeam
	if st := pane.Sandbox.Stop; st != nil && st.Setting != nil {
		side = st.Setting.Side
	}
	root, fix := expandPath(a.Files, sp.Path), ev.Fix
	undo := core.UndoStopFix{SpaceID: sp.ID, Tool: name}
	undo.Spec, undo.Had = sp.Sandbox.Toolchains[name]
	if ft, ok := sp.Sandbox.Frozen[name]; ok {
		undo.Frozen = &ft
	}
	waits := a.stoppedWorktrees(sp.ID)
	actor := cmp.Or(a.actor, analytics.Bento)
	a.background(func() {
		var ft *core.FrozenTool
		var err error
		if fix.Value != "" {
			ctx, cancel := context.WithTimeout(context.Background(), stopFixTimeout)
			fr, ferr := a.freezer().Freeze(ctx, FreezeRequest{Name: name, Spec: fix.Value, Backend: fix.Backend})
			cancel()
			fr.Tool.For = fix.Value
			ft, err = &fr.Tool, ferr
		}
		var layer spacefile.Layer
		if err == nil {
			layer, err = a.setStopTool(root, side, name, fix.Value, ft)
		}
		a.post(func() {
			now := a.clock()
			if err != nil {
				a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Then.FixFailed++ })
				end(errLine(err))
				return
			}
			a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Then.FixedFromItsScreen++ })
			wrote := core.SideTeam
			if layer == spacefile.Mine {
				wrote = core.SideYou
			}
			if a.sbx.fixing == nil {
				a.sbx.fixing = map[core.ID]bool{}
			}
			a.sbx.fixing[sp.ID] = true
			_ = a.loadSpaceFile(now, sp.ID)
			delete(a.sbx.fixing, sp.ID)
			title, version := toolTitleOf(name), ""
			if ft != nil {
				version = " " + ft.Version
			}
			what := title + version + " is in " + sp.Name + "'s tools"
			switch {
			case fix.Value == "":
				what = title + " is out of " + sp.Name + "'s tools"
			case fix.Kind == core.FixFreeze:
				what = title + version + " from mise's registry is frozen for " + sp.Name
			}
			body := "In " + wrote.FileOf()
			if wrote == core.SideTeam {
				body += ", the team's file: it goes with your next commit"
			}
			if len(waits) > 0 {
				body += ". Starting again in " + strings.Join(waits, ", ")
			}
			a.apply(now,
				core.EndStopFix{PaneID: ev.PaneID},
				core.RecordSettingsChanges{Changes: []core.SettingsChange{{At: now, Kind: core.ChangeOfSetting, SpaceID: sp.ID, SpaceName: sp.Name,
					Key: fix.Key, Label: "Tool: " + title, Side: wrote, Before: undo.Spec, After: fix.Value, By: core.SetByHand, Why: "from a start it stopped"}}},
				core.AddNotice{Notice: core.Notice{Kind: StopFixNoticeKind, SpaceID: sp.ID, Info: true, Title: what, Body: body + ".",
					Until: now.Add(core.NetworkUndoFor), Actions: []core.NoticeAction{{Label: "Undo", Cmd: undo}}}})
		})
	})
}

func (a *App) undoStopFix(now time.Time, u core.UndoStopFix) {
	sp, ok := a.State.Space(u.SpaceID)
	if !ok || sp.Path == "" {
		return
	}
	root := expandPath(a.Files, sp.Path)
	a.count(func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Then.FixUndone++ })
	a.background(func() {
		spec := ""
		if u.Had {
			spec = u.Spec
		}
		layer, err := a.setStopTool(root, core.SideTeam, u.Tool, spec, u.Frozen)
		a.post(func() {
			now := a.clock()
			if err != nil {
				body := layer.Rel() + " wasn't written. " + spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + "."
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't put " + toolTitleOf(u.Tool) + " back", Body: body, SpacePath: sp.Path}})
				return
			}
			_ = a.loadSpaceFile(now, sp.ID)
		})
	})
}

func (a *App) setStopTool(root string, side core.ChangeSide, name, spec string, ft *core.FrozenTool) (spacefile.Layer, error) {
	f, err := spacefile.Read(a.Files, root)
	if err != nil {
		return spacefile.Project, err
	}
	layer := spacefile.Project
	_, team := f.Project.Sandbox.Toolchains[name]
	if f.IsMine("tools", name) || !team && side == core.SideYou {
		layer = spacefile.Mine
	}
	text := ""
	if spec != "" {
		text = yamlScalar(spec)
	}
	if err := spacefile.SetValue(a.Files, root, layer, spacefile.JoinPath("tools", name), text); err != nil {
		return layer, err
	}
	if spec == "" {
		ft = nil
	}
	return layer, spacefile.SetFrozen(a.Files, root, layer, name, ft)
}

func (a *App) stoppedWorktrees(spaceID core.ID) []string {
	var out []string
	for _, id := range a.State.StoppedOnSettings(spaceID) {
		if _, wt, _, ok := a.State.Pane(id); ok && !slices.Contains(out, wt.DisplayName()) {
			out = append(out, wt.DisplayName())
		}
	}
	return out
}

func toolTitleOf(name string) string {
	if t, ok := tools.Find(name); ok {
		return t.Title
	}
	return name
}

const registryFindTimeout = 20 * time.Second

func (a *App) registryFind(name string) sandbox.RegistryFind {
	if f := a.Sandbox.RegistryFind; f != nil {
		return f(name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), registryFindTimeout)
	defer cancel()
	cat, err := a.catalogueFor(ctx)
	if err != nil {
		return sandbox.RegistryFind{Err: strings.TrimRight(errLine(err), ".")}
	}
	for _, g := range cat.Search(ctx, name) {
		if g.Source != catalog.FromRegistry {
			continue
		}
		for _, r := range g.Results {
			if r.Name == name && r.Backend != "" {
				return sandbox.RegistryFind{Looked: true, Backend: r.Backend, OnePress: r.Greyed == "", Why: r.Greyed}
			}
		}
		if g.Note != "" {
			return sandbox.RegistryFind{Err: g.Note}
		}
	}
	return sandbox.RegistryFind{Looked: true}
}

func toolsCantStart(sp core.Space, wanted map[string]string, frozen map[string]core.FrozenTool) error {
	all := maps.Clone(sp.Sandbox.Toolchains)
	if all == nil {
		all = map[string]string{}
	}
	maps.Copy(all, wanted)
	has := func(name string) bool {
		if ft, ok := frozen[name]; ok && ft.Version != "" {
			return true
		}
		ft, ok := sp.Sandbox.Frozen[name]
		return ok && ft.Version != ""
	}
	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		if p, bad := tools.StaticProblem(name, all, has); bad && p.Kind == tools.UnknownTool {
			return fmt.Errorf("tools.%s: bento knows no tool by that name, so no agent of %s could start. A tool is one of bento's picks (%s), npm:<package> with node beside it, or one from mise's registry, frozen: search_tools %q, then propose_tools", name, sp.Name, strings.Join(tools.Titles(), ", "), name)
		}
	}
	return nil
}

func (a *App) stoppedWords(pane core.ID) string {
	sp, _, p, ok := a.State.Pane(pane)
	if !ok || p.Sandbox.Phase != core.PhaseBlocked {
		return ""
	}
	st := p.Sandbox.Stop
	if st == nil {
		words := "Its sandbox didn't start: " + strings.Join(said.Lines(p.Sandbox.Problem), " ")
		if older := p.Sandbox.ServerOlder; older != "" {
			words += " " + older + " update_remote_environment updates it."
		}
		if r := p.Sandbox.VMRestart; r != nil {
			words += " restart_agents with action restart_vm restarts the VM and the agents in it, as its tab's Restart the VM does"
			if r.AsIs {
				words += "; start_vm_as_is starts it in the VM as it runs, without what the VM doesn't see yet"
			}
			words += "."
		}
		return words
	}
	who := ""
	if st.Setting != nil {
		who = a.State.SetWords(sp.ID, *st.Setting, a.clock())
	}
	return "Its sandbox didn't start. " + sandbox.StopForAgent(sp.Name, *st, who)
}

func stoppedWhy(ps core.PaneSandbox) string {
	var b strings.Builder
	for i := len(ps.Steps) - 1; i >= 0; i-- {
		if s := ps.Steps[i]; s.State == core.StepFailed {
			b.WriteString("It stopped at " + s.Name + ".")
			break
		}
	}
	if why := strings.TrimSpace(ps.Problem); why != "" {
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		b.WriteString(fullStop(why))
	}
	return b.String()
}

func (a *App) stoppedScreen(pane core.ID) string {
	_, wt, p, ok := a.State.Pane(pane)
	words := a.stoppedWords(pane)
	if !ok || words == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(words + "\n\nThe start's steps:")
	for _, s := range p.Sandbox.Steps {
		mark := "  not run  "
		switch s.State {
		case core.StepDone:
			mark = "  done     "
		case core.StepFailed:
			mark = "  stopped  "
		case core.StepNotHere:
			mark = "  not here "
		}
		b.WriteString("\n" + mark + s.Name)
		if s.Detail != "" {
			b.WriteString(": " + s.Detail)
		}
		if s.State == core.StepFailed && s.Output != "" {
			b.WriteString(" — " + s.Output)
		}
	}
	if a.State.WorktreePlace(wt).SandboxFixedWhy() != "" {
		if p.Sandbox.ServerOlder != "" {
			name := "its remote environment"
			if h, ok := a.State.RemEnv(wt.RemEnv); ok {
				name = h.Name
			}
			b.WriteString("\n\nThe user's buttons there: Try Again, " + core.UpdateRemEnvLabel(name) + "; restart_agents does the first for this agent, update_remote_environment the second.")
			return b.String()
		}
		b.WriteString("\n\nThe user's button there: Try Again; restart_agents does the same for this agent.")
		return b.String()
	}
	b.WriteString("\n\nThe user's buttons there: Try Again, Start Without a Sandbox, This Once; restart_agents does the same for this agent.")
	return b.String()
}

func (a *App) tryAgainWaits(pane core.ID) string {
	const plain = "try again: its sandbox didn't start"
	_, _, p, ok := a.State.Pane(pane)
	if !ok {
		return plain
	}
	if p.Sandbox.Stop == nil {
		if why := stoppedWhy(p.Sandbox); why != "" {
			return plain + ". " + why
		}
		return plain
	}
	return "try again, or for its setting to be fixed.\n" + a.stoppedWords(pane)
}

func (a *App) checkSpaceSettings(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Space    string `json:"space"`
		Settings []struct {
			Key   string `json:"key"`
			Value any    `json:"value"`
		} `json:"settings"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	sp, err := a.toolSpace(ctx, caller, args.Space)
	if err != nil {
		return nil, err
	}
	wanted := maps.Clone(sp.Sandbox.Toolchains)
	if wanted == nil {
		wanted = map[string]string{}
	}
	var tried, notChecked []string
	for _, it := range args.Settings {
		key, err := canonicalKey(it.Key)
		if err != nil {
			return nil, err
		}
		name, isTool := strings.CutPrefix(key, "tools.")
		if !isTool {
			notChecked = append(notChecked, key+": bento dry-checks a space's tools today; this row is judged when it is staged")
			continue
		}
		value := strings.TrimSpace(valueWord(it.Value))
		if value == "" {
			delete(wanted, name)
		} else {
			wanted[name] = value
		}
		tried = append(tried, name)
	}
	out := map[string]any{"changed": "Nothing was changed."}
	var file map[string]any
	waits := false
	if lerr := a.onLoop(ctx, func() {
		if now, ok := a.State.Space(sp.ID); ok {
			file = a.repoFileOut(now)
		}
		waits = a.fileWaits(sp.ID) != nil
	}); lerr != nil {
		return nil, lerr
	}
	if file != nil {
		out["space_yml"] = file
	}
	if notes := sp.AccountNotes(); len(notes) > 0 {
		out["accounts"] = notes
	}
	if len(notChecked) > 0 {
		out["not_checked"] = notChecked
	}
	if len(tried) == 0 {
		out["would_start"] = "not judged: no row of tools was given"
		return out, nil
	}
	src, err := a.toolSource(ctx)
	if err != nil {
		return nil, err
	}
	now := a.clock()
	base, _ := tools.Reconcile(a.toolLocks().Of(string(sp.ID)), sp.Sandbox.Frozen, wanted, now)
	lock, problems := tools.Refresh(ctx, src, base, wanted, now)
	var stops []map[string]any
	for _, name := range slices.Sorted(maps.Keys(wanted)) {
		p, bad := problems[name]
		if _, locked := lock[name]; !bad || locked && !p.Stops() {
			continue
		}
		var find sandbox.RegistryFind
		if p.Kind == tools.UnknownTool {
			find = a.registryFind(name)
		}
		st := sandbox.ToolStop(sp.Name, name, wanted[name], core.SideTeam, p, find)
		row := map[string]any{"setting": "tools." + name, "would_stop_with": st.Title + ". " + st.Say}
		var ways []string
		for _, f := range st.Fixes {
			switch f.Kind {
			case core.FixFreeze:
				ways = append(ways, "propose_tools "+f.Tool+" ("+f.Backend+"): freezes its files")
			case core.FixSet:
				if f.Value == "" {
					ways = append(ways, "leave "+f.Key+" out")
				} else {
					ways = append(ways, f.Key+" = "+f.Value+" with it, on one card")
				}
			}
		}
		if len(ways) > 0 {
			row["what_would_work"] = ways
		}
		stops = append(stops, row)
	}
	checked := []string{"each tool's name resolves to a version every platform has", "what each npm tool's commands run on, and in which versions, from its own package"}
	for _, name := range tried {
		e, ok := lock[name]
		if !ok {
			continue
		}
		line := toolTitleOf(name) + " " + wanted[name] + " is " + e.Version + " today"
		if g := e.Graph; g != nil {
			if g.Unread != "" {
				notChecked = append(notChecked, name+": what its commands run on couldn't be read ("+cmp.Or(said.Why(g.Unread), g.Unread)+")")
				out["not_checked"] = notChecked
			}
			if g.Script != "" {
				line += "; it runs its own install script (" + strings.ReplaceAll(g.Script, "\n", "; ") + "): in a container for Docker and the Private VM, on the Mac for the Mac sandbox, where the user is asked first"
			}
		}
		checked = append(checked, line)
	}
	out["checked"] = checked
	out["not_checked_ever"] = "what a tool calls once it runs, and whether its install succeeds"
	if len(stops) > 0 {
		out["would_start"] = "no: " + sp.Name + "'s agents would not start"
		out["stops"] = stops
		out["next"] = "Stage what would work, or check again with it."
		return out, nil
	}
	out["would_start"] = "yes: with this, " + sp.Name + "'s agents start"
	if waits {
		out["would_start"] = "not now: with this its tools would do, but " + sp.Name + "'s space.yml needs the user's review: no agent starts until they answer (space_yml)"
	}
	return out, nil
}

func (a *App) packageStopOf(s *sandboxStart, said string) *core.StartStop {
	if s.at != sandbox.StepPackages {
		return nil
	}
	pkg := sandbox.MissingPackage(said, s.sb.Packages)
	if pkg == "" {
		return nil
	}
	side := core.SideTeam
	if s.sp.Path != "" {
		if f, rerr := spacefile.Read(a.Files, expandPath(a.Files, s.sp.Path)); rerr == nil && f.Mine["packages"] {
			side = core.SideYou
		}
	}
	st := sandbox.PackageStop(s.sp.Name, pkg, side)
	st.Read = sandbox.ToolsRead(s.sb)
	return &st
}

func (a *App) fixStopPackage(sp core.Space, ev core.StopFixRequested) {
	root, pkg := expandPath(a.Files, sp.Path), ev.Fix.Tool
	actor := cmp.Or(a.actor, analytics.Bento)
	waits := a.stoppedWorktrees(sp.ID)
	a.background(func() {
		wrote, err := removeStopPackage(a, root, pkg)
		a.post(func() {
			now := a.clock()
			if err != nil {
				a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Then.FixFailed++ })
				a.apply(now, core.EndStopFix{PaneID: ev.PaneID, Failed: errLine(err)})
				return
			}
			a.Analytics.CountBy(actor, func(u *reportpb.Usage) { u.Sandboxes.StartStopped.Then.FixedFromItsScreen++ })
			if a.sbx.fixing == nil {
				a.sbx.fixing = map[core.ID]bool{}
			}
			a.sbx.fixing[sp.ID] = true
			_ = a.loadSpaceFile(now, sp.ID)
			delete(a.sbx.fixing, sp.ID)
			body := "In " + wrote.FileOf()
			if wrote == core.SideTeam {
				body += ", the team's file: it goes with your next commit"
			}
			if len(waits) > 0 {
				body += ". Starting again in " + strings.Join(waits, ", ")
			}
			a.apply(now,
				core.EndStopFix{PaneID: ev.PaneID},
				core.RecordSettingsChanges{Changes: []core.SettingsChange{{At: now, Kind: core.ChangeOfSetting, SpaceID: sp.ID, SpaceName: sp.Name,
					Key: "packages", Label: "Packages", Side: wrote, Before: pkg, By: core.SetByHand, Why: "from a start it stopped: Debian has no such package"}}},
				core.AddNotice{Notice: core.Notice{Kind: StopFixNoticeKind, SpaceID: sp.ID, Info: true, Title: pkg + " is out of " + sp.Name + "'s packages", Body: body + ".", Until: now.Add(core.NetworkUndoFor)}})
		})
	})
}

func removeStopPackage(a *App, root, pkg string) (core.ChangeSide, error) {
	f, err := spacefile.Read(a.Files, root)
	if err != nil {
		return core.SideTeam, err
	}
	layer, side, list := spacefile.Project, core.SideTeam, f.Project.Sandbox.Packages
	if f.Mine["packages"] {
		layer, side, list = spacefile.Mine, core.SideYou, f.Sandbox.Packages
	}
	left := slices.DeleteFunc(slices.Clone(list), func(p string) bool { return p == pkg })
	return side, spacefile.SetSandbox(a.Files, root, layer, core.Sandbox{Packages: left}, []string{spacefile.KeyPackages})
}
