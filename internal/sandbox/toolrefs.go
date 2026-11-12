package sandbox

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

var toolRef = regexp.MustCompile(`\{\{\s*tool\.([A-Za-z0-9._-]+)\s*\}\}`)

func ExpandTools(v string, at map[string]string) string {
	return toolRef.ReplaceAllStringFunc(v, func(m string) string {
		if p, ok := at[toolRef.FindStringSubmatch(m)[1]]; ok {
			return p
		}
		return m
	})
}

func ToolRefsMissing(env []core.EnvVar, at map[string]string) error {
	var bad []string
	for _, e := range env {
		for _, m := range toolRef.FindAllStringSubmatch(e.Value, -1) {
			if _, ok := at[m[1]]; !ok {
				bad = append(bad, e.Name+" uses {{ tool."+m[1]+" }}")
			}
		}
	}
	if len(bad) == 0 {
		return nil
	}
	slices.Sort(bad)
	return fmt.Errorf("%s, which isn't one of the space's tools", strings.Join(bad, "; "))
}
