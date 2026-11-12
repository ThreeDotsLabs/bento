package core

import (
	"encoding/json"
	"strings"
)

const (
	ToolParamSpace   = "space"
	ToolParamAction  = "action"
	ToolParamName    = "name"
	ToolParamSpec    = "spec"
	ToolParamVersion = "version"
	ToolParamBefore  = "before"
	ToolParamPackage = "package"
	ToolParamFrozen  = "frozen"
	ToolParamFacts   = "facts"
	ToolParamWhy     = "why"
	ToolParamFile    = "file"
)

type ToolFact struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Mark string `json:"mark,omitempty"`
}

const (
	FactOK   = "ok"
	FactWarn = "warn"
)

func ToolFacts(it ApprovalItem) []ToolFact {
	var out []ToolFact
	_ = json.Unmarshal([]byte(it.Param(ToolParamFacts)), &out)
	return out
}

func ToolFrozen(it ApprovalItem) (FrozenTool, bool) {
	var ft FrozenTool
	if err := json.Unmarshal([]byte(it.Param(ToolParamFrozen)), &ft); err != nil || ft.Version == "" {
		return FrozenTool{}, false
	}
	return ft, true
}

func ShortHash(checksum string) string {
	h := strings.TrimPrefix(checksum, "sha256:")
	if len(h) < 16 {
		return h
	}
	return h[:8] + "…" + h[len(h)-6:]
}

func SignInAllows(sec Secret, host, tool, space string) string {
	if tool == "" {
		tool = "this tool"
	}
	who := "bento reads the secret " + sec.Name
	if len(sec.Sources) > 0 {
		src := sec.Sources[0]
		switch src.Kind {
		case SourceCommand:
			who = "bento runs " + quoteOr(src.Value, "this command") + " on your Mac"
		case SourceKeychain:
			who = "bento reads the Keychain item " + quoteOr(src.Value, "you name")
		case SourceEnv:
			who = "bento reads $" + orWord(src.Value, "the variable") + " on your Mac"
		case SourceFile:
			who = "bento reads the file " + orWord(src.Value, "you name")
		}
	}
	return who + " and sends its answer only to " + host + ", only when it downloads " + tool + " for " + space +
		". Not on a redirect to another host, never to the agents, never written to space.yml: space.yml names the secret, " + sec.Name +
		". Until you remove " + tool + " here or " + sec.Name + " in Sandbox › Secrets."
}

func SignInGitHubAllows(tool, repo, space string) string {
	return "bento uses the GitHub account it is signed in with to read " + repo + "'s releases and download their files, only when it installs " + tool + " for " + space +
		". The agents never get it. Until you remove " + tool + " here or sign out in Settings › GitHub."
}

func quoteOr(s, or string) string {
	if s == "" {
		return or
	}
	return "“" + s + "”"
}

func orWord(s, or string) string {
	if s == "" {
		return or
	}
	return s
}
