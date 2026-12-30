package windowview

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func PushLine(n core.Notice, now time.Time) string {
	text := n.Title
	cur, ok := n.Progress.Current()
	switch {
	case ok && cur.Percent > 0:
		text += fmt.Sprintf(" · %s %d%%", cur.Name, cur.Percent)
	case ok:
		text += " · " + cur.Name
	case n.Progress.Line != "":
		text += " · " + n.Progress.Line
	}
	if !n.Progress.Started.IsZero() && !n.Progress.WaitsForYou() {
		text += " · " + uiview.StepTime(n.Progress.Total(now))
	}
	return text
}
