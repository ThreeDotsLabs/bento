package core

import (
	"path"
	"slices"
	"strings"
)

const PaneLogs PaneKind = "logs"

var ComposeOps = []string{"up", "stop", "kill", "down", "start", "restart"}

type ComposeAction struct {
	WorktreeID ID
	File       string
	Service    string
	Op         string
}

type SetComposeProfiles struct {
	WorktreeID ID
	File       string
	Profiles   []string
}

type SetComposeHidden struct {
	WorktreeID ID
	File       string
	Hidden     bool
}

type OpenComposeLogs struct {
	WorktreeID ID
	File       string
	Service    string
	Pin        bool
}

type PinLogsTab struct{ TabID ID }

func (ComposeAction) isCommand()      {}
func (SetComposeProfiles) isCommand() {}
func (SetComposeHidden) isCommand()   {}
func (OpenComposeLogs) isCommand()    {}
func (PinLogsTab) isCommand()         {}

type ComposeRequested struct {
	WorktreeID ID
	File       string
	Service    string
	Op         string
}

type ComposeProfilesRequested struct {
	WorktreeID ID
	Path       string
	File       string
	Profiles   []string
}

type ComposeHiddenRequested struct {
	WorktreeID ID
	Path       string
	File       string
	Hidden     bool
}

type LogsRetargeted struct {
	WorktreeID ID
	PaneID     ID
}

func (ComposeRequested) isEvent()         {}
func (ComposeProfilesRequested) isEvent() {}
func (ComposeHiddenRequested) isEvent()   {}
func (LogsRetargeted) isEvent()           {}

func ComposeLogsTitle(file, service string) string {
	switch dir := path.Dir(file); {
	case service != "":
		return service + " logs"
	case dir != "." && dir != "/":
		return path.Base(dir) + " logs"
	}
	return "compose logs"
}

func logsTabOf(wt *Worktree, file, service string) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() != PaneLogs {
			continue
		}
		if p := t.only(); p.Compose == file && p.Service == service {
			return t
		}
	}
	return nil
}

func previewLogsTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneLogs && !t.only().Pinned {
			return t
		}
	}
	return nil
}

func (a *applier) applyCompose(cmd Command) error {
	switch c := cmd.(type) {
	case ComposeAction:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		file, err := composeFile(c.File)
		if err != nil {
			return err
		}
		if !slices.Contains(ComposeOps, c.Op) {
			return ValidationError{"unknown compose operation " + c.Op}
		}
		a.emit(ComposeRequested{WorktreeID: wt.ID, File: file, Service: strings.TrimSpace(c.Service), Op: c.Op})
		return nil
	case SetComposeProfiles:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		file, err := composeFile(c.File)
		if err != nil {
			return err
		}
		var profiles []string
		for _, p := range c.Profiles {
			if p = strings.TrimSpace(p); p != "" && !slices.Contains(profiles, p) {
				profiles = append(profiles, p)
			}
		}
		slices.Sort(profiles)
		a.emit(ComposeProfilesRequested{WorktreeID: wt.ID, Path: sp.Path, File: file, Profiles: profiles})
		return nil
	case SetComposeHidden:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		file, err := composeFile(c.File)
		if err != nil {
			return err
		}
		a.emit(ComposeHiddenRequested{WorktreeID: wt.ID, Path: sp.Path, File: file, Hidden: c.Hidden})
		return nil
	case PinLogsTab:
		_, _, t := a.s.tab(c.TabID)
		if t == nil || t.Kind() != PaneLogs {
			return NotFoundError{"logs tab", c.TabID}
		}
		t.only().Pinned = true
		return nil
	case OpenComposeLogs:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.Removing {
			return ValidationError{"the worktree is being removed"}
		}
		if wt.Gone {
			return ValidationError{goneWhy}
		}
		file, err := composeFile(c.File)
		if err != nil {
			return err
		}
		service := strings.TrimSpace(c.Service)
		if t := logsTabOf(wt, file, service); t != nil {
			if c.Pin {
				t.only().Pinned = true
			}
			a.setSelection(sp.ID, wt.ID, t.ID)
			return nil
		}
		if t := previewLogsTabOf(wt); t != nil && !c.Pin {
			p := t.only()
			p.Compose, p.Service = file, service
			t.Title, t.Renamed = ComposeLogsTitle(file, service), false
			a.emit(LogsRetargeted{WorktreeID: wt.ID, PaneID: p.ID})
			a.setSelection(sp.ID, wt.ID, t.ID)
			return nil
		}
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: ComposeLogsTitle(file, service)}, PaneLogs, "", "")
		t := &wt.Tabs[len(wt.Tabs)-1]
		p := t.only()
		p.Compose, p.Service, p.Pinned = file, service, c.Pin
		a.visitRecent(t.ID)
		a.noteNav(t.ID, false)
		return nil
	}
	return ErrUnknownCommand
}

func composeFile(file string) (string, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		return "", ValidationError{"no compose file"}
	}
	clean := path.Clean(strings.ReplaceAll(file, `\`, "/"))
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ValidationError{"a compose file is a path inside the worktree"}
	}
	return clean, nil
}
