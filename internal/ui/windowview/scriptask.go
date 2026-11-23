package windowview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func ScriptAskSheet(space string, ask core.ScriptAsk) asksheet.Ask {
	a := asksheet.Ask{ID: "script-ask:" + string(ask.ID), Title: core.ScriptAskTitle(space, ask.Script), Caution: true,
		Rows: []asksheet.Row{
			{ID: "runs", Kind: "Runs", Value: ask.Script.Text, Mono: true},
			{ID: "from", Kind: "From", Value: ".bento/space.yml › " + ask.Script.Key, Mono: true},
		},
		No:   asksheet.Button{Label: "Don't Allow"},
		Yes:  asksheet.Button{Label: "Run Once", Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary},
		More: []asksheet.Item{{ID: "always", Label: "Always Allow in " + space, Caution: true, Line: core.ScriptAlwaysLine(space)}},
	}
	if ask.Where != "" {
		a.Rows = append(a.Rows, asksheet.Row{ID: "for", Kind: "For", Value: kit.LowerFirst(ask.Where)})
	}
	if ask.Refused > 0 {
		a.Dots = append(a.Dots, asksheet.Item{ID: "turn-off", Label: "Turn Off in " + space,
			Line: "It doesn't run in " + space + " and doesn't ask again, until you change it in Settings › " + space + " › Runs on your Mac."})
	}
	a.Dots = append(a.Dots, asksheet.Item{ID: "settings", Label: "Show in Settings"})
	return a
}

func ScriptAskAnswer(ask core.ScriptAsk, p asksheet.Press) core.Command {
	switch {
	case p.Kind == asksheet.PressYes:
		return core.AnswerScript{AskID: ask.ID, Answer: core.RunOnce}
	case p.Kind == asksheet.PressNo:
		return core.AnswerScript{AskID: ask.ID, Answer: core.DontRun}
	case p.Kind == asksheet.PressMore && p.ID == "always":
		return core.AnswerScript{AskID: ask.ID, Answer: core.RunAlways}
	case p.Kind == asksheet.PressDots && p.ID == "turn-off" && ask.Refused > 0:
		return core.AnswerScript{AskID: ask.ID, Answer: core.DontAskAgain}
	}
	return nil
}
