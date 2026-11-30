package app

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type asked int

const (
	askedBentoTool asked = iota + 1
	askedOtherMCPTool
	askedFolder
	askedScript
	askedNewMCPServer
	askedGitCommand
)

var permissions = map[asked]struct{ allowed, denied func(*reportpb.Usage) }{
	askedBentoTool: {
		func(u *reportpb.Usage) { u.Approvals.Permissions.Allowed.BentoTool++ },
		func(u *reportpb.Usage) { u.Approvals.Permissions.Denied.BentoTool++ },
	},
	askedOtherMCPTool: {
		func(u *reportpb.Usage) { u.Approvals.Permissions.Allowed.OtherMcpTool++ },
		func(u *reportpb.Usage) { u.Approvals.Permissions.Denied.OtherMcpTool++ },
	},
	askedFolder: {
		func(u *reportpb.Usage) { u.Approvals.Permissions.Allowed.Folder++ },
		func(u *reportpb.Usage) { u.Approvals.Permissions.Denied.Folder++ },
	},
	askedScript: {
		func(u *reportpb.Usage) { u.Approvals.Permissions.Allowed.Script++ },
		func(u *reportpb.Usage) { u.Approvals.Permissions.Denied.Script++ },
	},
	askedNewMCPServer: {
		func(u *reportpb.Usage) { u.Approvals.Permissions.Allowed.NewMcpServer++ },
		func(u *reportpb.Usage) { u.Approvals.Permissions.Denied.NewMcpServer++ },
	},
	askedGitCommand: {
		func(u *reportpb.Usage) { u.Approvals.Permissions.Allowed.GitCommand++ },
		func(u *reportpb.Usage) { u.Approvals.Permissions.Denied.GitCommand++ },
	},
}

func answered(k asked, allow, never bool) func(*reportpb.Usage) {
	p := permissions[k]
	if allow {
		return p.allowed
	}
	return func(u *reportpb.Usage) {
		p.denied(u)
		if never {
			u.Approvals.Permissions.Denied.NeverAgain++
		}
	}
}

func toolOf(server string) asked {
	if server == core.BentoServer {
		return askedBentoTool
	}
	return askedOtherMCPTool
}

func (a *App) answerCount(cmd core.Command) func(*reportpb.Usage) {
	switch c := cmd.(type) {
	case core.ApproveCard:
		if card, ok := a.State.Card(c.CardID); ok {
			return cardDecided(card, true)
		}
	case core.RejectCard:
		if card, ok := a.State.Card(c.CardID); ok {
			return cardDecided(card, false)
		}
	case core.WithdrawCard:
		if c.ByCaller {
			return func(u *reportpb.Usage) { u.Approvals.Cards.Withdrawn++ }
		}
	case core.AnswerAsk:
		sub, ok := a.State.AskSubjectOf(c.Ask)
		if !ok {
			return nil
		}
		k := toolOf(sub.Server)
		if sub.Read != nil {
			k = askedBentoTool
		}
		return answered(k, c.Allow, c.Off)
	case core.AnswerReads:
		return func(u *reportpb.Usage) {
			for _, r := range c.Answers {
				answered(askedBentoTool, r.Allow, r.Off)(u)
			}
		}
	case core.AnswerMCPAsk:
		if i := slices.IndexFunc(a.State.MCP.Asks, func(x core.MCPAsk) bool { return x.ID == c.ID }); i >= 0 {
			return answered(toolOf(a.State.MCP.Asks[i].Server), c.Allow, false)
		}
	case core.AnswerGit:
		allow := c.Answer == core.GitAllowSession || c.Answer == core.GitAllowSpace
		return answered(askedGitCommand, allow, c.Answer == core.GitDontAskAgain)
	case core.AnswerScript:
		return answered(askedScript, c.Answer.Runs(), c.Answer == core.DontAskAgain)
	case core.AnswerPaneScripts:
		return answered(askedScript, c.Answer.Runs(), c.Answer == core.DontAskAgain)
	case core.DecideMCPServer:
		return answered(askedNewMCPServer, c.Scope != core.MCPNever, c.Scope == core.MCPNever)
	case core.PutMCPServersAside:
		return func(u *reportpb.Usage) { u.Approvals.Permissions.Denied.NewMcpServer += uint32(len(c.Servers)) }
	case core.RevokeGrant:
		if !c.Quiet {
			return func(u *reportpb.Usage) { u.Approvals.Permissions.TakenBack++ }
		}
	case core.RevokeGrants:
		if !c.Quiet {
			return func(u *reportpb.Usage) { u.Approvals.Permissions.TakenBack += uint32(len(c.Grants)) }
		}
	case core.RevokeFolderRead, core.RevokeGitHubGrant, core.RevokeShellGrant, core.RevokeSandboxGrant, core.StopAllowingScript:
		return func(u *reportpb.Usage) { u.Approvals.Permissions.TakenBack++ }
	}
	return nil
}

func (a *App) proposalCount(caller core.ID) func() {
	was, _ := a.State.ProposalOf(caller)
	return func() {
		card, ok := a.State.ProposalOf(caller)
		if !ok || !card.Open() || !card.Waiting {
			return
		}
		if card.ID == was.ID && was.Open() && was.Waiting && card.Proposal == was.Proposal {
			return
		}
		a.Analytics.CountBy(callerActor(caller), func(u *reportpb.Usage) { u.Approvals.Cards.Proposed++ })
	}
}

func cardDecided(card core.ApprovalCard, approve bool) func(*reportpb.Usage) {
	switch {
	case card.HeldCall():
		return answered(toolOf(card.Items[0].Param(core.MCPParamServer)), approve, false)
	case len(card.Items) == 1 && card.Items[0].Kind == core.KindFolderRead:
		return answered(askedFolder, approve, false)
	case card.Caller == core.CallerStart || core.IsShipCaller(card.Caller):
		return nil
	case approve:
		return func(u *reportpb.Usage) { u.Approvals.Cards.Approved++ }
	}
	return func(u *reportpb.Usage) { u.Approvals.Cards.Declined++ }
}
