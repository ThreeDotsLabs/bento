package shipview

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func TeamFrom(c core.TeamCommit, now time.Time) string {
	switch {
	case c.Subject == "not committed" && c.Hash == "":
		return "not committed, in the main checkout"
	case c.Hash == "":
		return ""
	}
	var parts []string
	if c.By != "" {
		parts = append(parts, c.By)
	}
	parts = append(parts, c.Hash)
	if !c.When.IsZero() {
		parts = append(parts, uiview.Ago(now, c.When))
	}
	return strings.Join(parts, ", ")
}

func ChangeValue(text string) string {
	if strings.TrimSpace(text) == "" {
		return "—"
	}
	return text
}

func TeamWaitWords(cs []core.TeamChange) string {
	var rows, scripts []string
	for _, c := range cs {
		if c.Script {
			what := "a changed script on your Mac"
			if c.Was == "" {
				what = "a new script on your Mac"
			}
			scripts = append(scripts, what)
			continue
		}
		rows = append(rows, c.Label+" → "+ChangeValue(c.Now))
	}
	if len(scripts) > 1 {
		scripts = []string{fmt.Sprintf("%d scripts on your Mac", len(scripts))}
	}
	all := append(rows, scripts...)
	switch len(all) {
	case 0:
		return ""
	case 1:
		return all[0]
	}
	return strings.Join(all[:len(all)-1], ", ") + ", and " + all[len(all)-1]
}

func TeamChangeMeans(c core.TeamChange) string {
	reach := ""
	if r, ok := spacesettings.Find(c.Key); ok {
		reach = r.EffectOf(c.Was, c.Now).Line()
	}
	what := "looser"
	switch {
	case c.Script && c.Now == "":
		what = "removed"
	case c.Script && c.Was == "":
		what = "new: runs on your Mac, as you, outside any sandbox"
	case c.Script:
		what = "a new text: runs on your Mac, as you, outside any sandbox"
	case c.Key == "agent.command" && c.Now != "" && !c.Looser:
		what = "a new text: runs in the space's sandbox; it asks before it runs on your Mac"
	case !c.Looser:
		what = "tighter or neutral"
	}
	if reach == "" {
		return what
	}
	return what + " · " + reach
}

func TeamAskTitle(space string, cs []core.TeamChange) string {
	var rows, scripts []string
	for _, c := range cs {
		if c.Script {
			if c.Now != "" {
				scripts = append(scripts, c.Now)
			}
			continue
		}
		rows = append(rows, teamRowPhrase(c))
	}
	run := ""
	switch len(scripts) {
	case 0:
	case 1:
		run = scripts[0] + " to run on your Mac"
	default:
		run = fmt.Sprintf("%d scripts to run on your Mac", len(scripts))
	}
	head := "The team's " + spacefile.SharedName + " wants "
	switch {
	case len(rows) == 0 && run != "":
		return head + run + ", for " + space
	case len(rows) == 0:
		return head + "to change " + space
	}
	title := head + "agents in " + space + " " + andWords(rows)
	if run != "" {
		title += ", and " + run
	}
	return title
}

func teamRowPhrase(c core.TeamChange) string {
	now := strings.TrimSpace(c.Now)
	switch {
	case c.Key == "sandbox.network" && now == "host":
		return "on the host network"
	case c.Key == "sandbox.network" && now == "open":
		return "on the open network"
	case now == "":
		return "without " + lowerFirst(c.Label)
	}
	return "with " + lowerFirst(c.Label) + " " + now
}

func andWords(ws []string) string {
	switch len(ws) {
	case 0:
		return ""
	case 1:
		return ws[0]
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " and " + ws[len(ws)-1]
}

func lowerFirst(s string) string {
	if len(s) > 1 && unicode.IsUpper(rune(s[0])) && unicode.IsUpper(rune(s[1])) {
		return s
	}
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
