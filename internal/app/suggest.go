package app

import (
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

var SuggestionCounter = map[string]func(*reportpb.SuggestionsUsage) *reportpb.SuggestionCounts{
	core.SuggestKeyTip:            func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.KeyTip },
	core.SuggestKeysIntro:         func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.KeysIntro },
	core.SuggestStarAsk:           func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.StarAsk },
	core.SuggestFirstTask:         func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.FirstTask },
	core.SuggestFirstTaskInFolder: func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.FirstTask },
	core.SuggestBackground:        func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.BackgroundTask },
	core.SuggestMissedWait:        func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.MissedWait },
	core.SuggestSandbox:           func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.Sandbox },
	core.SuggestOverview:          func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.Overview },
	core.SuggestOverviewDeck:      func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.OverviewDeck },
	core.SuggestPR:                func(u *reportpb.SuggestionsUsage) *reportpb.SuggestionCounts { return u.PrSuggest },
}

func (a *App) countSuggestion(ev core.SuggestionCounted) {
	counts, ok := SuggestionCounter[ev.ID]
	if !ok {
		return
	}
	a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) {
		c := counts(u.Suggestions)
		switch ev.What {
		case core.SuggestionShown:
			c.Shown++
		case core.SuggestionActedOn:
			c.Acted++
		case core.SuggestionClosed:
			c.Closed++
		case core.SuggestionRetired:
			c.Retired++
		}
	})
}
