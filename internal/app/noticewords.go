package app

import (
	"errors"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func errSentence(err error) string {
	var failed *remenv.Failed
	if isGits(err) || errors.As(err, &failed) {
		return errWords(err)
	}
	w := said.Of(err)
	if first, _, _ := strings.Cut(w, " "); strings.HasPrefix(err.Error(), first) {
		return fullStop(w)
	}
	return wordsSentence(w)
}

func errThen(err error, more string) string {
	bentos, programs := said.Split(errSentence(err))
	parts := slices.DeleteFunc([]string{bentos, more, programs}, func(s string) bool { return s == "" })
	return strings.Join(parts, " ")
}

func sendFailedNotice(title string, ag core.Agent, err error, more string) core.Notice {
	return core.Notice{Title: title, Body: errThen(err, more),
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: core.SendOutboxNow{AgentID: ag.ID}}}}
}

func moveStoppedNotice(name, place string, ev core.MoveAgentRequested, err error) core.Notice {
	again := core.MoveAgent{PaneID: ev.PaneID, RemEnv: ev.RemEnv, Branch: ev.Branch, RemoveThere: ev.RemoveThere, Ignored: ev.Ignored,
		WithShells: ev.WithShells, Replace: ev.Replace, Now: ev.Now, Restart: ev.Restart}
	return core.Notice{Title: core.MoveFailedTitle(name, place, true), Body: errSentence(err),
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}
}

func mergeFailedNotice(title string, wt core.ID, err error) core.Notice {
	return core.Notice{Title: title, Body: errSentence(err), Lands: wt,
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: core.UpdateFromMain{WorktreeID: wt, How: core.UpdateMergeIntoBase}}}}
}
