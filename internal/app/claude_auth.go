package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/claudestore"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const claudeAuthEvery = time.Minute

type claudeAuthLook struct {
	at      time.Time
	looking bool
	auth    core.ClaudeAuth
	ok      bool
}

func (a *App) ClaudeAuth() (core.ClaudeAuth, bool) {
	l := &a.claudeAuth
	if now := a.clock(); !l.looking && (l.at.IsZero() || now.Sub(l.at) >= claudeAuthEvery) {
		l.looking = true
		prog := a.signInProgram(core.AgentClaude)
		configSet := a.Files.Getenv("CLAUDE_CONFIG_DIR") != ""
		dir := tildeHome(a.Files, claudestore.ConfigDir(a.Files))
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := a.programs().Command(ctx, prog, "auth", "status", "--json")
			cmd.Env = withoutVars(a.Files.Environ(), "HTTPS_PROXY", "https_proxy")
			out, err := cmd.Output()
			auth, ok := parseClaudeAuth(out, err)
			auth.ConfigSet = configSet
			if auth.ConfigDir == "" {
				auth.ConfigDir = dir
			} else {
				auth.ConfigDir = tildeHome(a.Files, auth.ConfigDir)
			}
			a.post(func() {
				l.looking, l.at = false, a.clock()
				if ok {
					l.auth, l.ok = auth, true
				}
				a.signInChanged()
			})
		})
	}
	return l.auth, l.ok
}

func parseClaudeAuth(out []byte, err error) (core.ClaudeAuth, bool) {
	var s struct {
		LoggedIn     bool   `json:"loggedIn"`
		AuthMethod   string `json:"authMethod"`
		APIKeySource string `json:"apiKeySource"`
		Email        string `json:"email"`
		ConfigDir    string `json:"configDirectory"`
	}
	if len(out) == 0 || json.Unmarshal(out, &s) != nil {
		return core.ClaudeAuth{}, false
	}
	return core.ClaudeAuth{LoggedIn: s.LoggedIn, Method: s.AuthMethod, KeySource: s.APIKeySource, Email: s.Email, ConfigDir: s.ConfigDir}, true
}
