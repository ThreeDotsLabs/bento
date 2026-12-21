package codeview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

func (u *CodeView) OutsideWords(what string, l lang.Location) string {
	if l.OutsideIn != "" {
		return "The " + what + " is in " + l.OutsideIn + ", outside the worktree."
	}
	name := "the remote environment"
	if h, ok := u.State().RemEnv(core.ID(l.OutsideOn)); ok {
		name = h.Name
	}
	return "The " + what + " is on " + name + ", outside the worktree."
}
