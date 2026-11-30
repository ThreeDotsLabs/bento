package analytics

import (
	"cmp"
	"maps"
	"slices"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportnames"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

type counts struct {
	by         [actors]*reportpb.Usage
	actions    *reportpb.Actions
	timings    *reportpb.Timings
	onboarding *reportpb.Onboarding
	languages  [lists]map[reportpb.Language]uint32
	unnamed    map[place]bool
	bugs       map[place]uint32
	crashes    []*reportpb.Crash
}

const (
	listEdited = iota
	listCommitted
	listReviewed
	lists
)

func newCounts() *counts {
	c := &counts{
		actions:    &reportpb.Actions{},
		timings:    &reportpb.Timings{},
		onboarding: &reportpb.Onboarding{},
		unnamed:    map[place]bool{},
		bugs:       map[place]uint32{},
	}
	for i := range c.by {
		c.by[i] = &reportpb.Usage{}
		fill(c.by[i].ProtoReflect())
	}
	fill(c.actions.ProtoReflect())
	fill(c.timings.ProtoReflect())
	for i := range c.languages {
		c.languages[i] = map[reportpb.Language]uint32{}
	}
	return c
}

func (c *counts) actionUse(a keymap.Action) *reportpb.ActionUse {
	info, ok := keymap.Lookup(a)
	if !ok {
		return nil
	}
	groupField, actionField, ok := reportnames.Action(info.Group, string(info.ID), info.Label)
	if !ok {
		return nil
	}
	actions := c.actions.ProtoReflect()
	group := actions.Descriptor().Fields().ByName(protoreflect.Name(groupField))
	if group == nil {
		return nil
	}
	m := actions.Get(group).Message()
	field := m.Descriptor().Fields().ByName(protoreflect.Name(actionField))
	if field == nil {
		return nil
	}
	use, _ := m.Get(field).Message().Interface().(*reportpb.ActionUse)
	return use
}

func (c *counts) into(rep *reportpb.Report) {
	rep.ByYou, rep.ByConcierge, rep.ByAgents, rep.ByBento = c.by[You-1], c.by[Concierge-1], c.by[Agents-1], c.by[Bento-1]
	rep.Actions = c.actions
	rep.Timings = c.timings
	rep.Onboarding = c.onboarding
	rep.Languages = &reportpb.Languages{
		Edited:    languageFiles(c.languages[listEdited]),
		Committed: languageFiles(c.languages[listCommitted]),
		Reviewed:  languageFiles(c.languages[listReviewed]),
	}
	var problems reportpb.BentoProblems
	for _, p := range sortedPlaces(c.unnamed) {
		problems.UnnamedFailures = append(problems.UnnamedFailures, p.proto())
	}
	for _, p := range sortedPlaces(c.bugs) {
		problems.Bugs = append(problems.Bugs, &reportpb.Bug{At: p.proto(), Times: c.bugs[p]})
	}
	problems.Crashes = c.crashes
	rep.BentoProblems = &problems
	prune(rep.ProtoReflect())
}

func languageFiles(byLanguage map[reportpb.Language]uint32) []*reportpb.LanguageFiles {
	var out []*reportpb.LanguageFiles
	for _, l := range slices.Sorted(maps.Keys(byLanguage)) {
		out = append(out, &reportpb.LanguageFiles{Language: l, Files: byLanguage[l]})
	}
	return out
}

func sortedPlaces[V any](m map[place]V) []place {
	return slices.SortedFunc(maps.Keys(m), func(a, b place) int {
		return cmp.Or(cmp.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
	})
}
