package appsettings

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const whileKey = "usage.while"

func WhileValue(percent int, until time.Time) string {
	return fmt.Sprintf("%d%% until %s", percent, until.Format(time.RFC3339))
}

func ParseWhile(v string) (percent int, until time.Time, none bool, err error) {
	v = strings.TrimSpace(v)
	if v == "" || strings.EqualFold(v, "none") {
		return 0, time.Time{}, true, nil
	}
	how := fmt.Errorf("%q is no budget for a while: say a percent of a week and when it ends, as \"10%% until 2026-11-15T08:00:00+01:00\"", v)
	part, at, ok := strings.Cut(v, "until")
	if !ok {
		return 0, time.Time{}, false, how
	}
	n, aerr := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(part), "%")))
	if aerr != nil {
		return 0, time.Time{}, false, how
	}
	if n < 1 || n > 100 {
		return 0, time.Time{}, false, fmt.Errorf("a budget for a while is between 1 and 100%% of a week, not %d%%", n)
	}
	until, terr := time.Parse(time.RFC3339, strings.TrimSpace(at))
	if terr != nil {
		return 0, time.Time{}, false, how
	}
	return n, until, false, nil
}

func whileTighter(_ Row, old, new string) Direction {
	_, _, oNone, oErr := ParseWhile(old)
	_, _, nNone, nErr := ParseWhile(new)
	switch {
	case oErr != nil || nErr != nil:
		return looser
	case oNone && nNone:
		return neutralDir
	case oNone:
		return tighter
	}
	return looser
}

func whileRows() []Row {
	return []Row{
		{Key: whileKey, Page: pageUsage, Label: "A budget for a while",
			Help: "What all agents together may use of a week on each account until a time, counted from when it starts: \"10% until 2026-11-15T08:00:00+01:00\" starts one, empty ends the one that runs. One at a time; reached on an account, every agent on it is held and one ask waits for the user.",
			Type: Text, Effect: AtOnce, change: whileTighter,
			get: func(s *core.State, _ string) string {
				if s.While == nil {
					return ""
				}
				return WhileValue(s.While.Percent, s.While.Until)
			},
			set: func(_ *core.State, _, v string) (core.Command, error) {
				percent, until, none, err := ParseWhile(v)
				if err != nil {
					return nil, err
				}
				if none {
					return core.EndBudgetWhile{}, nil
				}
				return core.StartBudgetWhile{Until: until, Percent: percent}, nil
			}},
	}
}

func whileLets(old, new string, looser bool) Lets {
	percent, until, none, err := ParseWhile(new)
	switch {
	case err != nil || none:
		return say("every agent", "goes on, the ones the budget for a while holds too: nothing holds all agents together until a new one starts", "budgets and the rules on pace still hold")
	case looser:
		return say("every agent", fmt.Sprintf("goes on under a new budget for a while, %d%% of a week until %s, counted from now, in place of %s", percent, until.Format("Mon 15:04"), old), "budgets and the rules on pace still hold")
	}
	return say("bento", fmt.Sprintf("holds every agent of an account once all agents together used %d%% of a week on it, until %s, and asks you once for all of them", percent, until.Format("Mon 15:04")), "")
}
