package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const DraftAccount core.ID = "draft"

type (
	AccountTest   = core.AccountTest
	GatewayModel  = core.GatewayModel
	GatewayModels = core.GatewayModels
)

var LongContextName = core.LongContextName

type accountsUI struct {
	mu             sync.Mutex
	tests          map[core.ID]AccountTest
	models         map[string]GatewayModels
	codexAsked     time.Time
	codexAsking    bool
	opencodeAsked  time.Time
	opencodeAsking bool
	testRuns       int
}

func (a *App) AddAccount(now time.Time, acc core.Account, token string) error {
	defer a.acting(analytics.You)()
	if acc.Way == core.WayBrowser {
		return errors.New("a browser sign-in adds its account once it signed in: Add Account opens its tab")
	}
	if err := acc.TokenWayRefused(); err != nil {
		return err
	}
	if acc.Way == core.WayPaste && strings.TrimSpace(token) == "" {
		return errors.New("there is no token yet: paste it")
	}
	before := map[core.ID]bool{}
	for _, x := range a.State.Settings.Accounts {
		before[x.ID] = true
	}
	if err := a.Dispatch(now, core.AddAccount{Account: acc}); err != nil {
		return err
	}
	var added core.Account
	for _, x := range a.State.Settings.Accounts {
		if !before[x.ID] {
			added = x
		}
	}
	if token == "" || added.ID == "" {
		return nil
	}
	if err := a.accountTokens().Set(added.ID, strings.TrimSpace(token)); err != nil {
		_ = a.Dispatch(now, core.RemoveAccount{ID: added.ID})
		return secretFailedErr("bento couldn't keep the token in the Keychain", err)
	}
	a.copyTest(DraftAccount, added.ID)
	return nil
}

func (a *App) SetAccountToken(id core.ID, token string) error {
	if err := a.accountTokens().Set(id, strings.TrimSpace(token)); err != nil {
		return secretFailedErr("bento couldn't keep the token in the Keychain", err)
	}
	a.forgetKey(id)
	return nil
}

func (a *App) AccountChanged(id core.ID) { a.forgetKey(id) }

func (a *App) copyTest(from, to core.ID) {
	a.accts.mu.Lock()
	defer a.accts.mu.Unlock()
	if t, ok := a.accts.tests[from]; ok {
		if a.accts.tests == nil {
			a.accts.tests = map[core.ID]AccountTest{}
		}
		a.accts.tests[to] = t
	}
}

func (a *App) AccountTestOf(id core.ID) (AccountTest, bool) {
	a.accts.mu.Lock()
	defer a.accts.mu.Unlock()
	t, ok := a.accts.tests[id]
	return t, ok
}

func (a *App) setTest(id core.ID, t AccountTest) {
	a.accts.mu.Lock()
	if a.accts.tests == nil {
		a.accts.tests = map[core.ID]AccountTest{}
	}
	a.accts.tests[id] = t
	a.accts.mu.Unlock()
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func (a *App) TestAccount(acc core.Account, token string) {
	id := acc.ID
	if id == "" {
		id = DraftAccount
	}
	b := keyBinding{account: acc}
	if acc.ID != "" && !core.IsCardTestID(acc.ID) {
		b.refused = a.accountRefused(acc)
	}
	if sp, ok := a.State.Space(acc.SpaceID); ok {
		b.dir = expandPath(a.Files, sp.Path)
		if sc, ok := keyScript(a.Files, sp, acc); !ok || a.scriptAllowed(sp, sc) || acc.ID == "" || core.IsCardTestID(acc.ID) {
			b.allowed = true
		}
	}
	testCmd := ""
	for _, t := range a.State.Settings.AgentTypes {
		if t.Command == string(acc.Agent) {
			testCmd = t.Test
		}
	}
	var claudeKey agent.AccountKey
	if acc.Agent.Name() == string(core.AgentClaude) {
		claudeKey, _, _ = a.claudeKeyFor(acc, acc.Agent, true, a.State.PlaceIn(""))
	}
	a.setTest(id, AccountTest{Running: true, At: a.now()})
	run := a.Background
	if run == nil {
		run = func(f func()) { crash.Go("testing an account", f) }
	}
	run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), a.testFor())
		defer cancel()
		t, err := a.runTest(ctx, acc, b, token, testCmd, claudeKey)
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t, err = a.testRanOut(acc, testCmd, t, err)
		}
		if t.OK {
			t.Output = ""
		}
		t.At = a.clock()
		a.setTest(id, t)
		a.countCheck(err)
	})
}

func (a *App) testRanOut(acc core.Account, testCmd string, t AccountTest, err error) (AccountTest, error) {
	var script *keyScriptFailed
	if errors.As(err, &script) || strings.HasPrefix(t.Line, "The script didn't finish") {
		return t, err
	}
	who := acc.Agent.Name()
	if testCmd != "" && who != string(core.AgentClaude) && who != string(core.AgentCodex) {
		who = "The test command"
	}
	ran, err := testFailed(who+" took more than "+minutesWords(a.testFor())+" and was stopped.", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
	ran.Output = t.Output
	return ran, err
}

func (a *App) runTest(ctx context.Context, acc core.Account, b keyBinding, token, testCmd string, claudeKey agent.AccountKey) (AccountTest, error) {
	codex := acc.Agent.Name() == string(core.AgentCodex)
	if codex && acc.Kind == core.AccountPlan && a.Accounts.Ask == nil {
		return a.testCodex(ctx, acc, secrets.Value{})
	}
	if claudeKey.SignsInItself {
		return a.testSignIn(acc)
	}
	var key secrets.Value
	if token != "" {
		key = secrets.NewValue(strings.TrimSpace(token))
	} else {
		var err error
		if key, err = a.accountKey(ctx, b, true); err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) && acc.Way == core.WayScript {
				line := "The script didn't finish in " + minutesWords(a.testFor()) + "."
				var script *keyScriptFailed
				if errors.As(err, &script) && script.said != "" {
					line += " It said: " + script.said
				}
				t, waits := testFailed(line, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ScriptWaitsForInput++ })
				t.Output = testOutput(errOutput(err), secrets.Value{})
				return t, waits
			}
			return testFailedWith(err)
		}
	}
	a.testedModels(acc, token, key)
	if a.Accounts.Ask != nil {
		t := a.Accounts.Ask(ctx, acc, key)
		if !t.OK {
			return t, analytics.NewFailure(t.Line, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
		}
		return t, nil
	}
	switch acc.Agent.Name() {
	case string(core.AgentClaude):
		return a.askClaudeAsAgent(ctx, acc, b, key, claudeKey)
	case string(core.AgentCodex):
		return a.testCodex(ctx, acc, key)
	}
	if testCmd == "" {
		return AccountTest{OK: true, Line: "The key came · no test command"}, nil
	}
	return askOwnAgent(a.Files, ctx, a.programs(), acc, key, testCmd, a.Shell)
}

func (a *App) testSignIn(acc core.Account) (AccountTest, error) {
	if a.ClaudeSignIns == nil {
		return testFailed("this build reads no Claude sign-in", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
	}
	got := a.readSignInNow(acc, core.SignInThisMac, nil, false)
	if got.err != nil {
		return testFailedWith(got.err)
	}
	r := got.reading
	a.post(func() {
		r.At = a.now()
		a.apply(a.now(), core.ReportSignIn{AccountID: acc.ID, Place: core.SignInThisMac, Reading: r})
	})
	if !r.SignedIn {
		return testFailed(acc.SignInName()+" isn't signed in on this Mac", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.SignInMissing++ })
	}
	who := r.Email
	if who == "" {
		who = "an account claude doesn't name"
	}
	return AccountTest{OK: true, Line: "Signed in as " + who + " on this Mac"}, nil
}

func (a *App) testProgram(kind core.AgentKind) string {
	if a.Accounts.TestProgram != nil {
		return a.Accounts.TestProgram(kind)
	}
	return agent.ResolveClaude(a.Files)
}

func (a *App) askClaudeAsAgent(ctx context.Context, acc core.Account, b keyBinding, key secrets.Value, k agent.AccountKey) (AccountTest, error) {
	claude := a.testProgram(acc.Agent)
	if a.hooks == nil || k.CAPath == "" {
		return testFailed("bento's HTTPS proxy is off in this build: no agent on this account gets its key", func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
	}
	binding := a.testBinding()
	b.proxy, b.test, b.given, b.net = true, true, key, httpsroute.Anywhere
	a.bindKey(binding, b)
	defer func() {
		a.unbindKey(binding)
		a.hooks.Unregister(binding)
	}()
	hook := a.hooks.Issue(binding, false).HookURL(a.hooks.Base())
	return askClaude(a.Files, ctx, a.programs(), claude, acc, agentRoute(k, hook, a.hookTransport()), key, a.clock())
}

func (a *App) testBinding() core.ID {
	a.accts.mu.Lock()
	defer a.accts.mu.Unlock()
	a.accts.testRuns++
	return core.ID(fmt.Sprintf("account-test-%d", a.accts.testRuns))
}

type claudeRoute struct {
	clear    []string
	env      []string
	settings string
}

func agentRoute(k agent.AccountKey, hook string, reach agent.HookTransport) claudeRoute {
	k = agent.Launch{Key: k, HookURL: hook, Hooks: reach}.MacKey()
	r := claudeRoute{clear: k.Clear, env: slices.Clone(k.Env)}
	if k.Ask {
		r.env = append(r.env, "BENTO_HOOK_URL="+hook, k.TTLEnv())
		settings, _ := json.Marshal(map[string]string{"apiKeyHelper": reach.Key()})
		r.settings = string(settings)
	}
	return r
}

func askClaude(fsys files.FS, ctx context.Context, progs Programs, claude string, acc core.Account, route claudeRoute, key secrets.Value, now time.Time) (AccountTest, error) {
	dir, err := fsys.MkdirTemp("", "bento-account-test-")
	if err != nil {
		return testFailed(err.Error(), func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ })
	}
	defer fsys.RemoveAll(dir)
	args := []string{"-p", "Reply with exactly the word: ok", "--output-format", "stream-json", "--verbose", "--tools", ""}
	if acc.Kind != core.AccountGateway {
		args = append(args, "--model", "haiku")
	}
	drop := append([]string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CONFIG_DIR", "CLAUDE_CODE_MAX_RETRIES"}, route.clear...)
	for _, kv := range route.env {
		name, _, _ := strings.Cut(kv, "=")
		drop = append(drop, name)
	}
	env := withoutVars(fsys.Environ(), drop...)
	env = append(env, "CLAUDE_CONFIG_DIR="+dir, "CLAUDE_CODE_MAX_RETRIES=2")
	env = append(env, route.env...)
	if route.settings != "" {
		args = append(args, "--settings", route.settings)
	}
	cmd := progs.Command(ctx, claude, args...)
	cmd.Env, cmd.Dir, cmd.Stdin = env, dir, nil
	cmd.WaitDelay = 2 * time.Second
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	return readClaudeTest(out.String(), errOut.String(), runErr, acc, key, now)
}

type claudeLimit struct {
	Status        string `json:"status"`
	ResetsAt      int64  `json:"resetsAt"`
	RateLimitType string `json:"rateLimitType"`
}

func readClaudeTest(out, errOut string, runErr error, acc core.Account, key secrets.Value, now time.Time) (AccountTest, error) {
	var limit *claudeLimit
	answered, told, status := false, "", 0
	var plain strings.Builder
	for _, line := range strings.Split(out, "\n") {
		var m struct {
			Type    string      `json:"type"`
			Info    claudeLimit `json:"rate_limit_info"`
			IsError bool        `json:"is_error"`
			Result  string      `json:"result"`
			Status  int         `json:"api_error_status"`
		}
		if json.Unmarshal([]byte(line), &m) != nil {
			plain.WriteString(line + "\n")
			continue
		}
		switch m.Type {
		case "rate_limit_event":
			if m.Info.Status == "rejected" {
				info := m.Info
				limit = &info
			}
		case "result":
			answered, status = !m.IsError, m.Status
			if m.IsError && m.Result != "" {
				told = said.Why(m.Result)
			}
		}
	}
	if limit != nil {
		return AccountTest{OK: true, Limited: true, Line: limitLine(*limit, now)}, nil
	}
	if runErr == nil && answered {
		return AccountTest{OK: true, Line: "Claude Code answered with it"}, nil
	}
	if notFound(runErr) {
		why := oswords.Say("Claude Code isn't installed on this Mac.")
		if line := core.AgentInstallLine(string(core.AgentClaude)); line != "" {
			why += " Install it with " + line + ", then Test again."
		}
		return testFailed(why, func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.AgentNotInstalled++ })
	}
	why := scrub(cmp.Or(told, said.Why(plain.String()+errOut)), key)
	if status == 429 {
		return AccountTest{OK: true, Limited: true, Line: "Signed in · " + cmp.Or(why, "reached its limit")}, nil
	}
	saidLine := func(line string) string {
		if why == "" {
			return line + " " + agent.EndedWords("claude", runErr)
		}
		return line + " claude said: " + why
	}
	var line string
	refused := func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ProviderRefused++ }
	switch status {
	case 0:
		line = "Claude Code didn't finish the test."
		refused = func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ }
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		line = fmt.Sprintf("Claude Code couldn't reach Anthropic (%d).", status)
		refused = func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.ProviderUnreachable++ }
	default:
		line = fmt.Sprintf("Anthropic refused it (%d).", status)
	}
	printed := out
	if printed != "" && !strings.HasSuffix(printed, "\n") {
		printed += "\n"
	}
	printed = testOutput(printed+errOut, key)
	if hint, kind := kindHint(acc, key); status == 401 && hint != "" {
		line = saidLine(line + " " + hint)
		return AccountTest{Line: line, Kind: kind, Output: printed}, analytics.NewFailure(line, refused)
	}
	t, err := testFailed(saidLine(line), refused)
	t.Output = printed
	return t, err
}

func notFound(err error) bool {
	var exit interface{ ExitCode() int }
	return err != nil && (term.IsMissingProgram(err) || errors.As(err, &exit) && exit.ExitCode() == 127)
}

func kindHint(acc core.Account, key secrets.Value) (string, core.AccountKind) {
	if acc.Agent.Name() != string(core.AgentClaude) || acc.Kind != core.AccountAPIKey {
		return "", ""
	}
	if strings.HasPrefix(key.Reveal(), "sk-ant-oat") {
		return "This is a Claude plan's token (from claude setup-token), which bento doesn't use: a Claude plan signs in with claude. Edit… makes this account one.", core.AccountPlan
	}
	return "", ""
}

func limitLine(l claudeLimit, now time.Time) string {
	name := map[string]string{
		"five_hour":        "5-hour limit",
		"seven_day":        "weekly limit",
		"seven_day_opus":   "weekly Opus limit",
		"seven_day_sonnet": "weekly Sonnet limit",
	}[l.RateLimitType]
	if name == "" {
		name = "limit"
	}
	line := "Signed in · reached its " + name
	if l.ResetsAt > 0 {
		at := time.Unix(l.ResetsAt, 0).Local()
		if at.Sub(now) < 24*time.Hour {
			line += " · resets " + at.Format("15:04")
		} else {
			line += " · resets " + at.Format("Mon 15:04")
		}
	}
	return line
}

func askOwnAgent(fsys files.FS, ctx context.Context, progs Programs, acc core.Account, key secrets.Value, testCmd, shell string) (AccountTest, error) {
	if shell == "" {
		shell = firstNonEmpty(fsys.Getenv("SHELL"), "/bin/sh")
	}
	cmd := progs.Command(ctx, shell, "-lc", agent.AccountKey{Env: accountEnv(acc)}.Prelude()+testCmd)
	cmd.Env = append(fsys.Environ(), acc.KeyVariable()+"="+key.Reveal())
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		line := "The test command failed. It said: " + scrub(said.Why(string(out)), key)
		if said.Why(string(out)) == "" {
			line = "The test command failed. " + upperFirst(said.Of(err)) + " and said nothing."
		}
		count := func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.Other++ }
		if notFound(err) {
			count = func(u *reportpb.Usage) { u.AgentAccounts.TestButtonPressed.Failed.AgentNotInstalled++ }
		}
		t, failed := testFailed(line, count)
		t.Output = testOutput(string(out), key)
		return t, failed
	}
	return AccountTest{OK: true, Line: testCmd + " answered"}, nil
}

type programMissing string

func (e programMissing) Error() string { return string(e) }

func scrub(s string, key secrets.Value) string {
	if k := key.Reveal(); len(k) > 6 {
		s = strings.ReplaceAll(s, k, "••••")
	}
	return s
}

func withoutVars(env []string, names ...string) []string {
	out := env[:0:0]
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, n := range names {
			drop = drop || name == n
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

var tokenPattern = regexp.MustCompile(`sk-ant-oat01-[A-Za-z0-9_\-]{20,}`)

var screenURL = regexp.MustCompile(`https://[^\s]+`)

func linkOnScreen(text string, cols int) string {
	lines := strings.Split(text, "\n")
	found := ""
	for i, l := range lines {
		loc := screenURL.FindStringIndex(l)
		if loc == nil {
			continue
		}
		link := l[loc[0]:loc[1]]
		for j := i; j+1 < len(lines) && utf8.RuneCountInString(lines[j]) >= cols; j++ {
			next, _, _ := strings.Cut(strings.TrimSpace(lines[j+1]), " ")
			if next == "" {
				break
			}
			link += next
		}
		if strings.Contains(link, "authorize") || strings.Contains(link, "oauth") {
			return link
		}
		if found == "" {
			found = link
		}
	}
	return found
}

func lastScreenLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, " \n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return tokenPattern.ReplaceAllString(l, "••••")
		}
	}
	return ""
}

func (a *App) ModelsOf(q core.ModelsAsk) GatewayModels {
	url := strings.TrimRight(strings.TrimSpace(q.URL), "/")
	if url == "" {
		return GatewayModels{}
	}
	keyed := modelsKey(url, q)
	a.accts.mu.Lock()
	if q.Account.Way == core.WayScript {
		if got, ok := a.accts.models[keyed]; ok && a.clock().Sub(got.At) <= 10*time.Minute {
			a.accts.mu.Unlock()
			return got
		}
		keyed = url
	}
	got, ok := a.accts.models[keyed]
	keep := 10 * time.Minute
	if got.Err != "" {
		keep = 30 * time.Second
	}
	stale := !ok || !got.Loading && (q.Again || a.clock().Sub(got.At) > keep)
	if stale {
		got.Loading = true
		if a.accts.models == nil {
			a.accts.models = map[string]GatewayModels{}
		}
		a.accts.models[keyed] = got
	}
	a.accts.mu.Unlock()
	if stale {
		withKey := keyed != url
		crash.Go("asking a gateway for its models", func() {
			var key secrets.Value
			if withKey {
				var err error
				if key, err = a.modelsAskKey(q); err != nil {
					a.keepModels(keyed, GatewayModels{Err: said.Of(err), At: a.clock()})
					return
				}
			}
			a.fetchModels(keyed, url, key)
		})
	}
	return got
}

func modelsKey(url string, q core.ModelsAsk) string {
	acc := q.Account
	switch acc.Way {
	case core.WayPaste:
		if t := strings.TrimSpace(q.Token); t != "" {
			sum := sha256.Sum256([]byte(t))
			return url + "\x00paste\x00" + hex.EncodeToString(sum[:8])
		}
		if acc.ID != "" {
			return url + "\x00kept\x00" + string(acc.ID)
		}
	case core.WayEnv, core.WayFile, core.WayScript:
		if v := strings.TrimSpace(acc.Value); v != "" {
			return url + "\x00" + string(acc.Way) + "\x00" + v
		}
	}
	return url
}

func (a *App) modelsAskKey(q core.ModelsAsk) (secrets.Value, error) {
	if t := strings.TrimSpace(q.Token); t != "" && q.Account.Way == core.WayPaste {
		return secrets.NewValue(t), nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return a.fetchKey(ctx, keyBinding{account: q.Account, allowed: true})
}

func (a *App) testedModels(acc core.Account, token string, key secrets.Value) {
	url := strings.TrimRight(strings.TrimSpace(acc.Gateway.URL), "/")
	if acc.Kind != core.AccountGateway || url == "" || key.Empty() {
		return
	}
	keyed := modelsKey(url, core.ModelsAsk{URL: url, Account: acc, Token: token})
	if keyed == url {
		return
	}
	a.accts.mu.Lock()
	if a.accts.models == nil {
		a.accts.models = map[string]GatewayModels{}
	}
	a.accts.models[keyed] = GatewayModels{Loading: true, At: a.clock()}
	a.accts.mu.Unlock()
	crash.Go("asking a gateway for its models", func() { a.fetchModels(keyed, url, key) })
}

func (a *App) keepModels(keyed string, got GatewayModels) {
	a.accts.mu.Lock()
	if a.accts.models == nil {
		a.accts.models = map[string]GatewayModels{}
	}
	a.accts.models[keyed] = got
	a.accts.mu.Unlock()
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func (a *App) fetchModels(keyed, base string, key secrets.Value) {
	fetch := a.Accounts.Models
	if fetch == nil {
		fetch = fetchGatewayModels
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	models, err := fetch(ctx, base, key)
	got := GatewayModels{Models: models, At: a.clock(), WithKey: !key.Empty()}
	var status *gatewayStatus
	switch {
	case errors.As(err, &status) && (status.code == http.StatusUnauthorized || status.code == http.StatusForbidden):
		got.NeedsKey = true
		got.Err = "it wants the key to list its models"
		if !key.Empty() {
			got.Err = "it refused the key for its list (" + status.text + ")"
		}
	case errors.As(err, &status) && status.code == http.StatusNotFound:
		got.NoList = true
		got.Err = "it doesn't list its models: type a name"
	case err != nil:
		got.Err = gatewayModelsWords(err)
	}
	a.keepModels(keyed, got)
}

type gatewayStatus struct {
	code int
	text string
}

func (e *gatewayStatus) Error() string { return "the gateway answered " + e.text }

func gatewayModelsWords(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return "the gateway didn't answer: " + said.Of(ue.Err)
	}
	return said.Of(err)
}

func fetchGatewayModels(ctx context.Context, base string, key secrets.Value) ([]GatewayModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/models", nil)
	if err != nil {
		return nil, err
	}
	if !key.Empty() {
		req.Header.Set("Authorization", "Bearer "+key.Reveal())
		req.Header.Set("x-api-key", key.Reveal())
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &gatewayStatus{code: resp.StatusCode, text: resp.Status}
	}
	var body struct {
		Data []struct {
			ID                  string   `json:"id"`
			Name                string   `json:"name"`
			Created             float64  `json:"created"`
			ContextLength       int      `json:"context_length"`
			SupportedParameters []string `json:"supported_parameters"`
			Pricing             struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
			Benchmarks struct {
				AA struct {
					Intelligence float64 `json:"intelligence_index"`
				} `json:"artificial_analysis"`
			} `json:"benchmarks"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("the gateway's list doesn't read: %w", err)
	}
	var out []GatewayModel
	for _, m := range body.Data {
		price := func(s string) float64 {
			var f float64
			if _, err := fmt.Sscan(s, &f); err != nil {
				return 0
			}
			if f < 0 {
				return -1
			}
			return f * 1e6
		}
		out = append(out, GatewayModel{ID: m.ID, Name: m.Name, Context: m.ContextLength, In: price(m.Pricing.Prompt), Out: price(m.Pricing.Completion),
			Created: time.Unix(int64(m.Created), 0), Score: m.Benchmarks.AA.Intelligence,
			NoTools: m.SupportedParameters != nil && !slices.Contains(m.SupportedParameters, "tools")})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}

func withoutVar(env []string, name string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}

func (a *App) testFor() time.Duration {
	if a.Accounts.TestFor > 0 {
		return a.Accounts.TestFor
	}
	return 2 * time.Minute
}

func minutesWords(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d seconds", int(d/time.Second))
	}
	if d == time.Minute {
		return "a minute"
	}
	return fmt.Sprintf("%d minutes", int(d/time.Minute))
}
