package said

import (
	"regexp"
	"strings"
)

var miseSignOffs = []signOff{
	{name: "mise's verbose advice", line: regexp.MustCompile(`^(mise )?ERROR Run with --verbose`)},
	{name: "mise's version", line: regexp.MustCompile(`^(mise )?ERROR Version:`)},
}

var miseMarks = []mark{
	{name: "mise's ERROR", line: regexp.MustCompile(`^mise ERROR `), rank: specific, last: true},
}

func miseLevel(l string) string {
	if rest, ok := strings.CutPrefix(l, "mise ERROR "); ok {
		return rest
	}
	return l
}
