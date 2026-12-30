package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/modelroute"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

const (
	proxyStandIn      = modelroute.StandIn
	anthropicHostName = "api.anthropic.com"
	proxyMaxBody      = 256 << 20
)

var proxyClient = &http.Client{Transport: httppool.PassThrough()}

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
	if !bind.passive {
		if _, _, err := a.proxyKey(ctx, bind, false); err != nil {
			return fmt.Errorf("%s has no key: %w: Settings › Accounts › %s, Sign In…", s.account.Name, err, s.account.Name)
		}
	}
	pem, err := a.agentCA().PEM()
	if err != nil {
		return fmt.Errorf("%s: bento's certificate authority for the agent's HTTPS: %w", s.account.Name, err)
	}
	b.Files = append(b.Files, sandbox.BootFile{Path: sandboxCAPath, Mode: 0o644, Content: string(pem)})
	env := agent.HTTPSEnv(s.hookURL, sandboxCAPath)
	if s.key.Gateway {
		env = append(env, "ANTHROPIC_BASE_URL="+s.hookURL+agent.AnthropicPath)
	}
	if bind.passive && s.sessions != "" {
		env = append(env, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+sandbox.ClaudeSessionsDir)
	}
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		b.Env[name] = value
	}
	return nil
}

func (a *App) bootListedHTTPS(s *sandboxStart, b *sandbox.Boot) error {
	pem, err := a.agentCA().PEM()
	if err != nil {
		return fmt.Errorf("bento's certificate authority for the agent's HTTPS: %w", err)
	}
	b.Files = append(b.Files, sandbox.BootFile{Path: sandboxCAPath, Mode: 0o644, Content: string(pem)})
	for _, kv := range agent.HTTPSEnv(s.hookURL, sandboxCAPath) {
		name, value, _ := strings.Cut(kv, "=")
		b.Env[name] = value
	}
	return nil
}

func (a *App) proxyEnv(acc core.Account) []string {
	env := []string{
		"CLAUDE_ENABLE_STREAM_WATCHDOG=0"}
	switch acc.Kind {
	case core.AccountGateway:
		env = append(env, "ANTHROPIC_AUTH_TOKEN="+proxyStandIn)
		for _, m := range [][2]string{{"ANTHROPIC_DEFAULT_OPUS_MODEL", acc.Gateway.Opus}, {"ANTHROPIC_DEFAULT_SONNET_MODEL", acc.Gateway.Sonnet}, {"ANTHROPIC_DEFAULT_HAIKU_MODEL", acc.Gateway.Haiku}} {
			if m[1] != "" {
				env = append(env, m[0]+"="+m[1])
			}
		}
	case core.AccountAPIKey:
	}
	return env
}

func modelCall(method, path string) bool { return modelroute.ModelCall(method, path) }

func modelRequest(r *http.Request) bool {
	return r.URL.RawPath == "" && !strings.Contains(r.RequestURI, "%") && modelCall(r.Method, r.URL.Path)
}

func (a *App) gatewayProxy(paneID core.ID, path string, w http.ResponseWriter, req *http.Request) {
	b, ok := a.bindingFor(paneID, core.ProviderAnthropic)
	switch {
	case !ok || !b.proxy:
		agent.MarkRefused(w, agent.RefusedNotRegistered)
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
	if !b.test && !b.ask && modelAnswerPath(path) && !a.wait(ctx, held) {
		return
	}
	if !b.test && !b.ask && modelAnswerPath(path) {
		end, ok := a.beginAnswer(ctx, paneID, held.committed)
		if !ok {
			return
		}
		defer end()
	}
	refuse := func(code int, kind, msg string) {
		if held.committed {
			streamError(w, nil, kind, msg)
			return
		}
		proxyRefuse(w, code, kind, msg)
	}
	if b.refused != nil {
		refuse(http.StatusForbidden, "permission_error", b.refused.Error())
		return
	}
	var key secrets.Value
	if !b.passive {
		key, _, err = a.proxyKey(ctx, b, false)
		if err != nil {
			if !b.test {
				a.keyFailed(b.account, paneID, err)
			}
			refuse(http.StatusUnauthorized, "authentication_error", keyRefusal(b.account, err, core.SignInTrouble{}))
			return
		}
	}
	var watch answerWatcher = noWatch{}
	if !b.test {
		read := req
		if b.passive {
			read = withoutSignIn(req)
		} else {
			a.keyCame(b.account)
		}
		if b.ask {
			watch = a.watchLimits(paneID, b.account, read, path)
		} else {
			watch = a.watchAnswer(paneID, b.account, read, path)
		}
	}
	var resp *http.Response
	if b.passive {
		resp, err = a.passiveSend(req, b.account, path, body)
	} else {
		resp, err = a.proxySend(req, b.account, path, body, key)
	}
	if err == nil && !b.passive && resp.StatusCode == http.StatusUnauthorized {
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
		refuse(http.StatusBadGateway, "api_error", unreached(proxyHost(a.proxyBase(b.account)), err))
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

func withoutSignIn(req *http.Request) *http.Request {
	r := *req
	r.Header = req.Header.Clone()
	r.Header.Del("Authorization")
	r.Header.Del("X-Api-Key")
	return &r
}

type keyTrouble struct {
	at      time.Time
	refused bool
	panes   map[core.ID]bool
}

func (a *App) keyFailed(acc core.Account, paneID core.ID, err error) {
	a.sayKeyTrouble(acc, paneID, false, core.AccountKeyFailed{AccountID: acc.ID, PaneID: paneID, Why: errLine(err), Output: errOutput(err)})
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
	out, err := modelroute.Outgoing(req.Context(), req, a.proxyBase(acc), path, body, acc.Kind == core.AccountAPIKey, key.Reveal())
	if err != nil {
		return nil, err
	}
	return proxyClient.Do(out)
}

func hopByHop(k string) bool { return modelroute.HopByHop(k) }

func proxyRefuse(w http.ResponseWriter, code int, kind, msg string) {
	modelroute.Refuse(w, code, kind, msg)
}

func unreached(who string, err error) string {
	return "bento couldn't reach " + who + ": " + said.Of(err)
}

func claudeRequestBody(acc core.Account, path string, body []byte) ([]byte, error) {
	if acc.Kind != core.AccountGateway {
		return body, nil
	}
	return modelroute.GatewayBody(modelroute.Models{Opus: acc.Gateway.Opus, Sonnet: acc.Gateway.Sonnet, Haiku: acc.Gateway.Haiku}, path, body)
}

func keyRefusal(acc core.Account, err error, t core.SignInTrouble) string {
	why := strings.TrimSuffix(errLine(err), ".")
	if acc.BrowserSignIn() {
		return t.AgentLine(acc.Name, why)
	}
	check := " Check its key on bento's balloon, or Settings › Accounts › " + acc.Name + "."
	if !strings.Contains(why, ". ") {
		return acc.Name + " can't work: " + why + "." + check
	}
	if rest, ok := strings.CutPrefix(why, acc.Name+"'s "); ok {
		why = "Its " + rest
	}
	return acc.Name + " can't work. " + why + "." + check
}
