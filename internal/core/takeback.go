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
	TakeBackParamRemEnv  = "remote_environment"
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
	return ApprovalItem{Kind: KindTakeBack, Ref: ref, Title: "Revoke: " + w.Who + " " + w.What, Detail: w.Where + " · " + w.Until, Params: p}
}

func TakeBackSandboxRow(g RevokeSandboxGrant, w PermWords, why string) ApprovalItem {
	b, _ := json.Marshal(g)
	p := map[string]string{TakeBackParamWho: w.Who, TakeBackParamWhat: w.What, TakeBackParamWhere: w.Where, TakeBackParamUntil: w.Until, TakeBackParamWhy: why,
		TakeBackParamSandbox: string(b)}
	ref := "take-back:sandbox:" + string(g.SpaceID) + ":" + string(g.Kind) + ":" + GrantHash(g.Kind, g.Value)
	return ApprovalItem{Kind: KindTakeBack, Ref: ref, Title: "Revoke: " + w.Who + " " + w.What, Detail: w.Where + " · " + w.Until, Params: p}
}

type RemEnvGrant struct {
	RemEnv ID     `json:"remoteEnvironment"`
	Which  string `json:"which"`
}

const (
	RemEnvGrantTools = "tools"
	RemEnvGrantMCP   = "mcp"
)

func (g RemEnvGrant) Command() Command {
	if g.Which == RemEnvGrantMCP {
		return SetRemEnvMCP{ID: g.RemEnv}
	}
	return SetRemEnvTools{ID: g.RemEnv}
}

func TakeBackRemEnvRow(g RemEnvGrant, w PermWords, why string) ApprovalItem {
	b, _ := json.Marshal(g)
	p := map[string]string{TakeBackParamWho: w.Who, TakeBackParamWhat: w.What, TakeBackParamWhere: w.Where, TakeBackParamUntil: w.Until, TakeBackParamWhy: why,
		TakeBackParamRemEnv: string(b)}
	return ApprovalItem{Kind: KindTakeBack, Ref: "take-back:remote-environment:" + string(g.RemEnv) + ":" + g.Which, Title: "Revoke: " + w.Who + " " + w.What, Detail: w.Where + " · " + w.Until, Params: p}
}

func TakeBackCommand(it ApprovalItem, at time.Time) (Command, error) {
	if s := it.Param(TakeBackParamRemEnv); s != "" {
		var g RemEnvGrant
		if err := json.Unmarshal([]byte(s), &g); err != nil || g.RemEnv == "" {
			return nil, errors.New("the row names no remote environment's grant")
		}
		return g.Command(), nil
	}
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
