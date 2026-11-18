package windowview

import (
	"strings"
	"unicode"
)

func CountID(s string) string {
	return s[:strings.LastIndexFunc(s, unicode.IsDigit)+1]
}
