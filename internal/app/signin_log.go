package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

func (a *App) logSignIn(now time.Time, r *sheetRun, step, result string) {
	if a.Notify == nil || a.Notify.Log == nil {
		return
	}
	line := ""
	if r.session != nil {
		line = safeScreenLine(r.session.Text(false))
	}
	a.Notify.Log.Record(notify.Entry{At: now, Event: "sign-in", Key: string(r.view.Account.ID), Kind: step, Title: line, Result: result})
}

func safeScreenLine(text string) string {
	line := lastScreenLine(text)
	if i := strings.Index(line, "prompted >"); i >= 0 {
		return line[:i+len("prompted >")]
	}
	return line
}

func signInStateWords(s core.SignInState) string {
	switch s {
	case core.SignInWaiting:
		return "waiting"
	case core.SignInDone:
		return "signed in"
	case core.SignInOther:
		return "another account"
	case core.SignInStopped:
		return "stopped"
	case core.SignInUnread:
		return "unread"
	case core.SignInChecking:
		return "checking"
	case core.SignInAlready:
		return "already signed in"
	case core.SignInTimedOut:
		return "timed out"
	case core.SignInNoProgram:
		return "not installed"
	case core.SignInKeychain:
		return "keychain"
	case core.SignInVerifying:
		return "checking it works"
	case core.SignInNotReached:
		return "didn't reach bento"
	}
	return "unknown"
}
