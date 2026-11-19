package core

import "strings"

const (
	TypedAgentsStart = "agents"
	TypedAgentsPlain = "typed"
)

type SetTypedAgents struct{ Plain bool }

func (SetTypedAgents) isCommand() {}

func TypedAgentsValue(st Settings) string {
	if st.TypedAgentsPlain {
		return TypedAgentsPlain
	}
	return TypedAgentsStart
}

type SayOldHooks struct {
	Command string
	Files   []string
}

func (SayOldHooks) isCommand() {}

func (a *applier) applyTypedAgents(cmd Command) error {
	switch c := cmd.(type) {
	case SetTypedAgents:
		if a.s.Settings.TypedAgentsPlain == c.Plain {
			return nil
		}
		a.s.Settings.TypedAgentsPlain = c.Plain
		a.emit(SettingsChanged{})
		return nil
	case SayOldHooks:
		if a.s.Settings.OldHooksSaid || len(c.Files) == 0 {
			return nil
		}
		a.s.Settings.OldHooksSaid = true
		return a.apply(AddNotice{Notice: Notice{
			Title: "bento's old hooks are still in " + strings.Join(c.Files, " and "),
			Body:  "claude and codex you type in a shell tab start as bento's agents without them now. bento doesn't change those files; to take the hooks out, delete the entries whose command is:\n" + c.Command,
		}})
	}
	return ErrUnknownCommand
}
