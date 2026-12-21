package remenvserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const (
	ProviderAnthropic = remenv.ProviderAnthropic
	ProviderResponses = remenv.ProviderResponses
	ProviderCodex     = remenv.ProviderCodex
)

var ProviderPaths = map[string][]string{
	ProviderAnthropic: {"POST /v1/messages", "POST /v1/messages/count_tokens", "GET /v1/models", "GET /v1/models/{id}"},
	ProviderResponses: {"POST /v1/responses", "POST /v1/responses/compact", "GET /v1/models"},
	ProviderCodex:     {"POST /v1/responses", "POST /v1/responses/compact", "GET /v1/models"},
}

type modelRoute struct {
	acc       *remenvv1.AgentAccount
	providers []*remenvv1.ProviderAccount
	shell     bool
	owner     *modelOwner
}

func routeOfStart(r *remenvv1.StartAgentRequest) modelRoute {
	return modelRoute{acc: r.GetAccount(), providers: r.GetProviders(), shell: r.GetShell(), owner: &modelOwner{}}
}

func shellCodexAddr(modelAddr string) string { return modelAddr + "/" + ProviderCodex }

func checkProviders(ps []*remenvv1.ProviderAccount) error {
	seen := map[string]bool{}
	for _, p := range ps {
		if _, ok := ProviderPaths[p.GetProvider()]; !ok {
			return fmt.Errorf("%q is no provider bento passes", p.GetProvider())
		}
		if seen[p.GetProvider()] {
			return fmt.Errorf("the provider %s is named twice", p.GetProvider())
		}
		seen[p.GetProvider()] = true
		acc := p.GetAccount()
		if acc == nil {
			if p.GetProvider() != ProviderAnthropic {
				return errors.New("the Responses provider runs on an account the Mac handed over")
			}
			continue
		}
		if err := checkAgentAccount(acc); err != nil {
			return err
		}
		if p.GetProvider() == ProviderAnthropic && acc.GetKind() == remenv.KeyChatGPT {
			return errors.New("a ChatGPT sign-in is no Anthropic account")
		}
		if p.GetProvider() == ProviderCodex && !codexAccount(acc) {
			return errors.New("a shell's Codex runs on an account of Codex's")
		}
		if signInAccount(acc) {
			return errors.New("a Claude plan is Claude Code's own, never a provider's of OpenCode")
		}
	}
	return nil
}

func (s *Server) providersHandler(device string, ps []*remenvv1.ProviderAccount, owner *modelOwner) http.Handler {
	by := map[string]http.Handler{}
	for _, p := range ps {
		switch p.GetProvider() {
		case ProviderAnthropic:
			by[ProviderAnthropic] = s.countedAnswers(device, owner, p.GetAccount().GetId(), intercept.Claude{}, anthropicAnswer, s.anthropicHandler(device, p.GetAccount()))
		case ProviderResponses, ProviderCodex:
			by[p.GetProvider()] = s.countedAnswers(device, owner, p.GetAccount().GetId(), intercept.Responses{}, responsesAnswer, s.responsesHandler(device, p.GetAccount()))
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		h, ok := by[name]
		target, query, hasQuery := strings.Cut(r.RequestURI, "?")
		inner, cut := strings.CutPrefix(target, "/"+name)
		if !ok || !cut || !strings.HasPrefix(inner, "/") || r.URL.RawPath != "" || !providerPath(name, r.Method, "/"+rest) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"type": "permission_error", "message": "bento passes only the model's requests, not " + r.Method + " " + r.URL.Path}})
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + rest
		r2.RequestURI = inner
		if hasQuery {
			r2.RequestURI += "?" + query
		}
		h.ServeHTTP(w, r2)
	})
}

func providerPath(provider, method, p string) bool {
	for _, c := range ProviderPaths[provider] {
		m, path, _ := strings.Cut(c, " ")
		if m != method {
			continue
		}
		if prefix, ok := strings.CutSuffix(path, "{id}"); ok {
			if id, ok := strings.CutPrefix(p, prefix); ok && id != "." && id != ".." && modelID.MatchString(id) {
				return true
			}
			continue
		}
		if p == path {
			return true
		}
	}
	return false
}

type handRoute struct {
	handAccount
	Providers []handProvider `json:"providers,omitempty"`
	Shell     bool           `json:"shell,omitempty"`
	Term      string         `json:"term,omitempty"`
}

type handProvider struct {
	Provider string       `json:"provider"`
	Account  *handAccount `json:"account,omitempty"`
}

func handOf(a *remenvv1.AgentAccount) *handAccount {
	if a == nil {
		return nil
	}
	return &handAccount{ID: a.GetId(), Kind: a.GetKind(), Agent: a.GetAgent(), Opus: a.GetOpus(), Sonnet: a.GetSonnet(), Haiku: a.GetHaiku()}
}

func (h *handAccount) account() *remenvv1.AgentAccount {
	if h == nil || h.ID == "" {
		return nil
	}
	return &remenvv1.AgentAccount{Id: h.ID, Kind: h.Kind, Agent: h.Agent, Opus: h.Opus, Sonnet: h.Sonnet, Haiku: h.Haiku}
}

func handOfRoute(r modelRoute) (json.RawMessage, error) {
	if r.acc == nil && len(r.providers) == 0 && r.owner.get() == "" {
		return nil, nil
	}
	h := handRoute{Term: r.owner.get(), Shell: r.shell}
	if a := handOf(r.acc); a != nil {
		h.handAccount = *a
	}
	for _, p := range r.providers {
		h.Providers = append(h.Providers, handProvider{Provider: p.GetProvider(), Account: handOf(p.GetAccount())})
	}
	return json.Marshal(h)
}

func routeOf(raw json.RawMessage) (modelRoute, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return modelRoute{owner: &modelOwner{}}, nil
	}
	var h handRoute
	if err := json.Unmarshal(raw, &h); err != nil {
		return modelRoute{}, fmt.Errorf("its account: %w", err)
	}
	r := modelRoute{acc: h.handAccount.account(), shell: h.Shell, owner: &modelOwner{term: h.Term}}
	for _, p := range h.Providers {
		r.providers = append(r.providers, &remenvv1.ProviderAccount{Provider: p.Provider, Account: p.Account.account()})
	}
	if err := checkAgentAccount(r.acc); err != nil {
		return modelRoute{}, err
	}
	if err := checkProviders(r.providers); err != nil {
		return modelRoute{}, err
	}
	return r, nil
}

func anthropicAnswer(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/v1/messages")
}

func responsesAnswer(r *http.Request) bool {
	return r.Method == http.MethodPost && (strings.HasSuffix(r.URL.Path, "/v1/responses") || strings.HasSuffix(r.URL.Path, "/v1/responses/compact"))
}
