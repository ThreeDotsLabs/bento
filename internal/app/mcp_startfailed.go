package app

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const startFailedLines = 12

func (a *App) paneStartFailed(pane core.ID) string {
	if words := a.stoppedWords(pane); words != "" {
		if _, _, p, ok := a.State.Pane(pane); ok {
			if tail := said.Tail(p.Sandbox.Log, startFailedLines); tail != "" {
				words += "\n\nWhat its start printed, its end:\n" + tail
			}
		}
		return words
	}
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.StartError == "" || p.StartErrorAttach {
		return ""
	}
	words := "Its start failed: " + p.StartError
	if d, ok := a.State.DidntStart(pane); ok {
		words = d.Sentence()
	}
	if f := p.StartNetFault; f != nil && f.HowToFix() != "" {
		words += "\n\n" + f.HowToFix()
	}
	if tail := said.Tail(p.StartErrorOutput, startFailedLines); tail != "" {
		words += "\n\nWhat it printed, its end:\n" + tail
	}
	return words
}

func (a *App) stoppedOrFailedScreen(pane core.ID) string {
	if s := a.stoppedScreen(pane); s != "" {
		return s
	}
	words := a.paneStartFailed(pane)
	if words == "" {
		return ""
	}
	again := "Retry"
	if _, _, p, ok := a.State.Pane(pane); ok && p.DidntStart() {
		again = "Try Again"
	}
	return words + "\n\nThe user's button there: " + again + "; restart_agents does the same for this agent."
}
