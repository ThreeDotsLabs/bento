package restart

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const KeyBento = KeyCommand + ":bento"

func Meant(lacks []Lack, updated bool) []Lack {
	if updated {
		return lacks
	}
	return slices.DeleteFunc(slices.Clone(lacks), func(l Lack) bool { return l.Key == KeyBento })
}

const sentenceNames = 3

func Sentence(lacks []Lack, who string, account func(core.ID) string) string {
	seen := map[string]bool{}
	lacks = slices.DeleteFunc(slices.Clone(lacks), func(l Lack) bool {
		was := seen[l.Key]
		seen[l.Key] = true
		return was
	})
	after := " after " + who + " started."
	switch len(lacks) {
	case 0:
		return ""
	case 1:
		return lacks[0].happened(account) + after
	}
	names := make([]string, 0, len(lacks))
	for _, l := range lacks {
		names = append(names, l.name())
	}
	if over := len(names) - sentenceNames; over > 0 {
		more := " more settings"
		if over == 1 {
			more = " more setting"
		}
		names = append(names[:sentenceNames:sentenceNames], strconv.Itoa(over)+more)
	}
	return AndWords(names) + " changed" + after
}

func (l Lack) name() string {
	switch l.Key {
	case KeyCommand:
		return "the agent's command"
	case KeyBento:
		return "bento"
	case KeyAccount:
		return "the account"
	case "sandbox:Runs in":
		return "where it runs"
	}
	if strings.HasPrefix(l.Key, KeyCommand+":sandbox") {
		return "the sandbox's command"
	}
	return l.Label
}

func (l Lack) happened(account func(core.ID) string) string {
	name := capital(l.name())
	switch {
	case l.Key == KeyBento:
		return "bento was updated"
	case l.Key == KeyAccount:
		if to := account(core.ID(l.Now)); to != "" {
			return name + " changed to " + to
		}
		return name + " changed"
	case strings.HasPrefix(l.Key, "mcp:"):
		switch on := func(w string) bool { return w != "" && w != "off" && w != "not used" }; {
		case l.Now == "" || !on(l.Had) && on(l.Now):
			return l.Label + " was allowed"
		case on(l.Had) && !on(l.Now):
			return l.Label + " was turned off"
		}
		return l.Label + " changed"
	case l.Items, l.Now == "", strings.HasPrefix(l.Key, KeyCommand) && l.Key != KeyCommand+":analytics", l.Key == KeyEffort:
		return name + " changed"
	case strings.EqualFold(l.Now, "on"), strings.EqualFold(l.Now, "off"):
		return name + " was turned " + strings.ToLower(l.Now)
	}
	return name + " changed to " + strings.TrimSuffix(l.Now, " "+l.Label)
}

func capital(s string) string {
	for _, own := range []string{"the ", "where "} {
		if strings.HasPrefix(s, own) {
			return strings.ToUpper(s[:1]) + s[1:]
		}
	}
	return s
}
