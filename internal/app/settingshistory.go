package app

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type changeBy struct {
	by                      core.SetBy
	agent                   string
	pane                    core.ID
	why                     string
	undoes                  core.ID
	proposed, proposedLabel string
	added                   bool
}

func (a *App) actAs(by changeBy) (restore func()) {
	prev := a.changeBy
	a.changeBy = &by
	return func() { a.changeBy = prev }
}

func (a *App) changeByNow() changeBy {
	if a.changeBy != nil {
		return *a.changeBy
	}
	return changeBy{by: core.SetByHand}
}

func (a *App) cardBy(sc toolScope, it core.ApprovalItem) changeBy {
	if a.changeBy != nil && a.changeBy.by == core.SetByConciergeAtOnce {
		return *a.changeBy
	}
	by := changeBy{by: core.SetByConcierge, why: it.Param("why")}
	if sc.pane != "" && sc.pane != core.CallerConcierge {
		by.by, by.pane = core.SetByAgent, sc.pane
		if ag, ok := a.State.AgentForPane(sc.pane); ok {
			by.agent = ag.Name
		}
		return by
	}
	if it.ByUser && it.Kind == core.KindChangeSetting {
		by.by, by.added = core.SetByYouInProposal, true
		return by
	}
	if proposed, ok := it.Proposed[core.ChangeParamValue]; ok && it.Kind == core.KindChangeSetting {
		ch, _ := core.SettingChangeOf(it)
		by.by, by.proposed, by.proposedLabel = core.SetByYouInProposal, proposed, valueLabelOf(ch, proposed)
	}
	return by
}

func valueLabelOf(ch core.SettingChange, v string) string {
	if ch.ThisMac() {
		if r, ok := appsettings.Find(ch.Key); ok {
			return r.ValueLabel(v)
		}
		return v
	}
	if r, ok := spacesettings.Find(ch.Key); ok {
		return r.ValueLabel(v)
	}
	return v
}

type historyRead struct {
	app    map[string]string
	spaces map[core.ID]spaceSides
}

type spaceSides struct {
	team, you map[string]string
}

func (a *App) historyBefore(cmd core.Command) historyRead {
	if !appsettings.Writes(cmd) {
		return historyRead{}
	}
	return historyRead{app: appsettings.Values(a.State)}
}

func (a *App) spacesBefore(h *historyRead, events []core.Event) {
	for _, e := range events {
		sp, ok := a.spaceWritten(e)
		if !ok {
			continue
		}
		if h.spaces == nil {
			h.spaces = map[core.ID]spaceSides{}
		}
		if _, read := h.spaces[sp.ID]; !read {
			h.spaces[sp.ID] = sidesOf(a.SpaceSettings(sp.Path))
		}
	}
}

func (a *App) spaceWritten(e core.Event) (core.Space, bool) {
	var id core.ID
	var path string
	switch ev := e.(type) {
	case core.SpaceSandboxChanged:
		if ev.FromFile {
			return core.Space{}, false
		}
		id = ev.SpaceID
	case core.SpaceAccountChanged:
		id = ev.SpaceID
	case core.SpaceRunChanged:
		id = ev.SpaceID
	case core.SpaceLookChanged:
		id = ev.SpaceID
	case core.SpaceSettingRemoveRequested:
		id = ev.SpaceID
	case core.SpaceWorktreeSaveRequested:
		path = ev.Path
	case core.SpaceConfigSaveRequested:
		path = ev.Path
	case core.SpaceReviewEditRequested:
		path = ev.Path
	case core.SpaceReviewEditsRequested:
		path = ev.Path
	default:
		return core.Space{}, false
	}
	if id != "" {
		sp, ok := a.State.Space(id)
		return sp, ok && sp.Path != ""
	}
	dir := expandPath(a.Files, path)
	i := slices.IndexFunc(a.State.Spaces, func(sp core.Space) bool { return sp.Path != "" && expandPath(a.Files, sp.Path) == dir })
	if i < 0 {
		return core.Space{}, false
	}
	return a.State.Spaces[i], true
}

func sidesOf(s *spacesettings.Space) spaceSides {
	team, you := s.Sides()
	return spaceSides{team: team, you: you}
}

func readSides(fsys files.FS, root string) spaceSides {
	return sidesOf(spacesettings.Read(fsys, expandPath(fsys, root), nil, nil))
}

func (a *App) recordAround(now time.Time, sp core.Space) (record func()) {
	was := sidesOf(a.SpaceSettings(sp.Path))
	return func() {
		a.keepChanges(now, a.changeByNow(), sideChanges(sp, was, readSides(a.Files, sp.Path)))
	}
}

func (a *App) recordWritten(now time.Time, id core.ID, by changeBy, was, written spaceSides) {
	if sp, ok := a.State.Space(id); ok {
		a.keepChanges(now, by, sideChanges(sp, was, written))
	}
}

func (a *App) recordHistory(now time.Time, before historyRead, events []core.Event) {
	var changes []core.SettingsChange
	for _, e := range events {
		if m, ok := e.(core.SettingsChangeMade); ok {
			changes = append(changes, m.Change)
		}
	}
	if before.app != nil {
		changes = append(changes, appChanges(a.State, before.app, appsettings.Values(a.State))...)
	}
	for _, id := range slices.Sorted(maps.Keys(before.spaces)) {
		if sp, ok := a.State.Space(id); ok {
			changes = append(changes, sideChanges(sp, before.spaces[id], readSides(a.Files, sp.Path))...)
		}
	}
	a.keepChanges(now, a.changeByNow(), changes)
}

func (a *App) keepChanges(now time.Time, by changeBy, changes []core.SettingsChange) {
	if len(changes) == 0 {
		return
	}
	for i := range changes {
		c := &changes[i]
		if c.By == "" || c.By == core.SetByYou && by.by != core.SetByHand {
			c.By, c.Agent, c.Pane, c.Why, c.Undoes = by.by, by.agent, by.pane, by.why, by.undoes
			c.Proposed, c.ProposedLabel, c.Added = by.proposed, by.proposedLabel, by.added
		}
	}
	a.countSpaceFiles(changes)
	a.apply(now, core.RecordSettingsChanges{Changes: changes})
}

func (a *App) countSpaceFiles(changes []core.SettingsChange) {
	written := map[core.ID]bool{}
	for _, c := range changes {
		if c.SpaceID != "" && (c.Side == core.SideTeam || c.Side == core.SideYou) && c.By != core.SetByTeam {
			written[c.SpaceID] = true
		}
	}
	for range written {
		a.count(func(u *reportpb.Usage) { u.Spaces.SettingsFileChanged++ })
	}
}

func sideChanges(sp core.Space, was, now spaceSides) []core.SettingsChange {
	return append(spaceChanges(sp, core.SideTeam, was.team, now.team), spaceChanges(sp, core.SideYou, was.you, now.you)...)
}

func appChanges(s *core.State, was, now map[string]string) []core.SettingsChange {
	var keys []string
	for k, v := range now {
		if was[k] != v {
			keys = append(keys, k)
		}
	}
	for k, v := range was {
		if _, ok := now[k]; ok {
			continue
		}
		if cleared, ok := appsettings.Cleared(s, k); ok && cleared != v {
			now = maps.Clone(now)
			now[k] = cleared
			keys = append(keys, k)
		}
	}
	if slices.Contains(keys, "keymap.preset") {
		keys = slices.DeleteFunc(keys, func(k string) bool { return strings.HasPrefix(k, "keymap.shortcuts.") })
	}
	order := func(k string) int {
		r, _ := appsettings.Find(k)
		return slices.IndexFunc(appsettings.Rows, func(x appsettings.Row) bool { return x.Key == r.Key })
	}
	slices.SortFunc(keys, func(x, y string) int {
		if d := order(x) - order(y); d != 0 {
			return d
		}
		return strings.Compare(x, y)
	})
	out := make([]core.SettingsChange, 0, len(keys))
	for _, k := range keys {
		r, _ := appsettings.Find(k)
		out = append(out, core.SettingsChange{Kind: core.ChangeOfSetting, Key: k, Label: appsettings.NameOn(s, k),
			Before: was[k], After: now[k], BeforeLabel: r.ValueLabel(was[k]), AfterLabel: r.ValueLabel(now[k])})
	}
	return out
}

func spaceChanges(sp core.Space, side core.ChangeSide, was, now map[string]string) []core.SettingsChange {
	var out []core.SettingsChange
	for _, c := range spacesettings.Diff(was, now) {
		out = append(out, core.SettingsChange{Kind: core.SpaceRowKind(c.Key), SpaceID: sp.ID, SpaceName: sp.Name, Key: c.Key,
			Label: spacesettings.Name(c.Key), Side: side, Before: c.Was, After: c.Now, BeforeLabel: sideWords(c.Key, c.Was), AfterLabel: sideWords(c.Key, c.Now)})
	}
	return out
}

func sideWords(key, text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	if r, ok := spacesettings.Find(key); ok {
		return r.ValueLabel(text)
	}
	return text
}

func (a *App) undoChange(now time.Time, ch core.SettingsChange) {
	if ch.By == core.SetByItself {
		restore := a.actAs(changeBy{by: core.SetByUndo, undoes: ch.ID})
		err := a.undoMovedByItself(now, ch)
		restore()
		if err != nil {
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't undo " + ch.Label, Body: errSentence(err)}})
		}
		return
	}
	if core.IsForwardKey(ch.Key) {
		restore := a.actAs(changeBy{by: core.SetByUndo, undoes: ch.ID})
		err := a.undoForward(ch)
		restore()
		if err != nil {
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't undo " + ch.Label, Body: errSentence(err)}})
		}
		return
	}
	cmd, err := a.undoCommand(now, ch)
	if err == nil {
		restore := a.actAs(changeBy{by: core.SetByUndo, undoes: ch.ID})
		err = a.Dispatch(now, cmd)
		restore()
	}
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't undo " + ch.Label, Body: errSentence(err)}})
	}
}

func (a *App) undoCommand(now time.Time, ch core.SettingsChange) (core.Command, error) {
	switch {
	case ch.Grant != nil && ch.After == "":
		return core.RestoreGrant{Grant: *ch.Grant, At: now}, nil
	case ch.Shell != nil && ch.After == "":
		return core.RestoreShellGrant{Grant: *ch.Shell}, nil
	case ch.Grant != nil:
		return core.RevokeGrant{Grant: *ch.Grant, At: now}, nil
	case ch.Shell != nil:
		return core.RevokeShellGrant{AgentID: ch.Shell.AgentID, PaneID: ch.Shell.PaneID, Seq: ch.Shell.Seq}, nil
	case ch.Kind == core.ChangeOfSpace && ch.Key == core.SpaceKeyName:
		return core.RenameSpace{ID: ch.SpaceID, Name: ch.Before}, nil
	case ch.ThisMac():
		r, ok := appsettings.Find(ch.Key)
		if !ok {
			return nil, errors.New(ch.Key + " is no longer a setting")
		}
		return r.Set(a.State, ch.Key, ch.Before)
	case ch.Side == core.SideTeam || ch.Side == core.SideYou:
		team := ch.Side == core.SideTeam
		if ch.Before == "" {
			return core.RemoveSpaceSetting{SpaceID: ch.SpaceID, Key: ch.Key, Team: team}, nil
		}
		return core.WriteSpaceSetting{SpaceID: ch.SpaceID, Key: ch.Key, Text: ch.Before, Team: team}, nil
	}
	return nil, errors.New(ch.UndoWhy())
}
