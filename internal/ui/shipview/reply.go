package shipview

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const ShipReplyRow = "ship:reply"

func replyAsks(ag core.Agent) string {
	if ag.Verdict != core.VerdictAsks {
		return ""
	}
	return ag.LeftLine
}

func replyLine(said core.AgentReply) string {
	for line := range strings.Lines(said.Text) {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#>*- "))
		for _, mark := range []string{"**", "__", "`"} {
			line = strings.ReplaceAll(line, mark, "")
		}
		if line != "" {
			return line
		}
	}
	return ""
}

func replyNewest(said core.AgentReply, card core.ApprovalCard) (string, time.Time) {
	if card.CallerSaid != "" && card.WaitingSince.After(said.At) {
		return card.CallerSaid, card.WaitingSince
	}
	return replyLine(said), said.At
}
