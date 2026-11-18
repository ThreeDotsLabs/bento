package app

import (
	"bytes"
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
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

func (a *App) responsesProxy(pane core.ID, path string, w http.ResponseWriter, req *http.Request) {
	a.keys.mu.Lock()
	b, bound := a.keys.panes[pane]
	a.keys.mu.Unlock()
	if !bound || !b.proxy || b.account.Agent != core.AgentCodex {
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
		refuse(http.StatusUnauthorized, "authentication_error", "bento couldn't get "+b.account.Name+"'s key: "+err.Error())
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
		refuse(http.StatusBadGateway, "server_error", "bento couldn't reach the selected model service")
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
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Detail string `json:"detail"`
	}
	theirs := ""
	if json.Unmarshal(said, &e) == nil {
		theirs = firstNonEmpty(e.Error.Message, e.Detail)
	}
	if theirs == "" {
		theirs = firstLine(strings.TrimSpace(string(said)))
	}
	if theirs == "" {
		theirs = "401 Unauthorized"
	}
	if !acc.BrowserSignIn() {
		who := "OpenAI"
		if acc.Kind == core.AccountGateway && acc.Gateway.URL != "" {
			who = proxyHost(acc.Gateway.URL)
		}
		return acc.Name + "'s key was refused by " + who + " (\"" + theirs + "\"). Check the key in Settings › Accounts."
	}
	return acc.Name + " needs a new sign-in: OpenAI refused it (\"" + theirs + "\"). Sign in again from bento's balloon or Settings › Accounts."
}

func responsesCall(method, path string) bool {
	return method == http.MethodPost && (path == "/v1/responses" || path == "/v1/responses/compact") ||
		method == http.MethodGet && path == "/v1/models"
}

func responsesRequestBody(acc core.Account, body []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, errors.New("the Responses request must be a JSON object")
	}
	if id := fields["previous_response_id"]; len(id) > 0 && string(id) != "null" && string(id) != `""` {
		return nil, errors.New("account-independent requests require full conversation input, not previous_response_id")
	}
	if acc.Gateway.Model != "" {
		fields["model"], _ = json.Marshal(acc.Gateway.Model)
	}
	return json.Marshal(fields)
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
	path = strings.TrimPrefix(path, "/v1")
	route := acc
	if acc.Kind == core.AccountPlan && si.APIKey {
		route.Kind = core.AccountAPIKey
	}
	out, err := http.NewRequestWithContext(req.Context(), req.Method, a.responsesBase(route)+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out.URL.RawQuery = req.URL.RawQuery
	for _, name := range []string{"Content-Type", "Accept", "OpenAI-Beta", "Session-Id", "X-Client-Request-Id", "Originator", "Version", "User-Agent"} {
		if vs := req.Header.Values(name); len(vs) > 0 {
			out.Header[name] = append([]string(nil), vs...)
		}
	}
	out.Header.Set("Authorization", "Bearer "+key.Reveal())
	if acc.Kind == core.AccountPlan && !si.APIKey && si.AccountID != "" {
		out.Header.Set("ChatGPT-Account-Id", si.AccountID)
	}
	client := &http.Client{Transport: proxyClient.Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return client.Do(out)
}

func responsesRefuse(w http.ResponseWriter, code int, kind, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"type": kind, "message": message}})
}

func (a *App) codexProxySignIn(ctx context.Context, acc core.Account, fresh bool) (TerminalSignIn, error) {
	if acc.Way == core.WayTerminal && a.Accounts.Sources != nil {
		return a.sharedSignIn(ctx, core.AgentCodex, fresh)
	}
	home, err := a.codexHomeFor(acc)
	if err != nil {
		return TerminalSignIn{}, err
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
	if si.APIKey {
		return si, nil
	}
	if fresh || !si.ExpiresAt.IsZero() && si.ExpiresAt.Sub(a.clock()) < renewBefore {
		if _, err := askCodexAccount(a.Files, ctx, a.programs(), agent.ResolveCodex(a.Files), home, true, acc.Way != core.WayTerminal); err != nil {
			return TerminalSignIn{}, fmt.Errorf("Codex couldn't renew its sign-in: %w", err)
		}
		return read()
	}
	return si, nil
}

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
