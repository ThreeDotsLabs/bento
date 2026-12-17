package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

func (a *App) responsesProxy(pane core.ID, path string, w http.ResponseWriter, req *http.Request) {
	b, bound := a.bindingFor(pane, core.ProviderOpenAI)
	if !bound || !b.proxy || b.account.Agent != core.AgentCodex {
		agent.MarkRefused(w, agent.RefusedNotRegistered)
		responsesRefuse(w, http.StatusForbidden, "permission_error", "this tab has no Codex account through bento")
		return
	}
	if !responsesCall(req.Method, path) {
		responsesRefuse(w, http.StatusForbidden, "permission_error", "bento passes only model requests, not "+req.Method+" "+path)
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, proxyMaxBody+1))
	if err != nil || len(body) > proxyMaxBody {
		responsesRefuse(w, http.StatusRequestEntityTooLarge, "invalid_request_error", "the model request exceeds bento's request limit")
		return
	}
	if req.Method == http.MethodPost {
		body, err = responsesRequestBody(b.account, body)
		if err != nil {
			responsesRefuse(w, http.StatusBadRequest, "invalid_request_error", err.Error())
			return
		}
	}
	held := &heldRequest{pane: pane, w: w, body: body, ping: responsesPing, codex: true, refuse: func(w http.ResponseWriter, sentence string) {
		responsesRefuse(w, http.StatusForbidden, "permission_error", sentence)
	}}
	if modelAnswerPath(path) && !a.wait(req.Context(), held) {
		return
	}
	if modelAnswerPath(path) {
		end, ok := a.beginAnswer(req.Context(), pane, held.committed)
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
		responsesRefuse(w, code, kind, msg)
	}
	key, signin, err := a.proxyKey(req.Context(), b, false)
	if err != nil {
		a.keyFailed(b.account, pane, err)
		refuse(http.StatusUnauthorized, "authentication_error", keyRefusal(b.account, err, core.SignInTrouble{}))
		return
	}
	a.keyCame(b.account)
	watch := a.watchAnswer(pane, b.account, req, path)
	if signin.APIKey && b.account.Kind == core.AccountPlan {
		watch.service = "OpenAI"
	}
	resp, err := a.responsesSend(req, b.account, path, body, key, signin)
	if err == nil && resp.StatusCode == http.StatusUnauthorized {
		if again, si, e := a.proxyKey(req.Context(), b, true); e == nil && again.Reveal() != key.Reveal() {
			resp.Body.Close()
			resp, err = a.responsesSend(req, b.account, path, body, again, si)
		}
	}
	if err != nil {
		if errors.Is(req.Context().Err(), context.Canceled) {
			watch.end(intercept.ErrAgentLeft)
			return
		}
		watch.unreachable(err)
		refuse(http.StatusBadGateway, "server_error", unreached(watch.service, err))
		return
	}
	defer resp.Body.Close()
	if held.committed && resp.StatusCode != http.StatusOK {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		watch.head(resp.StatusCode, resp.Header)
		watch.body(said)
		watch.end(nil)
		msg := "the model's API answered " + resp.Status
		if resp.StatusCode == http.StatusUnauthorized {
			msg = refusedSignInWords(b.account, said)
			said = nil
		}
		streamError(w, said, "api_error", msg)
		return
	}
	if resp.StatusCode == http.StatusUnauthorized {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, refusedSignInWords(b.account, said))
		watch.head(resp.StatusCode, resp.Header)
		watch.body(said)
		watch.end(nil)
		return
	}
	watch.head(resp.StatusCode, resp.Header)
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
		n, e := resp.Body.Read(buf)
		if n > 0 {
			if _, we := w.Write(buf[:n]); we != nil {
				watch.end(intercept.ErrAgentLeft)
				return
			}
			_ = flush.Flush()
			watch.body(buf[:n])
		}
		switch {
		case e == io.EOF:
			watch.end(nil)
			return
		case e != nil && errors.Is(req.Context().Err(), context.Canceled):
			watch.end(intercept.ErrAgentLeft)
			return
		case e != nil:
			watch.end(e)
			return
		}
	}
}

func refusedSignInWords(acc core.Account, said []byte) string {
	theirs := modelroute.Theirs(said)
	if !acc.BrowserSignIn() {
		who := "OpenAI"
		if acc.Kind == core.AccountGateway && acc.Gateway.URL != "" {
			who = proxyHost(acc.Gateway.URL)
		}
		return modelroute.KeyRefused(acc.Name, who, theirs)
	}
	return acc.Name + " needs a new sign-in: OpenAI refused it (\"" + theirs + "\"). Sign in on bento's balloon, or Settings › Accounts."
}

func responsesCall(method, path string) bool { return modelroute.ResponsesCall(method, path) }

func responsesRequestBody(acc core.Account, body []byte) ([]byte, error) {
	var keep []string
	for _, m := range acc.Gateway.Models {
		keep = append(keep, m.ID)
	}
	return modelroute.ResponsesBody(acc.Gateway.Model, keep, body)
}

func (a *App) responsesBase(acc core.Account) string {
	host := "api.openai.com"
	base := "https://api.openai.com/v1"
	if acc.Kind == core.AccountPlan {
		host, base = "chatgpt.com", "https://chatgpt.com/backend-api/codex"
	} else if acc.Kind == core.AccountGateway {
		return agent.CodexBaseURL(acc.Gateway.URL)
	}
	if u, ok := a.Accounts.OpenedURL[host]; ok {
		return strings.TrimRight(u, "/")
	}
	return base
}

func (a *App) responsesSend(req *http.Request, acc core.Account, path string, body []byte, key secrets.Value, si TerminalSignIn) (*http.Response, error) {
	route := acc
	if acc.Kind == core.AccountPlan && si.APIKey {
		route.Kind = core.AccountAPIKey
	}
	accountID := ""
	if acc.Kind == core.AccountPlan && !si.APIKey {
		accountID = si.AccountID
	}
	out, err := modelroute.ResponsesOutgoing(req.Context(), req, a.responsesBase(route), path, body, key.Reveal(), accountID)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Transport: proxyClient.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(out)
}

func responsesRefuse(w http.ResponseWriter, code int, kind, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(modelroute.ResponsesRefusal(kind, message))
}

func (a *App) codexProxySignIn(ctx context.Context, acc core.Account, fresh bool) (TerminalSignIn, error) {
	if acc.Way == core.WayTerminal && a.Accounts.Sources != nil {
		return a.sharedSignIn(ctx, core.AgentCodex, fresh)
	}
	home, err := a.codexHomeFor(acc)
	if err != nil {
		return TerminalSignIn{}, err
	}
	if acc.Way != core.WayTerminal {
		if _, err := a.waitRenewals(ctx); err != nil {
			return TerminalSignIn{}, err
		}
	}
	read := func() (TerminalSignIn, error) {
		var b []byte
		var err error
		if acc.Way == core.WayTerminal {
			b, err = readCodexStoredAuth(a.Files, ctx, home, func(ctx context.Context, account string) ([]byte, error) {
				return readCodexKeychain(ctx, a.programs(), account)
			})
		} else {
			b, err = a.Files.ReadFile(filepath.Join(home, "auth.json"))
		}
		if err != nil {
			return TerminalSignIn{}, fmt.Errorf("Codex's sign-in is unavailable: %w", err)
		}
		return parseCodexCredentials(b)
	}
	si, err := read()
	if err != nil {
		return TerminalSignIn{}, err
	}
	if acc.Way == core.WayTerminal {
		a.sawTerminalSignIn(core.AgentCodex, si)
	}
	if si.APIKey {
		return si, nil
	}
	if fresh || !si.ExpiresAt.IsZero() && si.ExpiresAt.Sub(a.clock()) < renewBefore {
		if acc.Way != core.WayTerminal {
			done, mine := a.renewing(acc.ID)
			if !mine {
				if !si.ExpiresAt.IsZero() && !a.clock().Before(si.ExpiresAt) {
					return TerminalSignIn{}, errors.New("Codex's sign-in ran out while Bento's daemon renews it")
				}
				return si, nil
			}
			defer done()
		}
		if _, err := askCodexAccount(a.Files, ctx, a.programs(), agent.ResolveCodex(a.Files), home, true, acc.Way != core.WayTerminal); err != nil {
			return TerminalSignIn{}, &codexRenewFailed{err}
		}
		a.renewedOne()
		return read()
	}
	return si, nil
}

type codexRenewFailed struct{ err error }

func (e *codexRenewFailed) Error() string {
	why := e.err.Error()
	if rest, ok := strings.CutPrefix(why, codexSilent+". "); ok {
		why = rest
	}
	if !strings.HasSuffix(why, ".") && !strings.Contains(why, " said: ") {
		why += "."
	}
	return "Codex couldn't renew its sign-in. " + why
}

func (e *codexRenewFailed) Unwrap() error { return e.err }

func parseCodexCredentials(b []byte) (TerminalSignIn, error) {
	var auth struct {
		Mode   string `json:"auth_mode"`
		APIKey string `json:"OPENAI_API_KEY"`
		Tokens *struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
			Account string `json:"account_id"`
		} `json:"tokens"`
	}
	if json.Unmarshal(b, &auth) != nil {
		return TerminalSignIn{}, errors.New("Codex's ChatGPT sign-in is unavailable; sign in again in Settings › Accounts")
	}
	mode := strings.ToLower(auth.Mode)
	api := mode == "apikey" || mode == "api_key" || mode == "api"
	if mode == "" && (auth.Tokens == nil || strings.TrimSpace(auth.Tokens.Access) == "") {
		api = true
	}
	if api {
		if key := strings.TrimSpace(auth.APIKey); key != "" {
			return TerminalSignIn{AccessToken: secrets.NewValue(key), APIKey: true}, nil
		}
		return TerminalSignIn{}, errors.New("Codex's selected API-key login has no key; sign in again in Settings › Accounts")
	}
	if mode != "" && mode != "chatgpt" && mode != "chatgptauthtokens" && mode != "chatgpt_auth_tokens" {
		return TerminalSignIn{}, fmt.Errorf("Codex's native authentication mode %q is not supported", auth.Mode)
	}
	if auth.Tokens == nil || strings.TrimSpace(auth.Tokens.Access) == "" {
		return TerminalSignIn{}, errors.New("Codex's selected ChatGPT sign-in is unavailable; sign in again in Settings › Accounts")
	}
	si := TerminalSignIn{AccessToken: secrets.NewValue(auth.Tokens.Access), RefreshToken: secrets.NewValue(auth.Tokens.Refresh), AccountID: auth.Tokens.Account}
	parts := strings.Split(auth.Tokens.Access, ".")
	if len(parts) == 3 {
		claims, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err == nil {
			var c struct {
				Expires int64 `json:"exp"`
				Auth    struct {
					Account string `json:"chatgpt_account_id"`
					Plan    string `json:"chatgpt_plan_type"`
				} `json:"https://api.openai.com/auth"`
			}
			if json.Unmarshal(claims, &c) == nil {
				if c.Expires > 0 {
					si.ExpiresAt = time.Unix(c.Expires, 0)
				}
				if si.AccountID == "" {
					si.AccountID = c.Auth.Account
				}
				si.SubscriptionType = c.Auth.Plan
			}
		}
	}
	return si, nil
}
