package appsettings

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pageBeta = "Beta"

var betaWords = map[core.BetaFeature]struct{ help, on, off string }{
	core.BetaPrivateVM: {
		help: "Run agents in an isolated virtual machine with its own Docker. Turning off hides it from pickers; existing spaces keep it.",
		on:   "A space's agents in a virtual machine of its own, with its own Docker.",
		off:  "New spaces and pickers stop offering it; a space in one keeps it."},
}

func betaRows() []Row {
	out := make([]Row, 0, len(core.BetaFeatures))
	for _, f := range core.BetaFeatures {
		w := betaWords[f]
		r := switchRow(core.BetaKey(f), pageBeta, f.Name(), w.help, AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.Beta(f) },
			func(s *core.State, on bool) core.Command { return betaCommand(s.Settings, f, on) })
		r.AlwaysAsks = true
		r.cardLine = func(v string) string {
			if on, err := strconv.ParseBool(v); err == nil && !on {
				return w.off
			}
			return w.on
		}
		out = append(out, r)
	}
	return out
}

func betaCommand(st core.Settings, f core.BetaFeature, on bool) core.Command {
	return core.BetaSwitches(func(g core.BetaFeature) bool {
		if g == f {
			return on
		}
		return st.Beta(g)
	})
}
