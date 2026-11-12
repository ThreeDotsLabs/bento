package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const DraftAccount core.ID = "draft"

type (
	AccountTest   = core.AccountTest
	SignInStatus  = core.SignInStatus
	GatewayModel  = core.GatewayModel
	GatewayModels = core.GatewayModels
)

var LongContextName = core.LongContextName

type accountsUI struct {
	mu          sync.Mutex
	tests       map[core.ID]AccountTest
	signIn      *signInRun
	models      map[string]GatewayModels
	codexAsked  time.Time
	codexAsking bool
}

func (a *App) AddAccount(now time.Time, acc core.Account, token string) error {
	if acc.Way == core.WayBrowser {
		return errors.New("a browser sign-in adds its account once it signed in: Add Account opens its tab")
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
		return err
	}
	a.copyTest(DraftAccount, added.ID)
	return nil
}

func (a *App) SetAccountToken(id core.ID, token string) error {
	if err := a.accountTokens().Set(id, strings.TrimSpace(token)); err != nil {
		return err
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
	if sp, ok := a.State.Space(acc.SpaceID); ok {
		b.dir = expandPath(a.Files, sp.Path)
		if sc, ok := keyScript(a.Files, sp, acc); !ok || a.scriptAllowed(sp, sc) {
			b.allowed = true
		}
	}
	testCmd := ""
	for _, t := range a.State.Settings.AgentTypes {
		if t.Command == string(acc.Agent) {
			testCmd = t.Test
		}
	}
	a.setTest(id, AccountTest{Running: true})
	run := a.Background
	if run == nil {
		run = func(f func()) { crash.Go("testing an account", f) }
	}
	run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		t := a.runTest(ctx, acc, b, token, testCmd)
		t.At = a.clock()
		a.setTest(id, t)
	})
}

func (a *App) runTest(ctx context.Context, acc core.Account, b keyBinding, token, testCmd string) AccountTest {
	codex := acc.Agent.Name() == string(core.AgentCodex)
	if codex && acc.Kind == core.AccountPlan && a.Accounts.Ask == nil {
		return a.testCodex(ctx, acc, secrets.Value{})
	}
	var key secrets.Value
	if token != "" {
		key = secrets.NewValue(strings.TrimSpace(token))
	} else {
		var err error
		if key, err = a.accountKey(ctx, b, true); err != nil {
			return AccountTest{Line: err.Error()}
		}
	}
	if a.Accounts.Ask != nil {
		return a.Accounts.Ask(ctx, acc, key)
	}
	switch acc.Agent.Name() {
	case string(core.AgentClaude):
		return askClaude(a.Files, ctx, a.programs(), agent.ResolveClaude(a.Files), acc, key, a.clock())
	case string(core.AgentCodex):
		return a.testCodex(ctx, acc, key)
	}
	if testCmd == "" {
		return AccountTest{OK: true, Line: "The key came · no test command"}
	}
	return askOwnAgent(a.Files, ctx, a.programs(), acc, key, testCmd, a.Shell)
}

func askClaude(fsys files.FS, ctx context.Context, progs Programs, claude string, acc core.Account, key secrets.Value, now time.Time) AccountTest {
	dir, err := fsys.MkdirTemp("", "bento-account-test-")
	if err != nil {
		return AccountTest{Line: err.Error()}
	}
	defer fsys.RemoveAll(dir)
	args := []string{"-p", "Reply with exactly the word: ok", "--output-format", "stream-json", "--verbose", "--tools", ""}
	if acc.Kind != core.AccountGateway {
		args = append(args, "--model", "haiku")
	}
	env := append(fsys.Environ(), "CLAUDE_CONFIG_DIR="+dir, "CLAUDE_CODE_MAX_RETRIES=2")
	env = withoutVars(env, "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_MAX_RETRIES")
	env = append(env, accountEnv(acc)...)
	if !acc.KeyAsked() {
		env = append(env, acc.KeyVariable()+"="+key.Reveal())
	} else {
		env = append(env, "BENTO_TEST_KEY="+key.Reveal())
		args = append(args, "--settings", `{"apiKeyHelper":"printf %s \"$BENTO_TEST_KEY\""}`)
	}
	cmd := progs.Command(ctx, claude, args...)
	cmd.Env, cmd.Dir, cmd.Stdin = env, dir, nil
	cmd.WaitDelay = 2 * time.Second
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	return readClaudeTest(out.String(), errOut.String(), runErr, key, now)
}

type claudeLimit struct {
	Status        string `json:"status"`
	ResetsAt      int64  `json:"resetsAt"`
	RateLimitType string `json:"rateLimitType"`
}

func readClaudeTest(out, errOut string, runErr error, key secrets.Value, now time.Time) AccountTest {
	var limit *claudeLimit
	answered, said, status := false, "", 0
	for _, line := range strings.Split(out, "\n") {
		var m struct {
			Type    string      `json:"type"`
			Info    claudeLimit `json:"rate_limit_info"`
			IsError bool        `json:"is_error"`
			Result  string      `json:"result"`
			Status  int         `json:"api_error_status"`
		}
		if json.Unmarshal([]byte(line), &m) != nil {
			if said == "" {
				said = firstLine(line)
			}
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
				said = firstLine(m.Result)
			}
		}
	}
	if limit != nil {
		return AccountTest{OK: true, Limited: true, Line: limitLine(*limit, now)}
	}
	if runErr == nil && answered {
		return AccountTest{OK: true, Line: "Claude Code answered with it"}
	}
	why := firstNonEmpty(said, firstLine(errOut))
	if why == "" && runErr != nil {
		why = runErr.Error()
	}
	why = scrub(why, key)
	if status == 429 {
		return AccountTest{OK: true, Limited: true, Line: "Signed in · " + why}
	}
	return AccountTest{Line: "Claude Code refused it: " + why}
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

func askOwnAgent(fsys files.FS, ctx context.Context, progs Programs, acc core.Account, key secrets.Value, testCmd, shell string) AccountTest {
	if shell == "" {
		shell = firstNonEmpty(fsys.Getenv("SHELL"), "/bin/sh")
	}
	cmd := progs.Command(ctx, shell, "-lc", agent.AccountKey{Env: accountEnv(acc)}.Prelude()+testCmd)
	cmd.Env = append(fsys.Environ(), acc.KeyVariable()+"="+key.Reveal())
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		return AccountTest{Line: scrub(firstLine(string(out)), key)}
	}
	return AccountTest{OK: true, Line: testCmd + " answered"}
}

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

type signInRun struct {
	session *term.Session
	token   secrets.Value
	status  SignInStatus
	cancel  context.CancelFunc
}

var tokenPattern = regexp.MustCompile(`sk-ant-oat01-[A-Za-z0-9_\-]{20,}`)

func (a *App) StartSignIn(kind core.AgentKind) {
	a.CancelSignIn()
	if kind.Name() != string(core.AgentClaude) {
		a.setSignIn(&signInRun{status: SignInStatus{Err: "bento finds a setup token of Claude Code only: Codex signs in in its tab"}})
		return
	}
	start := a.Accounts.SignInTerminal
	if start == nil {
		start = func(opts term.Options) (*term.Session, error) {
			emu, err := term.NewEmulator(opts.Cols, opts.Rows)
			if err != nil {
				return nil, err
			}
			return term.Start(emu, opts)
		}
	}
	opts := term.Options{Command: agent.ResolveClaude(a.Files), Args: []string{"setup-token"}, Cols: 400, Rows: 40, Env: a.Files.Environ()}
	s, err := start(opts)
	if err != nil {
		a.setSignIn(&signInRun{status: SignInStatus{Err: err.Error()}})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	run := &signInRun{session: s, cancel: cancel, status: SignInStatus{Running: true, Line: "Opening the browser…", Started: a.now()}}
	a.setSignIn(run)
	crash.Go("signing in with the browser", func() {
		defer cancel()
		tick := time.NewTicker(300 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				s.Kill()
				a.updateSignIn(run, func(st *SignInStatus) {
					st.Running = false
					st.Err = firstNonEmpty(st.Err, "the sign-in took too long")
				})
				return
			case <-tick.C:
			}
			text := s.Text(false)
			if m := tokenPattern.FindString(text); m != "" {
				run.token = secrets.NewValue(m)
				a.updateSignIn(run, func(st *SignInStatus) { st.Found, st.Running, st.Line = true, false, "" })
				s.Kill()
				return
			}
			line, link := lastScreenLine(text), linkOnScreen(text, opts.Cols)
			if exited, _ := s.Exited(); exited {
				a.updateSignIn(run, func(st *SignInStatus) {
					st.Running = false
					if !st.Found {
						st.Err = firstNonEmpty(line, "the sign-in ended without signing in")
					}
				})
				return
			}
			a.updateSignIn(run, func(st *SignInStatus) {
				st.Line = line
				if link != "" {
					st.Link = link
				}
			})
		}
	})
}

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

func (a *App) setSignIn(r *signInRun) {
	a.accts.mu.Lock()
	a.accts.signIn = r
	a.accts.mu.Unlock()
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func (a *App) updateSignIn(r *signInRun, f func(*SignInStatus)) {
	a.accts.mu.Lock()
	if a.accts.signIn == r {
		f(&r.status)
	}
	a.accts.mu.Unlock()
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func (a *App) SignIn() SignInStatus {
	a.accts.mu.Lock()
	defer a.accts.mu.Unlock()
	if a.accts.signIn == nil {
		return SignInStatus{}
	}
	return a.accts.signIn.status
}

func (a *App) SignInToken() string {
	a.accts.mu.Lock()
	defer a.accts.mu.Unlock()
	if a.accts.signIn == nil {
		return ""
	}
	return a.accts.signIn.token.Reveal()
}

func (a *App) CancelSignIn() {
	a.accts.mu.Lock()
	r := a.accts.signIn
	a.accts.signIn = nil
	a.accts.mu.Unlock()
	if r != nil && r.cancel != nil {
		r.cancel()
	}
}

func (a *App) ModelsOf(url string) GatewayModels {
	url = strings.TrimRight(strings.TrimSpace(url), "/")
	a.accts.mu.Lock()
	got, ok := a.accts.models[url]
	stale := !ok || !got.Loading && a.clock().Sub(got.At) > 10*time.Minute
	if stale && url != "" {
		got.Loading = true
		if a.accts.models == nil {
			a.accts.models = map[string]GatewayModels{}
		}
		a.accts.models[url] = got
	}
	a.accts.mu.Unlock()
	if stale && url != "" {
		crash.Go("asking a gateway for its models", func() { a.fetchModels(url) })
	}
	return got
}

func (a *App) fetchModels(base string) {
	fetch := a.Accounts.Models
	if fetch == nil {
		fetch = fetchGatewayModels
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	models, err := fetch(ctx, base)
	got := GatewayModels{Models: models, At: a.clock()}
	if err != nil {
		got.Err = firstLine(err.Error())
	}
	a.accts.mu.Lock()
	a.accts.models[base] = got
	a.accts.mu.Unlock()
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func fetchGatewayModels(ctx context.Context, base string) ([]GatewayModel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/models", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the gateway answered %s", resp.Status)
	}
	var body struct {
		Data []struct {
			ID            string  `json:"id"`
			Name          string  `json:"name"`
			Created       float64 `json:"created"`
			ContextLength int     `json:"context_length"`
			Pricing       struct {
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
			Created: time.Unix(int64(m.Created), 0), Score: m.Benchmarks.AA.Intelligence})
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
