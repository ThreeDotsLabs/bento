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
			Help:      "Shared usage cap across all agents on an account until a set time.",
			AgentHelp: "Format: \"10% until 2026-11-15T08:00:00+01:00\" to start, empty to end. One active at a time; when reached, all agents on that account pause and ask once.",
			Type:      Text, Effect: AtOnce, change: whileTighter,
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
		return say("every agent", "resumes without the temporary shared budget (including agents it had paused)", "budgets and the rules on pace still hold")
	case looser:
		return say("every agent", fmt.Sprintf("continues under the new shared budget (%d%% of a week until %s, replacing %s)", percent, until.Format("Mon 15:04"), old), "budgets and the rules on pace still hold")
	}
	return say("bento", fmt.Sprintf("holds all agents on an account once they use %d%% of a week together until %s, and asks once for all", percent, until.Format("Mon 15:04")), "")
}
