package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

var codexShared = []string{"config.toml", "AGENTS.md", "sessions", "archived_sessions", "prompts", "skills", "rules"}

func (a *App) codexKey(paneID core.ID, acc core.Account, sp core.Space) agent.AccountKey {
	a.bindKey(paneID, keyBinding{account: acc, dir: expandPath(a.Files, sp.Path), agents: spaceAgents(sp), allowed: a.keyScriptAllowed(paneID, sp, acc), refused: a.accountRefused(acc), proxy: true})
	k := a.codexKeyFor(acc)
	k.Env = append(k.Env, agent.CodexSignInEnv+"="+a.codexSignInNote(paneID, acc))
	return k
}

func (a *App) codexSignInNote(paneID core.ID, acc core.Account) string {
	return agentInWorktree(a.State, paneID, acc.Agent.Name()) + " signs in through bento with " + acc.Name +
		"; its own sign-out can't change that. Accounts are in bento: Settings › Accounts."
}

func agentInWorktree(s *core.State, paneID core.ID, name string) string {
	_, wt, _, ok := s.Pane(paneID)
	if !ok {
		return name
	}
	where := firstNonEmpty(wt.Name, wt.Branch)
	if where == "" {
		return name
	}
	return name + " in " + where
}

func (a *App) codexKeyFor(acc core.Account) agent.AccountKey {
	return agent.AccountKey{
		Codex: &agent.CodexProvider{Proxy: true, KeepMinutes: -1},
		Env:   core.StartEnv(nil, acc.Gets, nil),
		Clear: []string{"OPENAI_API_KEY", "CODEX_API_KEY"},
	}
}

func (a *App) terminalCodexHome() string {
	if a.Accounts.CodexHome != "" {
		return a.Accounts.CodexHome
	}
	if h := a.Files.Getenv("CODEX_HOME"); h != "" {
		return h
	}
	home, _ := a.Files.UserHomeDir()
	return filepath.Join(home, ".codex")
}

func (a *App) codexHomeOf(id core.ID) (string, error) {
	if a.Accounts.CodexHomes == "" {
		return "", errors.New("Codex homes are off")
	}
	home := filepath.Join(a.Accounts.CodexHomes, string(id))
	return home, a.linkCodexHome(home)
}

func (a *App) linkCodexHome(home string) error {
	if err := a.Files.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("making a Codex home: %w", err)
	}
	from := a.terminalCodexHome()
	for _, name := range codexShared {
		src, dst := filepath.Join(from, name), filepath.Join(home, name)
		if _, err := a.Files.Lstat(dst); err == nil {
			continue
		}
		if _, err := a.Files.Stat(src); err != nil {
			continue
		}
		if err := a.Files.Symlink(src, dst); err != nil {
			return fmt.Errorf("linking %s into a Codex home: %w", name, err)
		}
	}
	return nil
}

func codexSignedIn(fsys files.FS, home string) bool {
	b, err := fsys.ReadFile(filepath.Join(home, "auth.json"))
	if err != nil {
		return false
	}
	var auth struct {
		Key    *string         `json:"OPENAI_API_KEY"`
		Tokens json.RawMessage `json:"tokens"`
	}
	if json.Unmarshal(b, &auth) != nil {
		return strings.Contains(string(b), "tokens")
	}
	tokens := strings.TrimSpace(string(auth.Tokens))
	return tokens != "" && tokens != "null" || auth.Key != nil && strings.TrimSpace(*auth.Key) != ""
}

type codexInfo struct {
	Credits        *core.UsageCredits
	SignedIn       bool
	Plan           string
	Limits         []core.UsageLimit
	LifetimeTokens *int64
}

func askCodexAppServer(fsys files.FS, ctx context.Context, progs Programs, codex, home string) (codexInfo, error) {
	return askCodexAccount(fsys, ctx, progs, codex, home, false)
}

const codexSilent = "Codex didn't answer"

func askCodexAccount(fsys files.FS, ctx context.Context, progs Programs, codex, home string, refresh bool, fileStore ...bool) (codexInfo, error) {
	args := []string{"app-server"}
	if len(fileStore) > 0 && fileStore[0] {
		args = append(args, "-c", `cli_auth_credentials_store="file"`)
	}
	cmd := progs.Command(ctx, codex, args...)
	cmd.Env = append(withoutVar(fsys.Environ(), "CODEX_HOME"), "CODEX_HOME="+home)
	in, err := cmd.StdinPipe()
	if err != nil {
		return codexInfo{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return codexInfo{}, err
	}
	var stderr keptWriter
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		if term.IsMissingProgram(err) {
			return codexInfo{}, programMissing(oswords.Say("Codex isn't installed on this Mac.") + " Install it with " + core.AgentInstallLine(string(core.AgentCodex)))
		}
		return codexInfo{}, fmt.Errorf("Codex didn't start: %s", said.Of(err))
	}
	waited := false
	defer func() {
		_ = in.Close()
		if !waited {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	kept := func(text string) error { return outputErr{text: text, out: stderr.String()} }
	ended := func(err error) error {
		if !waited {
			_ = in.Close()
			if err != nil {
				_ = cmd.Process.Kill()
			}
			waitErr := cmd.Wait()
			waited = true
			if err == nil {
				err = waitErr
			}
		}
		if why := said.Why(stderr.String()); why != "" {
			return kept(codexSilent + ". codex said: " + why)
		}
		if err == nil {
			return kept(codexSilent + " and said nothing.")
		}
		return kept(codexSilent + ". " + agent.EndedWords("codex", err))
	}
	enc := json.NewEncoder(in)
	lines := bufio.NewScanner(out)
	lines.Buffer(make([]byte, 0, 64*1024), 4<<20)
	call := func(id int, method string, params any) (json.RawMessage, error) {
		msg := map[string]any{"id": id, "method": method}
		if params != nil {
			msg["params"] = params
		}
		if err := enc.Encode(msg); err != nil {
			return nil, ended(nil)
		}
		for lines.Scan() {
			var m struct {
				ID     *int            `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(lines.Bytes(), &m) != nil || m.ID == nil || *m.ID != id {
				continue
			}
			if m.Error != nil {
				return nil, kept(codexSilent + ". codex said: " + m.Error.Message)
			}
			return m.Result, nil
		}
		return nil, ended(ctx.Err())
	}
	if _, err := call(0, "initialize", map[string]any{"clientInfo": map[string]string{"name": "bento", "title": "bento", "version": "0"}}); err != nil {
		return codexInfo{}, err
	}
	if err := enc.Encode(map[string]string{"method": "initialized"}); err != nil {
		return codexInfo{}, err
	}
	raw, err := call(1, "account/read", map[string]any{"refreshToken": refresh})
	if err != nil {
		return codexInfo{}, err
	}
	var acc struct {
		Account *struct {
			Type     string `json:"type"`
			PlanType string `json:"planType"`
		} `json:"account"`
	}
	_ = json.Unmarshal(raw, &acc)
	if acc.Account == nil {
		return codexInfo{}, nil
	}
	info := codexInfo{SignedIn: true, Plan: acc.Account.PlanType}
	if acc.Account.Type != "chatgpt" {
		return info, nil
	}
	raw, err = call(2, "account/rateLimits/read", nil)
	if err == nil {
		info.Limits = codexLimits(raw)
		var metadata struct {
			RateLimits struct {
				Credits *core.UsageCredits `json:"credits"`
			} `json:"rateLimits"`
			ByID map[string]struct {
				Credits *core.UsageCredits `json:"credits"`
			} `json:"rateLimitsByLimitId"`
		}
		if json.Unmarshal(raw, &metadata) == nil {
			info.Credits = metadata.RateLimits.Credits
			if shared, ok := metadata.ByID["codex"]; ok && shared.Credits != nil {
				info.Credits = shared.Credits
			}
		}
	}
	if raw, err = call(3, "account/usage/read", nil); err == nil {
		var activity struct {
			Summary struct {
				LifetimeTokens *int64 `json:"lifetimeTokens"`
			} `json:"summary"`
		}
		if json.Unmarshal(raw, &activity) == nil {
			info.LifetimeTokens = activity.Summary.LifetimeTokens
		}
	}
	return info, nil
}

func codexLimits(raw json.RawMessage) []core.UsageLimit {
	type window struct {
		UsedPercent float64 `json:"usedPercent"`
		ResetsAt    int64   `json:"resetsAt"`
		Minutes     int     `json:"windowDurationMins"`
	}
	type bucket struct {
		ID        string  `json:"limitId"`
		Name      string  `json:"limitName"`
		Primary   *window `json:"primary"`
		Secondary *window `json:"secondary"`
	}
	var both struct {
		RateLimits bucket            `json:"rateLimits"`
		ByID       map[string]bucket `json:"rateLimitsByLimitId"`
	}
	if json.Unmarshal(raw, &both) != nil {
		return nil
	}
	var out []core.UsageLimit
	appendBucket := func(b bucket, scope string) {
		for _, w := range []*window{b.Primary, b.Secondary} {
			if w == nil {
				continue
			}
			l := core.UsageLimit{Percent: w.UsedPercent, Scope: scope}
			if w.ResetsAt > 0 {
				l.ResetsAt = time.Unix(w.ResetsAt, 0)
			}
			switch {
			case w.Minutes > 0 && w.Minutes <= 5*60:
				l.Kind = "session"
			default:
				l.Kind = "weekly_all"
				if scope != "" {
					l.Kind = "weekly_scoped"
				}
			}
			out = append(out, l)
		}
	}
	ids := make([]string, 0, len(both.ByID))
	for id := range both.ByID {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		b := both.ByID[id]
		scope := b.Name
		if scope == "" {
			scope = id
		}
		if id == "codex" {
			scope = ""
		}
		appendBucket(b, scope)
	}
	if len(out) == 0 {
		appendBucket(both.RateLimits, "")
	}
	return out
}

func (a *App) codexHomeFor(acc core.Account) (string, error) {
	switch {
	case acc.Way == core.WayTerminal:
		return a.terminalCodexHome(), nil
	case acc.ID == "" || acc.ID == DraftAccount:
		return "", errors.New("there is no Codex sign-in yet: it comes with the account's sign-in tab")
	}
	return a.codexHomeOf(acc.ID)
}

const codexAnswerMax = 1 << 20

func (a *App) testCodex(ctx context.Context, acc core.Account, key secrets.Value) (AccountTest, error) {
	if acc.Kind == core.AccountPlan {
		home, err := a.codexHomeFor(acc)
		if err != nil {
			return testFailed(err.Error(), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
		}
		info, err := askCodexAccount(a.Files, ctx, a.programs(), agent.ResolveCodex(a.Files), home, false, acc.Way != core.WayTerminal)
		var missing programMissing
		switch {
		case errors.As(err, &missing):
			return testFailed(err.Error(), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.AgentNotInstalled++ })
		case err != nil:
			t, failed := testFailed(err.Error(), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
			t.Output = testOutput(errOutput(err), secrets.Value{})
			return t, failed
		case !info.SignedIn:
			return testFailed("Codex is not signed in there", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInMissing++ })
		}
		line := "Signed in"
		if info.Plan != "" {
			line += " · ChatGPT " + strings.ToUpper(info.Plan[:1]) + info.Plan[1:]
		}
		return AccountTest{OK: true, Line: line}, nil
	}
	url := agent.CodexBaseURL(acc.Gateway.URL) + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return testFailed(err.Error(), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
	}
	req.Header.Set("Authorization", "Bearer "+key.Reveal())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return testFailed(unreached(req.URL.Host, err)+".", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ProviderUnreachable++ })
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, codexAnswerMax))
		_ = json.Unmarshal(body, &e)
		refused := func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ProviderRefused++ }
		if resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout {
			refused = func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ProviderUnreachable++ }
		}
		t, failed := testFailed(firstNonEmpty(e.Error.Message, resp.Status), refused)
		t.Output = testOutput(textBody(body), key)
		return t, failed
	}
	return AccountTest{OK: true, Line: "The key works at " + strings.TrimPrefix(agent.CodexBaseURL(acc.Gateway.URL), "https://")}, nil
}

const codexUsageEvery = 5 * time.Minute

func (a *App) tickCodexUsage(now time.Time) {
	if a.accts.codexAsking || now.Sub(a.accts.codexAsked) < codexUsageEvery || a.Accounts.Ask != nil {
		return
	}
	if a.Accounts.CodexHomes == "" {
		return
	}
	codexOpen := a.State.ConciergeKind() == core.AgentCodex && a.conc.session != nil && !a.conc.session.exited
	for _, ag := range a.State.Agents {
		if core.AgentKindOfName(ag.Name) == core.AgentCodex {
			codexOpen = true
		}
	}
	if !codexOpen {
		return
	}
	var plans []core.Account
	homes := map[core.ID]string{}
	for _, acc := range a.State.MacAccounts(core.AgentCodex) {
		if acc.Kind != core.AccountPlan {
			continue
		}
		home, err := a.codexHomeFor(acc)
		if err != nil {
			continue
		}
		plans = append(plans, acc)
		homes[acc.ID] = home
	}
	a.accts.codexAsking, a.accts.codexAsked = true, now
	codex := agent.ResolveCodex(a.Files)
	a.background(func() {
		var reports []core.Command
		for _, acc := range plans {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			info, err := askCodexAccount(a.Files, ctx, a.programs(), codex, homes[acc.ID], false, acc.Way != core.WayTerminal)
			cancel()
			if err == nil && (len(info.Limits) > 0 || info.LifetimeTokens != nil || info.Plan != "" || info.Credits != nil) {
				reports = append(reports, core.ReportAccountUsage{AccountID: acc.ID, Plan: info.Plan, Credits: info.Credits, Limits: info.Limits, LifetimeTokens: info.LifetimeTokens, At: a.now()})
			}
		}
		a.post(func() {
			a.accts.codexAsking = false
			a.apply(a.clock(), reports...)
		})
	})
}
