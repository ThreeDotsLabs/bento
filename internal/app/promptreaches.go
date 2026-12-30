package app

import (
	"errors"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) takesNoPrompt(cmd core.Command) error {
	switch c := cmd.(type) {
	case core.QueuePrompt:
		return a.promptReaches(c.AgentID)
	case core.SendOutboxNow:
		return a.promptReaches(c.AgentID)
	case core.SendBatch:
		return a.commentReaches(c.AgentID, c.WorktreeID)
	case core.SendThread:
		if c.Mode != core.AddToBatch {
			return a.commentReaches(c.AgentID, c.WorktreeID)
		}
	}
	return nil
}

func (a *App) promptReaches(agentID core.ID) error {
	ag, ok := a.State.Agent(agentID)
	if !ok || a.TakesPrompts(ag.PaneID) {
		return nil
	}
	return core.ValidationError{Msg: core.TakesNoPromptWords(ag.Name)}
}

func (a *App) commentReaches(agentID, worktreeID core.ID) error {
	if _, waits := a.State.WaitingCard(agentID, worktreeID); waits {
		return nil
	}
	return a.promptReaches(agentID)
}

func (a *App) commentKept(cmd core.Command) (core.Command, error) {
	c, ok := cmd.(core.AddThread)
	if !ok || c.Mode == core.AddToBatch || c.NewAgent {
		return cmd, nil
	}
	var refused core.ValidationError
	if !errors.As(a.commentReaches(c.AgentID, c.WorktreeID), &refused) {
		return cmd, nil
	}
	c.Mode, c.AgentID = core.AddToBatch, ""
	return c, core.ValidationError{Msg: refused.Msg + ". The comment waits in the worktree's batch"}
}
