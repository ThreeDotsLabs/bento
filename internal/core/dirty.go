package core

import (
	"strconv"
	"time"
)

const DirtyMax = 99

func (d Dirty) Said() string {
	if d.Err == "" {
		return ""
	}
	return "Couldn't count uncommitted files. " + d.Err
}

type Dirty struct {
	Known     bool
	Err       string
	Line      string
	Files     int
	Untracked int
	Oldest    time.Time
	List      []DirtyFile
	Held      int
}

type DirtyFile struct {
	Path string
	New  bool
	Held string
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
