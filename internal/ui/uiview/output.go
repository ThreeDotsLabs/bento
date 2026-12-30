package uiview

import (
	"strings"
	"time"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const OutputLines = 8

type Output struct {
	Text   string
	Cmd    string
	Failed bool
	Ended  bool
	Open   *core.OpenOutputTab
}

type OutputState struct {
	Sel        widget.Selectable
	Copy, Open widget.Clickable
	CopiedAt   time.Time
	Pressed    bool
	Press      int
	read       bool
	whyOf      int
	why        string
}

func (st *OutputState) Why(out string) string {
	if !st.read || st.whyOf != len(out) {
		st.read, st.whyOf, st.why = true, len(out), said.Scrub(said.Why(out))
	}
	return st.why
}

func OutputShown(st *OutputState, o Output) (why, tail string) {
	if o.Failed {
		why = st.Why(o.Text)
	}
	lines := strings.Split(said.Tail(o.Text, OutputLines), "\n")
	kept := lines[:0]
	for _, l := range lines {
		if why != "" && strings.Contains(l, why) {
			continue
		}
		kept = append(kept, l)
	}
	return why, said.Scrub(strings.Join(kept, "\n"))
}
