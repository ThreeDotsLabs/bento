package appsettings

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const muteKey = "notifications.muted-until"

var muteLengths = map[string]time.Duration{"30m": 30 * time.Minute, "1h": time.Hour, "2h": 2 * time.Hour}

func muteRow() Row {
	cs := choices("off", "Not muted", "30m", "For 30 Minutes", "1h", "For 1 Hour", "2h", "For 2 Hours",
		"tomorrow", "Until Tomorrow", "no-end", "Until I Turn It Back On")
	values := (Row{Type: OneOf, Choices: cs}).Values()
	return Row{Key: muteKey, Page: pageNotifications, Label: "Mute",
		Help: "Holds back every sound, notice and system notification for a while, what came meanwhile waiting behind the bell: off, 30m, 1h or 2h from when it is made, tomorrow (8:00), no-end (until the user turns it back on), or an end such as 2026-11-15T08:00:00+01:00; while one holds it reads as its end.",
		Type: OneOf, Choices: cs, Effect: AtOnce, change: muteNeutral, words: muteWords,
		get: func(s *core.State, _ string) string {
			switch st := s.Settings; {
			case st.MuteNoEnd:
				return "no-end"
			case st.MutedUntil.IsZero():
				return "off"
			default:
				return st.MutedUntil.Local().Format(time.RFC3339)
			}
		},
		set: func(_ *core.State, _, v string) (core.Command, error) {
			if end, err := time.Parse(time.RFC3339, v); err == nil {
				return core.MuteNotifications{Until: end}, nil
			}
			w, err := oneOf(v, values)
			if err != nil {
				return nil, fmt.Errorf("%q is not one of %s, nor an end such as 2026-11-15T08:00:00+01:00", v, wordList(values))
			}
			switch w {
			case "off":
				return core.MuteNotifications{}, nil
			case "tomorrow":
				return core.MuteNotifications{Tomorrow: true}, nil
			case "no-end":
				return core.MuteNotifications{NoEnd: true}, nil
			}
			return core.MuteNotifications{For: muteLengths[w]}, nil
		}}
}

func muteWords(v string) (string, bool) {
	end, err := time.Parse(time.RFC3339, strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return "Until " + end.Local().Format("Jan 2, 15:04"), true
}

func muteNeutral(r Row, old, new string) Direction {
	for _, v := range []string{old, new} {
		if _, err := r.set(nil, r.Key, v); err != nil {
			return looser
		}
	}
	return neutralDir
}
