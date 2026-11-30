package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

const (
	proxyStandIn      = "bento-puts-this-macs-sign-in-here"
	anthropicHostName = "api.anthropic.com"
	proxyMaxBody      = 256 << 20
)

var proxyClient = &http.Client{}

type signInEntry struct {
	si    TerminalSignIn
	until time.Time
}

func (a *App) sharedSignIn(ctx context.Context, kind core.AgentKind, fresh bool) (TerminalSignIn, error) {
	a.keys.signInMu.Lock()
	defer a.keys.signInMu.Unlock()
	now := a.clock()
	if e, ok := a.keys.signIns[kind]; ok && !fresh && now.Before(e.until) {
		return e.si, nil
	}
	si, err := a.terminalSignIn(ctx, kind)
	if err != nil {
		return TerminalSignIn{}, err
	}
	if a.keys.signIns == nil {
		a.keys.signIns = map[core.AgentKind]signInEntry{}
	}
	a.keys.signIns[kind] = signInEntry{si: si, until: now.Add(terminalFor)}
	return si, nil
}

func (a *App) proxyKey(ctx context.Context, b keyBinding, fresh bool) (secrets.Value, TerminalSignIn, error) {
	if !b.given.Empty() {
		return b.given, TerminalSignIn{}, nil
	}
	if b.account.Agent == core.AgentCodex && b.account.Kind == core.AccountPlan {
		si, err := a.codexProxySignIn(ctx, b.account, fresh)
		return si.AccessToken, si, err
	}
	if b.account.Way == core.WayTerminal {
		si, err := a.sharedSignIn(ctx, b.account.Agent, fresh)
		return si.AccessToken, si, err
	}
	v, err := a.accountKey(ctx, b, fresh)
	return v, TerminalSignIn{}, err
}

func (a *App) bootProxy(ctx context.Context, s *sandboxStart, b *sandbox.Boot) error {
	a.keys.mu.Lock()
	bind, ok := a.keys.panes[s.paneID]
	a.keys.mu.Unlock()
	if !ok || !bind.proxy {
		return fmt.Errorf("%s: this tab has no account from bento", s.account.Name)
	}
	if bind.account.Agent == core.AgentCodex {
		_, _, err := a.proxyKey(ctx, bind, false)
		return err
	}
	_, si, err := a.proxyKey(ctx, bind, false)
	if err != nil {
		return fmt.Errorf("%s has no key: %w: Settings › Accounts › %s, Sign In…", s.account.Name, err, s.account.Name)
	}
	pem, err := a.agentCA().PEM()
	if err != nil {
		return fmt.Errorf("%s: bento's certificate authority for the agent's HTTPS: %w", s.account.Name, err)
	}
	b.Files = append(b.Files, sandbox.BootFile{Path: sandboxCAPath, Mode: 0o644, Content: string(pem)})
	env := append(planEnv(s.account, si), agent.HTTPSEnv(s.hookURL, sandboxCAPath)...)
	if s.key.Gateway {
		env = append(env, "ANTHROPIC_BASE_URL="+s.hookURL+agent.AnthropicPath)
	}
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		b.Env[name] = value
	}
	return nil
}

var noOwnLogin = []string{"DISABLE_LOGIN_COMMAND=1", "DISABLE_LOGOUT_COMMAND=1"}

func (a *App) proxyEnv(acc core.Account) []string {
	env := append(slices.Clone(noOwnLogin),
		"CLAUDE_ENABLE_STREAM_WATCHDOG=0")
	switch acc.Kind {
	case core.AccountGateway:
		env = append(env, "ANTHROPIC_AUTH_TOKEN="+proxyStandIn)
		for _, m := range [][2]string{{"ANTHROPIC_DEFAULT_OPUS_MODEL", acc.Gateway.Opus}, {"ANTHROPIC_DEFAULT_SONNET_MODEL", acc.Gateway.Sonnet}, {"ANTHROPIC_DEFAULT_HAIKU_MODEL", acc.Gateway.Haiku}} {
			if m[1] != "" {
				env = append(env, m[0]+"="+m[1])
			}
		}
	case core.AccountAPIKey:
	default:
		env = append(env, "CLAUDE_CODE_OAUTH_TOKEN="+proxyStandIn)
		if acc.Way == core.WayTerminal {
			a.keys.signInMu.Lock()
			e, ok := a.keys.signIns[acc.Agent]
			a.keys.signInMu.Unlock()
			if ok {
				env = append(env, planEnv(acc, e.si)...)
			}
		}
	}
	return env
}

func planEnv(acc core.Account, si TerminalSignIn) []string {
	var env []string
	if acc.Kind != core.AccountPlan {
		return nil
	}
	if si.SubscriptionType != "" {
		env = append(env, "CLAUDE_CODE_SUBSCRIPTION_TYPE="+si.SubscriptionType)
	}
	if si.RateLimitTier != "" {
		env = append(env, "CLAUDE_CODE_RATE_LIMIT_TIER="+si.RateLimitTier)
	}
	return env
}

func modelCall(method, path string) bool {
	switch {
	case path == "/v1/messages" || path == "/v1/messages/count_tokens":
		return method == http.MethodPost
	case path == "/v1/models" || strings.HasPrefix(path, "/v1/models/"):
		return method == http.MethodGet
	case path == "/api/hello":
		return method == http.MethodGet || method == http.MethodHead
	}
	return false
}

func (a *App) gatewayProxy(paneID core.ID, path string, w http.ResponseWriter, req *http.Request) {
	b, ok := a.bindingFor(paneID, core.ProviderAnthropic)
	switch {
	case !ok || !b.proxy:
		proxyRefuse(w, http.StatusForbidden, "permission_error", "bento: this tab doesn't get its key through bento; restart it")
	case b.account.Agent.Name() != core.AgentClaude.Name():
		proxyRefuse(w, http.StatusForbidden, "permission_error", "bento: this tab has no Anthropic account through bento")
	case !modelCall(req.Method, path):
		proxyRefuse(w, http.StatusForbidden, "permission_error", "bento passes only the model's requests, not "+req.Method+" "+path)
	default:
		a.modelProxy(paneID, b, path, w, req)
	}
}

func (a *App) modelProxy(paneID core.ID, b keyBinding, path string, w http.ResponseWriter, req *http.Request) {
	body, err := io.ReadAll(io.LimitReader(req.Body, proxyMaxBody+1))
	if err != nil || len(body) > proxyMaxBody {
		proxyRefuse(w, http.StatusBadRequest, "invalid_request_error", "bento: could not read the model request within its size limit")
		return
	}
	body, err = claudeRequestBody(b.account, path, body)
	if err != nil {
		proxyRefuse(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	ctx := req.Context()
	held := &heldRequest{pane: paneID, w: w, body: body, ping: anthropicPing, refuse: func(w http.ResponseWriter, sentence string) {
		w.Header().Set("Retry-After", strconv.Itoa(holdRetryAfter))
		proxyRefuse(w, http.StatusTooManyRequests, "rate_limit_error", sentence)
	}}
	if !b.test && modelAnswerPath(path) && !a.wait(ctx, held) {
		return
	}
	refuse := func(code int, kind, msg string) {
		if held.committed {
			streamError(w, nil, kind, msg)
			return
		}
		proxyRefuse(w, code, kind, msg)
	}
	key, _, err := a.proxyKey(ctx, b, false)
	if err != nil {
		if !b.test {
			a.keyFailed(b.account, paneID, err)
		}
		refuse(http.StatusUnauthorized, "authentication_error", keyRefusal(b.account, err, a.troubleOf(b.account, err)))
		return
	}
	var watch answerWatcher = noWatch{}
	if !b.test {
		a.keyCame(b.account)
		watch = a.watchAnswer(paneID, b.account, req, path)
	}
	resp, err := a.proxySend(req, b.account, path, body, key)
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		if again, _, err := a.proxyKey(ctx, b, true); err == nil && again.Reveal() != key.Reveal() {
			resp.Body.Close()
			resp, err = a.proxySend(req, b.account, path, body, again)
		}
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			watch.end(intercept.ErrAgentLeft)
			return
		}
		watch.unreachable(err)
		refuse(http.StatusBadGateway, "api_error", "bento couldn't reach "+proxyHost(a.proxyBase(b.account))+": "+err.Error())
		return
	}
	defer resp.Body.Close()
	watch.head(resp.StatusCode, resp.Header)
	if held.committed && resp.StatusCode != http.StatusOK {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		watch.body(said)
		watch.end(nil)
		streamError(w, said, "api_error", "the model's API answered "+resp.Status)
		return
	}
	if !held.committed {
		for k, vs := range resp.Header {
			if !hopByHop(k) {
				w.Header()[k] = vs
			}
		}
		w.WriteHeader(resp.StatusCode)
	}
	flush := http.NewResponseController(w)
	buf := make([]byte, 32<<10)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				watch.end(intercept.ErrAgentLeft)
				return
			}
			_ = flush.Flush()
			watch.body(buf[:n])
		}
		switch {
		case err == io.EOF:
			watch.end(nil)
			return
		case err != nil && errors.Is(ctx.Err(), context.Canceled):
			watch.end(intercept.ErrAgentLeft)
			return
		case err != nil:
			watch.end(err)
			return
		}
	}
}

type keyTrouble struct {
	at      time.Time
	refused bool
	panes   map[core.ID]bool
}

func (a *App) keyFailed(acc core.Account, paneID core.ID, err error) {
	a.sayKeyTrouble(acc, paneID, false, core.AccountKeyFailed{AccountID: acc.ID, PaneID: paneID, Why: firstLine(err.Error()), Trouble: a.troubleOf(acc, err)})
}

func (a *App) accountKeyRefused(acc core.Account, paneID core.ID) {
	who := "Anthropic"
	switch {
	case acc.Agent == core.AgentCodex:
		who = "OpenAI"
	case acc.Kind == core.AccountGateway && acc.Gateway.URL != "":
		who = proxyHost(a.proxyBase(acc))
	}
	a.sayKeyTrouble(acc, paneID, true, core.AccountKeyFailed{AccountID: acc.ID, PaneID: paneID, Refused: who})
}

func (a *App) agentSignedInItself(paneID core.ID, b keyBinding) {
	why := agentInWorktree(a.State, paneID, b.account.Agent.Name()) + " tried to sign in by itself"
	now := a.clock()
	a.postIfRoom(func() {
		a.apply(now, core.AccountKeyFailed{AccountID: b.account.ID, PaneID: paneID, Why: why, Own: true})
	})
}

func (a *App) sayKeyTrouble(acc core.Account, paneID core.ID, refused bool, c core.AccountKeyFailed) {
	now := a.clock()
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	t := a.keys.failed[acc.ID]
	a.lastRequestLocked(acc.ID, false, now, c, paneID)
	if !a.postIfRoom(func() { a.apply(now, c) }) {
		a.logKeyTrouble(now, acc, paneID, c, "dropped: the loop's queue was full")
		return
	}
	a.logKeyTrouble(now, acc, paneID, c, "posted")
	if a.keys.failed == nil {
		a.keys.failed = map[core.ID]keyTrouble{}
	}
	if t.panes == nil {
		t.panes = map[core.ID]bool{}
	}
	t.at, t.refused = now, t.refused || refused
	if paneID != "" {
		t.panes[paneID] = true
	}
	a.keys.failed[acc.ID] = t
}

func (a *App) logKeyTrouble(now time.Time, acc core.Account, paneID core.ID, c core.AccountKeyFailed, result string) {
	if a.Notify == nil {
		return
	}
	a.Notify.Log.Record(notify.Entry{At: now, Event: "account", Key: string(acc.ID), Kind: core.AccountKeyNotice,
		Title: acc.Name + ": " + cmp.Or(c.Why, c.Refused+" refused its sign-in"), Tab: string(paneID), Result: result})
}

func (a *App) keyCame(acc core.Account) {
	a.keys.mu.Lock()
	t, said := a.keys.failed[acc.ID]
	gone := said && !t.refused
	if gone {
		delete(a.keys.failed, acc.ID)
	}
	a.keys.mu.Unlock()
	if gone {
		at := a.clock()
		a.postIfRoom(func() { a.apply(at, core.AccountKeyCame{AccountID: acc.ID}) })
	}
}

func (a *App) keyWorks(acc core.Account) {
	a.keys.mu.Lock()
	_, said := a.keys.failed[acc.ID]
	delete(a.keys.failed, acc.ID)
	a.lastRequestLocked(acc.ID, true, a.clock(), core.AccountKeyFailed{}, "")
	a.keys.mu.Unlock()
	if said {
		at := a.clock()
		a.postIfRoom(func() { a.apply(at, core.AccountKeyCame{AccountID: acc.ID}) })
	}
}

func (a *App) proxyBase(acc core.Account) string {
	if acc.Kind == core.AccountGateway && acc.Gateway.URL != "" {
		return strings.TrimRight(acc.Gateway.URL, "/")
	}
	if u, ok := a.Accounts.OpenedURL[anthropicHostName]; ok {
		return strings.TrimRight(u, "/")
	}
	return "https://" + anthropicHostName
}

func proxyHost(base string) string {
	base = strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	host, _, _ := strings.Cut(base, "/")
	return host
}

func (a *App) proxySend(req *http.Request, acc core.Account, path string, body []byte, key secrets.Value) (*http.Response, error) {
	out, err := http.NewRequestWithContext(req.Context(), req.Method, a.proxyBase(acc)+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out.URL.RawQuery = req.URL.RawQuery
	for k, vs := range req.Header {
		switch http.CanonicalHeaderKey(k) {
		case "Authorization", "X-Api-Key", "Host", "Content-Length":
			continue
		case "Accept-Encoding":
			continue
		}
		if !hopByHop(k) {
			out.Header[k] = vs
		}
	}
	if acc.Kind == core.AccountAPIKey {
		out.Header.Set("X-Api-Key", key.Reveal())
	} else {
		out.Header.Set("Authorization", "Bearer "+key.Reveal())
	}
	return proxyClient.Do(out)
}

func hopByHop(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade":
		return true
	}
	return false
}

func proxyRefuse(w http.ResponseWriter, code int, kind, msg string) {
	b, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": msg}})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(b)
}

func claudeRequestBody(acc core.Account, path string, body []byte) ([]byte, error) {
	if acc.Kind != core.AccountGateway || path != "/v1/messages" {
		return body, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, errors.New("the Messages request must be a JSON object")
	}
	var model string
	_ = json.Unmarshal(fields["model"], &model)
	var mapped string
	switch {
	case strings.Contains(strings.ToLower(model), "opus"):
		mapped = acc.Gateway.Opus
	case strings.Contains(strings.ToLower(model), "sonnet"):
		mapped = acc.Gateway.Sonnet
	case strings.Contains(strings.ToLower(model), "haiku"):
		mapped = acc.Gateway.Haiku
	}
	if mapped == "" {
		return body, nil
	}
	fields["model"], _ = json.Marshal(mapped)
	return json.Marshal(fields)
}

func keyRefusal(acc core.Account, err error, t core.SignInTrouble) string {
	why := strings.TrimSuffix(firstLine(err.Error()), ".")
	if acc.BrowserSignIn() {
		return t.AgentLine(acc.Name, why)
	}
	return acc.Name + " can't work: " + why + ". Check its key on bento's balloon, or Settings › Accounts › " + acc.Name + "."
}

func (a *App) lastRequestLocked(id core.ID, works bool, at time.Time, c core.AccountKeyFailed, paneID core.ID) {
	if a.keys.last == nil {
		a.keys.last = map[core.ID]core.SignInLast{}
	}
	l := core.SignInLast{At: at, Works: works}
	if !works {
		was := a.keys.last[id]
		l.Why, l.Trouble = cmp.Or(c.Why, c.Refused+" refused its sign-in"), c.Trouble
		if !was.Works {
			l.Waiting = was.Waiting
		}
		if paneID != "" && !slices.Contains(l.Waiting, paneID) {
			l.Waiting = append(slices.Clone(l.Waiting), paneID)
		}
	}
	a.keys.last[id] = l
}

func (a *App) SignInLast(id core.ID) (core.SignInLast, bool) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	l, ok := a.keys.last[id]
	return l, ok
}
