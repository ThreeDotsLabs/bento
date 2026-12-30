package forge

import (
	"errors"
	"time"
)

type Numbered struct {
	Number         int
	Pull           bool
	Title          string
	URL            string
	State          string
	Draft          bool
	Closed         time.Time
	Head, HeadRepo string
}

type NumberRead struct {
	Item      Numbered
	At        time.Time
	Reading   bool
	None      bool
	Err       string
	Unreached bool
}

var ErrNoNumber = errors.New("no pull request or issue with that number")
