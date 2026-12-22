package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

var errNoRemEnvChatGPT = errors.New("no ChatGPT sign-in of the remote environment's own yet")

type remEnvChatGPT struct {
	Access      string    `json:"access"`
	Refresh     string    `json:"refresh"`
	IDToken     string    `json:"idToken"`
	AccountID   string    `json:"accountId"`
	LastRefresh time.Time `json:"lastRefresh"`
}

func remEnvChatGPTItem(id, account core.ID) string {
	return string(id) + "/chatgpt/" + string(account)
}

func chatgptAccount(acc core.Account) bool {
	return acc.Agent.Name() == string(core.AgentCodex) && acc.Kind == core.AccountPlan
}

func (a *App) readRemEnvChatGPT(id, account core.ID) (remEnvChatGPT, error) {
	raw, err := a.remEnvTokens().Get(remEnvChatGPTItem(id, account))
	if err != nil || raw == "" {
		return remEnvChatGPT{}, errNoRemEnvChatGPT
	}
	var si remEnvChatGPT
	if json.Unmarshal([]byte(raw), &si) != nil || si.Refresh == "" {
		return remEnvChatGPT{}, errNoRemEnvChatGPT
	}
	return si, nil
}

func (a *App) keepRemEnvChatGPT(id, account core.ID, si remEnvChatGPT) error {
	if si.Refresh == "" {
		return a.remEnvTokens().Set(remEnvChatGPTItem(id, account), "")
	}
	b, _ := json.Marshal(si)
	return a.remEnvTokens().Set(remEnvChatGPTItem(id, account), string(b))
}

func (a *App) signInChatGPTFor(ctx context.Context, id core.ID, acc core.Account) (remEnvChatGPT, error) {
	if a.RemEnvs.CodexSignIn == nil {
		return remEnvChatGPT{}, errors.New("this bento can't run Codex's sign-in")
	}
	raw, err := a.RemEnvs.CodexSignIn(ctx)
	if err != nil {
		return remEnvChatGPT{}, fmt.Errorf("Codex's sign-in didn't end: %w", err)
	}
	si, err := parseRemEnvChatGPT(raw)
	if err != nil {
		return remEnvChatGPT{}, err
	}
	if si.LastRefresh.IsZero() {
		si.LastRefresh = a.now()
	}
	if err := a.keepRemEnvChatGPT(id, acc.ID, si); err != nil {
		return remEnvChatGPT{}, secretFailedErr("bento couldn't keep the sign-in in the Keychain", err)
	}
	return si, nil
}

func parseRemEnvChatGPT(raw []byte) (remEnvChatGPT, error) {
	var auth struct {
		Tokens *struct {
			ID      string `json:"id_token"`
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
			Account string `json:"account_id"`
		} `json:"tokens"`
		LastRefresh time.Time `json:"last_refresh"`
	}
	if json.Unmarshal(raw, &auth) != nil || auth.Tokens == nil || auth.Tokens.Access == "" || auth.Tokens.Refresh == "" {
		return remEnvChatGPT{}, errors.New("Codex's sign-in gave no ChatGPT sign-in: sign in with ChatGPT, not an API key")
	}
	si := remEnvChatGPT{Access: auth.Tokens.Access, Refresh: auth.Tokens.Refresh, IDToken: auth.Tokens.ID, AccountID: auth.Tokens.Account, LastRefresh: auth.LastRefresh}
	if si.AccountID == "" {
		si.AccountID = chatgptAccountID(si.IDToken)
	}
	if si.AccountID == "" {
		return remEnvChatGPT{}, errors.New("Codex's sign-in names no ChatGPT account")
	}
	return si, nil
}

func chatgptAccountID(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var c struct {
		Auth struct {
			Account string `json:"chatgpt_account_id"`
		} `json:"https://api.openai.com/auth"`
	}
	_ = json.Unmarshal(b, &c)
	return c.Auth.Account
}

func chatgptKey(acc core.Account, si remEnvChatGPT) remenv.RemEnvKey {
	return remenv.RemEnvKey{Account: string(acc.ID), Kind: remenv.KeyChatGPT, Agent: string(core.AgentCodex), Key: si.Access,
		Refresh: si.Refresh, IDToken: si.IDToken, AccountID: si.AccountID, LastRefresh: si.LastRefresh}
}

func (a *App) watchKeys(h core.RemEnv) {
	a.remEnvWatch("keys", h, func(ctx context.Context) {
		api, release, err := a.remEnvAPI(h)
		if err != nil {
			return
		}
		defer release()
		_ = api.WatchKeys(ctx, func(r remenv.KeyRenewed) {
			if r.Account == remEnvOpencodeAccount {
				a.remEnvOpencodeRenewed(h, r)
				return
			}
			account := core.ID(r.Account)
			if a.keyTakenBack(h.ID, account) {
				return
			}
			if r.Gone {
				_ = a.keepRemEnvChatGPT(h.ID, account, remEnvChatGPT{})
				a.post(func() { a.offerChatGPTSignIn(h.ID, account) })
				return
			}
			si, err := a.readRemEnvChatGPT(h.ID, account)
			if err != nil {
				return
			}
			si.Access, si.LastRefresh = r.Access, r.LastRefresh
			if r.Refresh != "" {
				si.Refresh = r.Refresh
			}
			if r.IDToken != "" {
				si.IDToken = r.IDToken
			}
			_ = a.keepRemEnvChatGPT(h.ID, account, si)
		})
	})
}

func (a *App) offerChatGPTSignIn(id, account core.ID) {
	h, ok := a.State.RemEnv(id)
	acc, aok := a.State.Account(account)
	if !ok || !aok {
		return
	}
	title := "Sign in to ChatGPT again for " + h.Name
	for _, n := range a.State.Notices {
		if n.Title == title {
			return
		}
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{
		Title:   title,
		Body:    "Its own ChatGPT sign-in for " + acc.Name + " ran out or was removed: Codex agents there wait. Your browser opens once, on this Mac.",
		Actions: []core.NoticeAction{{Label: "Sign In Again", Cmd: core.SignInRemEnvChatGPTAgain{ID: id, Account: account}}},
	}})
}
