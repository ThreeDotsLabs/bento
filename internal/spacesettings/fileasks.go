package spacesettings

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func FileAsks(old, now []byte, mine bool) []core.TeamChange {
	in := InTeam
	if mine {
		in = InYou
	}
	var out []core.TeamChange
	for _, c := range Diff(layerValues(old, in), layerValues(now, in)) {
		if ClassOf(c.Key) == NeverAsks || c.Direction != Looser {
			continue
		}
		r, ok := Find(c.Key)
		out = append(out, core.TeamChange{Key: c.Key, Label: Name(c.Key), Was: c.Was, Now: c.Now, Script: ok && r.Script(), Looser: true})
	}
	return out
}

func layerValues(text []byte, in Files) map[string]string {
	out := fileValues(text, in)
	doc := spacefile.ParseDoc(text)
	for _, k := range RowlessKeys {
		for key, at := range doc.Lookup(k.Key) {
			out[key] = valueText(at.Text)
		}
	}
	return out
}

func FileAsksWords(space string, cs []core.TeamChange, sb core.SandboxType) string {
	if len(cs) == 0 {
		return ""
	}
	n := PromptGroupCounts(cs, sb)
	var parts []string
	for _, g := range PromptGroups {
		k := n[g]
		if k == 0 {
			continue
		}
		switch g {
		case GroupRuns:
			parts = append(parts, counted(k, "command", "commands")+" on your Mac, as you")
		case GroupReads:
			parts = append(parts, counted(k, "thing", "things")+" read from your Mac")
		case GroupSends:
			parts = append(parts, counted(k, "thing", "things")+" sent from your Mac")
		case GroupPast:
			parts = append(parts, counted(k, "way", "ways")+" past "+SandboxPhrase(sb))
		default:
			parts = append(parts, counted(k, "thing", "things")+" built for agents in "+space)
		}
	}
	return "Approve allows, as written, for every agent of " + space + ": " + strings.Join(parts, "; ")
}
