package fuzzy

import (
	"regexp"
	"strconv"
)

var lineSuffix = regexp.MustCompile(`^(.*?)(?::(\d+))?(?::(\d+))?:?$`)

func ParseQuery(q string) (text string, line, col int) {
	m := lineSuffix.FindStringSubmatch(q)
	if m == nil {
		return q, 0, 0
	}
	line, _ = strconv.Atoi(m[2])
	col, _ = strconv.Atoi(m[3])
	return m[1], line, col
}
