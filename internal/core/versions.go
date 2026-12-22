package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

var MacVersion = semver.Version{Major: 1, Minor: 1}

type ChangeFor int

const (
	ForAgents ChangeFor = iota + 1
	ForShells
	ForAll
)

func (f ChangeFor) Reaches(who ChangeFor) bool {
	return f == ForAll || f == who
}

type Change struct {
	Version semver.Version `json:"version"`
	For     ChangeFor      `json:"for"`
	Outside bool           `json:"outside,omitempty"`
	Words   string         `json:"words"`
	Without string         `json:"without,omitempty"`
}

var RemEnvChanges = []Change{
	{Version: semver.Revision(51), For: ForAgents, Words: "claude-artifacts and connectors"},
	{Version: semver.Version{Major: 1, Minor: 1}, For: ForAgents, Words: "each part of the sandbox's network"},
	{Version: semver.Version{Major: 1, Minor: 2}, For: ForAgents, Words: "OpenCode with the space's environment, setup and gateway models"},
	{Version: semver.Version{Major: 1, Minor: 3}, For: ForShells, Words: "codex and opencode typed in a shell as bento's agents"},
	{Version: semver.Version{Major: 1, Minor: 4}, For: ForAgents, Words: "OpenCode Zen and Go on the remote environment's own OpenCode sign-in"},
}

var MacChanges = []Change{
	{Version: semver.Version{Major: 1, Minor: 1}, For: ForAgents, Outside: true, Words: "MCP sign-ins with your own app through bento"},
}

type MacVersionSaid struct {
	App     string         `json:"app,omitempty"`
	Version semver.Version `json:"version"`
	Changes []Change       `json:"changes,omitempty"`
}

func SayMacVersion(app string) string {
	b, _ := json.Marshal(MacVersionSaid{App: app, Version: MacVersion, Changes: MacChanges})
	return string(b) + "\n"
}

func ReadMacVersion(out []byte) (MacVersionSaid, error) {
	var m MacVersionSaid
	if err := json.Unmarshal(out, &m); err != nil {
		return MacVersionSaid{}, fmt.Errorf("its answer to --mac-version doesn't read: %w", err)
	}
	if m.Version.IsZero() {
		return MacVersionSaid{}, errors.New("it said no version to --mac-version")
	}
	return m, nil
}

func ChangesOf(remEnv ID) []Change {
	if remEnv != "" {
		return RemEnvChanges
	}
	return MacChanges
}

func Lacks(table []Change, started, now semver.Version, who ChangeFor) []Change {
	if started.IsZero() {
		return nil
	}
	var lacks []Change
	for _, c := range table {
		if started.Less(c.Version) && !now.Less(c.Version) && c.For.Reaches(who) {
			lacks = append(lacks, c)
		}
	}
	return lacks
}

func ChangeWords(changes []Change) string {
	words := make([]string, 0, len(changes))
	for _, c := range changes {
		if !slices.Contains(words, c.Words) {
			words = append(words, c.Words)
		}
	}
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

type PlaceVersion struct {
	Place   ID             `json:"place,omitempty"`
	Version semver.Version `json:"version"`
	Where   StartedWhere   `json:"where,omitempty"`
}

type StartedWhere string

const (
	StartedInContainer StartedWhere = "container"
	StartedOutside     StartedWhere = "outside"
)

func withoutOutside(table []Change) []Change {
	return slices.DeleteFunc(slices.Clone(table), func(c Change) bool { return c.Outside })
}

type SetPaneStartedUnder struct {
	PaneID  ID
	Version semver.Version
	Typed   bool
}

func (SetPaneStartedUnder) isCommand() {}

func (s *State) placeVersion(pane ID) PlaceVersion {
	place := s.placeOfPane(pane)
	if place == "" {
		return PlaceVersion{Version: MacVersion}
	}
	pv := PlaceVersion{Place: place}
	if h := s.remEnv(place); h != nil {
		pv.Version = h.ServerVersion()
	}
	return pv
}

func (s *State) placeOfPane(pane ID) ID {
	if at, ok := s.idxPane(pane); ok {
		return s.Spaces[at.sp].Worktrees[at.wt].RemEnv
	}
	return ""
}

func (a *applier) applyVersions(cmd Command) error {
	switch c := cmd.(type) {
	case SetPaneStartedUnder:
		p := a.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		pv := a.s.placeVersion(c.PaneID)
		if !c.Version.IsZero() {
			pv.Version = c.Version
		}
		if pv.Place == "" {
			pv.Where = StartedOutside
			if p.Sandbox.Type.Containers() && !p.Sandbox.Unsandboxed {
				pv.Where = StartedInContainer
			}
		}
		p.MCPLacks = nil
		at := &p.StartedUnder
		if c.Typed {
			at = &p.TypedUnder
		}
		if *at != pv {
			*at = pv
			a.emit(PaneChanged{c.PaneID})
		}
		for i := range a.s.Rolling {
			r := &a.s.Rolling[i]
			r.Restarting = slices.DeleteFunc(r.Restarting, func(x ID) bool { return x == c.PaneID })
		}
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) upgradeStartedUnder() {
	for i := range s.Agents {
		ag := &s.Agents[i]
		if ag.OldStartedUnder == 0 {
			continue
		}
		if p := s.pane(ag.PaneID); p != nil && p.StartedUnder.Version.IsZero() {
			p.StartedUnder = PlaceVersion{Place: s.placeOfPane(ag.PaneID), Version: semver.Revision(ag.OldStartedUnder)}
		}
		ag.OldStartedUnder = 0
	}
}
