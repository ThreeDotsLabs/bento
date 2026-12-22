package shipview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SpaceSetting struct {
	ID, Label, Value, Reach string
	Caution                 bool
}

func SpaceSettings(it core.ApprovalItem) []SpaceSetting {
	runs, _ := core.SandboxOfRuns(it.Param(core.UseParamRuns))
	var wide, rest, last []SpaceSetting
	var tools []string
	for _, ch := range core.NewSpaceSettings(it) {
		value := uiview.ListWords(kit.CmpOr(ch.ValueLabel, ch.Value))
		l := SpaceSetting{ID: ch.Key, Label: ch.Label, Value: value}
		switch {
		case ch.WidensNewSpace():
			l.Caution, l.Reach = true, newSpaceReach(ch, runs)
			wide = append(wide, l)
		case strings.HasPrefix(ch.Key, "tools."):
			parts := spacefile.SplitPath(ch.Key)
			tools = append(tools, strings.Join(parts[1:], ".")+" "+value)
		case ch.Key == "packages":
			last = append(last, l)
		default:
			rest = append(rest, l)
		}
	}
	if len(tools) > 0 {
		rest = append(rest, SpaceSetting{ID: "tools", Label: "Tools", Value: strings.Join(tools, ", ")})
	}
	return append(append(wide, rest...), last...)
}

func newSpaceReach(ch core.SettingChange, runs core.SandboxType) string {
	sb := core.Sandbox{Type: runs}
	switch ch.Key {
	case "sandbox.docker":
		sb.Docker = core.DockerSocket
	case "sandbox.network":
		sb.Network, _ = spacefile.NetworkOf(ch.Value)
	}
	for _, l := range sandbox.Loosenings(sb, "") {
		if _, after, ok := strings.Cut(l.Line, ": "); ok {
			return uiview.UpperFirst(after)
		}
	}
	return uiview.UpperFirst(ch.LetsShort)
}
