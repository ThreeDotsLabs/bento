package core

import (
	"strconv"
	"time"
)

const DirtyMax = 99

type Dirty struct {
	Known     bool
	Err       string
	Files     int
	Untracked int
	Oldest    time.Time
}

func (d Dirty) Label() string {
	if !d.Known || d.Err != "" || d.Files == 0 {
		return ""
	}
	if d.Files > DirtyMax {
		return strconv.Itoa(DirtyMax) + "+"
	}
	return strconv.Itoa(d.Files)
}

type DismissDirtyHint struct{}

func (DismissDirtyHint) isCommand() {}
