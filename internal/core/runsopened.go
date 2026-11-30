package core

import (
	"path/filepath"
	"strings"
)

var runsWhenOpened = map[string]bool{
	"action": true, "app": true, "applescript": true, "class": true, "command": true,
	"desktop": true, "inetloc": true, "jar": true, "mobileconfig": true, "mpkg": true,
	"pkg": true, "scpt": true, "terminal": true, "tool": true, "url": true,
	"webloc": true, "workflow": true,
}

func RunsWhenOpened(path string) bool {
	return runsWhenOpened[strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))]
}
