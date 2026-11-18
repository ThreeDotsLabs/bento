package shipview

import "strings"

func PrBase(base string) string { return strings.TrimPrefix(base, "origin/") }
