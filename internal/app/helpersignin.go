package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/chatgptauth"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/helper"
)

type renewal struct {
	mu      sync.Mutex
	shut    bool
	open    chan struct{}
	running sync.RWMutex
	gen     int
}

func (r *renewal) shutUntilAdopted() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.shut {
		r.shut, r.open = true, make(chan struct{})
	}
}

func (r *renewal) openRenewals() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.shut {
		r.shut = false
		close(r.open)
	}
}

func (a *App) renewalGate() {
	for _, p := range a.State.KeptPanes() {
		if p.HelperTerm == "" || a.hooks == nil {
			continue
		}
		a.helperRun.renewal.shutUntilAdopted()
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			_, _ = a.helperRelay(ctx)
		})
		return
	}
}

func (a *App) waitRenewals(ctx context.Context) (waited bool, err error) {
	r := &a.helperRun.renewal
	r.mu.Lock()
	shut, open := r.shut, r.open
	r.mu.Unlock()
	if !shut {
		return false, nil
	}
	select {
	case <-open:
		return true, nil
	case <-ctx.Done():
		return true, errors.New("Bento's daemon may hold a newer sign-in: it waits until Bento reaches it")
	}
}

func (a *App) renewing(id core.ID) (done func(), ok bool) {
	r := &a.helperRun.renewal
	r.running.RLock()
	if a.helperRenews(id) {
		r.running.RUnlock()
		return nil, false
	}
	r.mu.Lock()
	shut := r.shut
	r.mu.Unlock()
	if shut {
		r.running.RUnlock()
		return nil, false
	}
	return r.running.RUnlock, true
}

func (a *App) renewedOne() {
	r := &a.helperRun.renewal
	r.mu.Lock()
	r.gen++
	r.mu.Unlock()
}

func (a *App) renewedGen() int {
	r := &a.helperRun.renewal
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.gen
}

func SignInKeeper(fsys files.FS, progs Programs, root string) func(helper.SignIn) error {
	return helperApp(fsys, progs, root).keepRenewed
}

func (a *App) keepRenewed(s helper.SignIn) error {
	id := core.ID(s.Account)
	switch s.Kind {
	case helper.SignInChatGPT:
		home, err := a.codexHomeOf(id)
		if err != nil {
			return err
		}
		return a.keepCodexAuth(home, s)
	}
	return fmt.Errorf("a renewed sign-in of a kind bento doesn't keep: %s", s.Kind)
}

func (a *App) keepCodexAuth(home string, s helper.SignIn) error {
	path := filepath.Join(home, "auth.json")
	b, err := a.Files.ReadFile(path)
	if err != nil {
		return fmt.Errorf("Codex's sign-in there: %w", err)
	}
	var auth map[string]any
	if err := json.Unmarshal(b, &auth); err != nil {
		return fmt.Errorf("Codex's sign-in there: %w", err)
	}
	tokens, _ := auth["tokens"].(map[string]any)
	if tokens == nil {
		tokens = map[string]any{}
	}
	tokens["access_token"], tokens["refresh_token"] = s.Access, s.Refresh
	if s.IDToken != "" {
		tokens["id_token"] = s.IDToken
	}
	auth["tokens"] = tokens
	if !s.LastRefresh.IsZero() {
		auth["last_refresh"] = s.LastRefresh.UTC().Format(time.RFC3339Nano)
	}
	out, err := json.MarshalIndent(auth, "", "  ")
	if err != nil {
		return err
	}
	return a.Files.WriteFile(path, out, 0o600)
}

func (a *App) keptSignIn(acc core.Account) (helper.SignIn, bool) {
	if acc.Kind != core.AccountPlan || acc.Way != core.WayBrowser {
		return helper.SignIn{}, false
	}
	switch acc.Agent.Name() {
	case string(core.AgentCodex):
		home, err := a.codexHomeOf(acc.ID)
		if err != nil {
			return helper.SignIn{}, false
		}
		b, err := a.Files.ReadFile(filepath.Join(home, "auth.json"))
		if err != nil {
			return helper.SignIn{}, false
		}
		var auth struct {
			Tokens *struct {
				ID      string `json:"id_token"`
				Access  string `json:"access_token"`
				Refresh string `json:"refresh_token"`
			} `json:"tokens"`
			LastRefresh time.Time `json:"last_refresh"`
		}
		if json.Unmarshal(b, &auth) != nil || auth.Tokens == nil || auth.Tokens.Access == "" || auth.Tokens.Refresh == "" {
			return helper.SignIn{}, false
		}
		url := chatgptauth.TokenURL
		if u, ok := a.Accounts.OpenedURL["auth.openai.com"]; ok {
			url = u + "/oauth/token"
		}
		return helper.SignIn{Account: string(acc.ID), Kind: helper.SignInChatGPT, Access: auth.Tokens.Access, Refresh: auth.Tokens.Refresh,
			IDToken: auth.Tokens.ID, LastRefresh: auth.LastRefresh, TokenURL: url}, true
	}
	return helper.SignIn{}, false
}

func (a *App) codexAccountID(acc core.Account) string {
	home, err := a.codexHomeOf(acc.ID)
	if err != nil {
		return ""
	}
	b, err := a.Files.ReadFile(filepath.Join(home, "auth.json"))
	if err != nil {
		return ""
	}
	si, err := parseCodexCredentials(b)
	if err != nil {
		return ""
	}
	return si.AccountID
}
