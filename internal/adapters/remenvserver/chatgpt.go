package remenvserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/bento/internal/adapters/chatgptauth"
	"github.com/ThreeDotsLabs/bento/internal/httppool"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (s *Server) chatgptAccess(ctx context.Context, device, account string, forced bool) (string, string, error) {
	mu := s.keys.renewLock(device, account)
	mu.Lock()
	defer mu.Unlock()
	s.keys.renewing.RLock()
	defer s.keys.renewing.RUnlock()
	k, ok := s.keys.get(device, account)
	if !ok || k.kind != remenv.KeyChatGPT {
		return "", "", chatgptauth.ErrGone
	}
	reason := chatgptauth.Due(k.key, k.lastRefresh, time.Now())
	if forced {
		reason = "unauthorized_recovery"
	}
	if reason == "" {
		return k.key, k.accountID, nil
	}
	renewed, err := chatgptauth.Renew(context.WithoutCancel(ctx), k.refresh, reason)
	switch {
	case errors.Is(err, chatgptauth.ErrGone):
		s.keys.forget(device, account)
		s.keys.notify(device, &remenvv1.KeyRenewed{Account: account, Gone: true})
		s.logf("an account's ChatGPT sign-in can't be renewed any more: forgotten")
		return "", "", err
	case err != nil:
		return k.key, k.accountID, nil
	}
	if cur, ok := s.keys.get(device, account); !ok || cur.refresh != k.refresh {
		if renewed.Refresh != "" {
			go func() { _ = chatgptauth.Revoke(context.Background(), renewed.Refresh) }()
		}
		return "", "", chatgptauth.ErrGone
	}
	k.key, k.lastRefresh = renewed.Access, time.Now()
	if renewed.Refresh != "" {
		k.refresh = renewed.Refresh
	}
	if renewed.ID != "" {
		k.idToken = renewed.ID
	}
	_ = s.keys.put(device, account, k)
	s.keys.notify(device, &remenvv1.KeyRenewed{Account: account, AccessToken: k.key, RefreshToken: k.refresh, IdToken: k.idToken, LastRefresh: timestamppb.New(k.lastRefresh)})
	s.logf("an account's ChatGPT sign-in was renewed (kept in memory only)")
	return k.key, k.accountID, nil
}

var modelClient = &http.Client{Transport: httppool.PassThrough(), CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

var (
	chatgptBase = "https://chatgpt.com/backend-api/codex"
	openaiBase  = "https://api.openai.com/v1"
)

func responsesPath(r *http.Request) (string, bool) {
	target, _, _ := strings.Cut(r.RequestURI, "?")
	if r.URL.RawPath != "" || strings.Contains(target, "%") {
		return "", false
	}
	p, m := r.URL.Path, r.Method
	switch {
	case m == http.MethodPost && (p == "/v1/responses" || p == "/v1/responses/compact"):
		return strings.TrimPrefix(p, "/v1"), true
	case m == http.MethodGet && p == "/v1/models":
		return "/models", true
	}
	return "", false
}

func (s *Server) responsesHandler(device string, acc *remenvv1.AgentAccount) http.Handler {
	var gw http.RoundTripper
	var gwOnce sync.Once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refuse := func(code int, kind, msg string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"type": kind, "message": "bento: " + msg}})
		}
		if r.Header.Get("Authorization") != "Bearer "+AgentStandIn {
			refuse(http.StatusUnauthorized, "authentication_error", "this agent's requests carry bento's stand-in only")
			return
		}
		p, ok := responsesPath(r)
		if !ok {
			refuse(http.StatusForbidden, "permission_error", "bento passes only the model's requests, not "+r.Method+" "+r.URL.Path)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxResponsesBody+1))
		if err != nil || len(body) > maxResponsesBody {
			refuse(http.StatusBadRequest, "invalid_request_error", "the request is over its size limit")
			return
		}
		k, ok := s.keys.get(device, acc.GetId())
		if !ok {
			refuse(http.StatusUnauthorized, "authentication_error", "this remote environment holds no key for this agent's account: hand it over on its page")
			return
		}
		if k.agent != "codex" {
			refuse(http.StatusForbidden, "permission_error", "this account's key was handed over for Claude Code, not Codex")
			return
		}
		base, client := openaiBase, modelClient
		auth, accountID := k.key, ""
		switch k.kind {
		case remenv.KeyChatGPT:
			base = chatgptBase
			if auth, accountID, err = s.chatgptAccess(r.Context(), device, acc.GetId(), false); err != nil {
				refuse(http.StatusUnauthorized, "authentication_error", err.Error())
				return
			}
		case remenv.KeyGateway:
			gwOnce.Do(func() { gw = gatewayTransport() })
			base = strings.TrimSuffix(k.gateway.String(), "/")
			if !strings.HasSuffix(base, "/v1") {
				base += "/v1"
			}
			client = &http.Client{Transport: gw, CheckRedirect: modelClient.CheckRedirect}
		}
		send := func(auth, accountID string) (*http.Response, error) {
			out, err := http.NewRequestWithContext(r.Context(), r.Method, base+p, bytes.NewReader(body))
			if err != nil {
				return nil, err
			}
			out.URL.RawQuery = r.URL.RawQuery
			for _, name := range []string{"Content-Type", "Accept", "OpenAI-Beta", "Session-Id", "X-Client-Request-Id", "Originator", "Version", "User-Agent"} {
				if vs := r.Header.Values(name); len(vs) > 0 {
					out.Header[name] = append([]string(nil), vs...)
				}
			}
			out.Header.Set("Authorization", "Bearer "+auth)
			if accountID != "" {
				out.Header.Set("ChatGPT-Account-Id", accountID)
			}
			return client.Do(out)
		}
		resp, err := send(auth, accountID)
		if err == nil && resp.StatusCode == http.StatusUnauthorized && k.kind == remenv.KeyChatGPT {
			_ = resp.Body.Close()
			if auth, accountID, err = s.chatgptAccess(r.Context(), device, acc.GetId(), true); err != nil {
				refuse(http.StatusUnauthorized, "authentication_error", err.Error())
				return
			}
			resp, err = send(auth, accountID)
		}
		if err != nil {
			refuse(http.StatusBadGateway, "api_error", "the model's API didn't answer: "+err.Error())
			return
		}
		defer resp.Body.Close()
		copyAnswerHeader(w.Header(), resp.Header)
		w.WriteHeader(resp.StatusCode)
		flush := http.NewResponseController(w)
		buf := make([]byte, 32<<10)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := w.Write(buf[:n]); werr != nil {
					return
				}
				_ = flush.Flush()
			}
			if err != nil {
				return
			}
		}
	})
}

func (k *keys) renewLock(device, account string) *sync.Mutex {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.locks == nil {
		k.locks = map[string]*sync.Mutex{}
	}
	id := device + "/" + account
	if k.locks[id] == nil {
		k.locks[id] = &sync.Mutex{}
	}
	return k.locks[id]
}

func (k *keys) chatgptAccounts(device string) []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []string
	for account, s := range k.by[device] {
		if s.kind == remenv.KeyChatGPT {
			out = append(out, account)
		}
	}
	slices.Sort(out)
	return out
}

func (k *keys) forgetChatGPT(device, account string) string {
	mu := k.renewLock(device, account)
	mu.Lock()
	defer mu.Unlock()
	s, ok := k.get(device, account)
	k.forget(device, account)
	if !ok || s.kind != remenv.KeyChatGPT {
		return ""
	}
	return s.refresh
}

func (k *keys) endWatches(device string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for c := range k.watchers[device] {
		close(c)
	}
	delete(k.watchers, device)
}

func (k *keys) watch(device string) (<-chan *remenvv1.KeyRenewed, func()) {
	c := make(chan *remenvv1.KeyRenewed, 16)
	k.mu.Lock()
	if k.watchers == nil {
		k.watchers = map[string]map[chan *remenvv1.KeyRenewed]bool{}
	}
	if k.watchers[device] == nil {
		k.watchers[device] = map[chan *remenvv1.KeyRenewed]bool{}
	}
	k.watchers[device][c] = true
	k.mu.Unlock()
	return c, func() {
		k.mu.Lock()
		if k.watchers[device][c] {
			delete(k.watchers[device], c)
		}
		k.mu.Unlock()
	}
}

func (k *keys) notify(device string, r *remenvv1.KeyRenewed) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for c := range k.watchers[device] {
		select {
		case c <- r:
		default:
		}
	}
}

func (x accountsService) WatchKeys(r *remenvv1.TokenStateRequest, out remenvv1.Accounts_WatchKeysServer) error {
	dev, _, err := deviceOf(r.GetDevice())
	if err != nil {
		return err
	}
	if err := x.s.refuseTakenBack(dev); err != nil {
		return err
	}
	c, stop := x.s.keys.watch(dev)
	defer stop()
	for {
		select {
		case <-out.Context().Done():
			return nil
		case k, open := <-c:
			if !open {
				return x.s.refuseTakenBack(dev)
			}
			if err := out.Send(k); err != nil {
				return err
			}
		}
	}
}

func (s *Server) renewHeld(ctx context.Context) {
	defer s.recovered("renewing ChatGPT's and OpenCode's sign-ins", nil)
	t := time.NewTicker(chatgptRenewEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		type due struct {
			device, account string
			opencode        bool
		}
		var all []due
		now := time.Now()
		s.keys.mu.Lock()
		for dev, accs := range s.keys.by {
			for acc, k := range accs {
				switch {
				case k.kind == remenv.KeyChatGPT && chatgptauth.Due(k.key, k.lastRefresh, now) != "":
					all = append(all, due{dev, acc, false})
				case k.kind == remenv.KeyOpencode && opencodeDue(k.expires, now, opencodeRenewAhead):
					all = append(all, due{dev, acc, true})
				}
			}
		}
		s.keys.mu.Unlock()
		for _, d := range all {
			if d.opencode {
				_, _ = s.opencodeRenewIf(ctx, d.device, d.account, false, opencodeRenewAhead)
				continue
			}
			_, _, _ = s.chatgptAccess(ctx, d.device, d.account, false)
		}
	}
}

const chatgptRenewEvery = time.Hour

func (s *Server) startRenewing() {
	s.keys.renewOnce.Do(func() {
		go s.renewHeld(context.Background())
	})
}
