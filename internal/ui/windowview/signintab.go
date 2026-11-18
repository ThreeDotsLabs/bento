package windowview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func SignInTabWords(v core.SignInTabView, now time.Time) (title, line string) {
	acc := v.Account.Name
	switch v.State {
	case core.SignInWaiting:
		title = "Sign in to " + acc + " with your browser"
		line = v.Program + "'s own sign-in, on this Mac."
		if v.Mac {
			line = v.Program + "'s own sign-in, on this Mac: it signs in the terminal's " + ProgramWord(v) + " too."
		}
		if v.Adding {
			line += " " + acc + " is added to Settings › Accounts once you're signed in."
		}
		line += " Three steps below; this tab closes by itself when it's done."
	case core.SignInDone:
		done := " works again"
		if v.Adding {
			done = " added"
		}
		title = "Signed in · " + acc + done
		if v.Email != "" {
			title = "Signed in as " + v.Email + " · " + acc + done
		}
		line = "Its agents go on with their next message. Nothing restarted."
		if v.Adding {
			line = "It's in Settings › Accounts. No agent moved to it: pick it there for new agents, or in the usage popup for one."
		}
		switch len(v.Agents) {
		case 0:
		case 1:
			line = v.Agents[0] + " goes on with its next message. Nothing restarted."
		default:
			line = uiview.AndWords(v.Agents) + " go on with their next message. Nothing restarted."
		}
		if !v.CloseAt.IsZero() {
			line += " This tab closes in " + secondsLeft(v.CloseAt.Sub(now)) + "."
		}
	case core.SignInOther:
		who := v.Email
		if v.Org != "" {
			who += " (" + v.Org + ")"
		}
		title = "You signed in as " + who + ", not " + acc
		line = "Nothing was kept: " + acc + " still needs its own sign-in. Sign in with " + acc + "'s login, or add " + kit.CmpOr(v.Email, "that account") + " as an account of its own."
	case core.SignInStopped:
		title = v.Why
		line = acc + " still needs a new sign-in; its balloon is back."
		if v.Adding {
			line = "No account was added: " + acc + " comes only with its sign-in. Try Again signs in once more."
		}
	case core.SignInUnread:
		title = v.Program + " signed in, but bento couldn't read the sign-in"
		line = uiview.UpperFirst(v.Why) + " · nothing kept: " + acc + " still needs a new sign-in."
		if v.Adding {
			line = uiview.UpperFirst(v.Why) + " · nothing kept: no account was added."
		}
	}
	return title, line
}

func ProgramWord(v core.SignInTabView) string {
	if v.Account.Agent.Name() == string(core.AgentCodex) {
		return "codex"
	}
	return "claude"
}

func secondsLeft(d time.Duration) string {
	s := int((d + time.Second - 1) / time.Second)
	if s < 0 {
		s = 0
	}
	return uiview.Itoa(s) + " s"
}
