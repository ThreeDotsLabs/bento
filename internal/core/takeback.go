package core

import (
	"encoding/json"
	"errors"
	"time"
)

const KindTakeBack ApprovalKind = "take_back"

const (
	TakeBackParamGrant   = "grant"
	TakeBackParamShell   = "shell"
	TakeBackParamSandbox = "sandbox"
	TakeBackParamWho     = "who"
	TakeBackParamWhat    = "what"
	TakeBackParamWhere   = "where"
	TakeBackParamUntil   = "until"
	TakeBackParamWhy     = "why"
)

func TakeBackRow(grant *GrantRef, shell *ShellGrant, w PermWords, why string) ApprovalItem {
	p := map[string]string{TakeBackParamWho: w.Who, TakeBackParamWhat: w.What, TakeBackParamWhere: w.Where, TakeBackParamUntil: w.Until, TakeBackParamWhy: why}
	ref := "take-back:"
	if grant != nil {
		b, _ := json.Marshal(grant)
		p[TakeBackParamGrant] = string(b)
		ref += GrantKey(*grant)
	}
	if shell != nil {
		b, _ := json.Marshal(ShellGrant{AgentID: shell.AgentID, PaneID: shell.PaneID, Seq: shell.Seq, Line: shell.Line, End: shell.End})
		p[TakeBackParamShell] = string(b)
		ref += ShellGrantKey(*shell)
	}
	return ApprovalItem{Kind: KindTakeBack, Ref: ref, Title: "Take back: " + w.Who + " " + w.What, Detail: w.Where + " · " + w.Until, Params: p}
}

func TakeBackSandboxRow(g RevokeSandboxGrant, w PermWords, why string) ApprovalItem {
	b, _ := json.Marshal(g)
	p := map[string]string{TakeBackParamWho: w.Who, TakeBackParamWhat: w.What, TakeBackParamWhere: w.Where, TakeBackParamUntil: w.Until, TakeBackParamWhy: why,
		TakeBackParamSandbox: string(b)}
	ref := "take-back:sandbox:" + string(g.SpaceID) + ":" + string(g.Kind) + ":" + GrantHash(g.Kind, g.Value)
	return ApprovalItem{Kind: KindTakeBack, Ref: ref, Title: "Take back: " + w.Who + " " + w.What, Detail: w.Where + " · " + w.Until, Params: p}
}

func TakeBackCommand(it ApprovalItem, at time.Time) (Command, error) {
	if s := it.Param(TakeBackParamSandbox); s != "" {
		var g RevokeSandboxGrant
		if err := json.Unmarshal([]byte(s), &g); err != nil || g.Value == "" {
			return nil, errors.New("the row names no grant of Allow on This Mac")
		}
		return g, nil
	}
	if s := it.Param(TakeBackParamShell); s != "" {
		var g ShellGrant
		if err := json.Unmarshal([]byte(s), &g); err != nil {
			return nil, err
		}
		return RevokeShellGrant{AgentID: g.AgentID, PaneID: g.PaneID, Seq: g.Seq}, nil
	}
	var g GrantRef
	if err := json.Unmarshal([]byte(it.Param(TakeBackParamGrant)), &g); err != nil {
		return nil, errors.New("the row names no grant")
	}
	return RevokeGrant{Grant: g, At: at}, nil
}
