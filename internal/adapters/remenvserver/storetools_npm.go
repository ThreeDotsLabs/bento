package remenvserver

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

const npmRegistry = "registry.npmjs.org"

func npmScriptsAllowed(lock tools.Lock, names, allowed []string) error {
	var refused []string
	for _, n := range names {
		e := lock[n]
		if tools.FromNpm(n, e) && e.Graph != nil && e.Graph.Script != "" && !slices.Contains(allowed, n) {
			refused = append(refused, n)
		}
	}
	if len(refused) > 0 {
		return fmt.Errorf("the install script of %s wasn't allowed on the Mac: nothing of it is installed", strings.Join(refused, ", "))
	}
	return nil
}
