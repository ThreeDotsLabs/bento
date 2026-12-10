package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/outside"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func (a *App) loadSpaceAccounts(now time.Time, sp core.Space, f spacefile.File) {
	accts := slices.Clone(f.Accounts)
	for i := range accts {
		accts[i].Mine = f.IsMine("accounts", accts[i].Name)
	}
	hasClaude := slices.ContainsFunc(accts, func(x core.Account) bool { return x.Agent.Name() == string(core.AgentClaude) })
	if !hasClaude {
		if legacy, ok := core.LegacySignIn(f.Sandbox, sp.Name); ok {
			legacy.ID = core.ID("space-" + string(sp.ID) + "-signin")
			legacy.Mine = f.IsMine("sandbox", "secrets")
			accts = append(accts, legacy)
		}
	}
	for i := range accts {
		team := teamAccountText(f, sp.Name, accts[i].Name)
		accts[i].OverTeam = accts[i].Mine && team != ""
		seen, ok := sp.AccountsSeen[accts[i].Name]
		accts[i].TeamChanged = accts[i].OverTeam && ok && seen != team
	}
	if !slices.EqualFunc(accts, sp.Accounts, sameAccount) {
		a.apply(now, core.SetSpaceAccounts{SpaceID: sp.ID, Accounts: accts})
		a.rebindAccounts()
	}
	a.apply(now, core.SetSpaceAccount{SpaceID: sp.ID, Name: f.Account, Mine: f.AccountMine(), FromFile: true})
}

func sameAccount(x, y core.Account) bool {
	x.ID, y.ID, x.SpaceID, y.SpaceID = "", "", "", ""
	return slices.Equal(x.Sources, y.Sources) && slices.Equal(x.Gets, y.Gets) &&
		x.Name == y.Name && x.Agent == y.Agent && x.Kind == y.Kind && x.Way == y.Way && x.Value == y.Value &&
		x.Keep == y.Keep && x.Handover == y.Handover && x.KeyVar == y.KeyVar && x.Gateway.Equal(y.Gateway) &&
		x.Mine == y.Mine && x.OverTeam == y.OverTeam && x.TeamChanged == y.TeamChanged && x.FromSecret == y.FromSecret
}

func (a *App) saveSpaceAccount(now time.Time, ev core.SpaceAccountChanged) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok || sp.Path == "" {
		return
	}
	root := expandPath(a.Files, sp.Path)
	layer := spacefile.Mine
	if ev.Project {
		layer = spacefile.Project
	}
	if err := spacefile.SetAccount(a.Files, root, layer, ev.Name); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: spaceWriteWords(a.State.PlaceNameOfPath(root), root, err) + ".\nThe space keeps the change until bento quits.", SpacePath: sp.Path}})
		return
	}
	if f, err := spacefile.Read(a.Files, root); err == nil {
		a.spaceFiles[sp.ID] = f.Hash
	}
}

type AccountsConfig struct {
	Tokens         TokenStore
	Sources        KeySources
	Now            func() time.Time
	Ask            func(ctx context.Context, acc core.Account, key secrets.Value) AccountTest
	Models         func(ctx context.Context, base string, key secrets.Value) ([]GatewayModel, error)
	CodexHomes     string
	CodexHome      string
	ClaudeHomes    string
	ClaudeSessions string
	SandboxClaude  func(core.SandboxType) SandboxClaude
	CADir          string
	OpenedURL      map[string]string
	TunnelTo       map[string]string
	Intercept      func(core.AgentKind) intercept.Provider
	StallAfter     time.Duration
	HoldPing       time.Duration
	SignInProgram  func(core.AgentKind) string
	TestProgram    func(core.AgentKind) string
	TestFor        time.Duration
	SignInDir      string
	ForgetKeychain func(service string) error
	APILog         *LineLog
	PassedOn       outside.PassedOn
}

type TokenStore interface {
	Get(id core.ID) (string, error)
	Set(id core.ID, token string) error
}

func (a *App) accountTokens() TokenStore {
	if a.Accounts.Tokens != nil {
		return a.Accounts.Tokens
	}
	return storedTokens{store: a.secrets()}
}

type storedTokens struct{ store secretStore }

const accountsService = "bento accounts"

func (k storedTokens) Get(id core.ID) (string, error) {
	v, err := k.store.find(accountsService, string(id))
	if errors.Is(err, errNoSecret) {
		return "", errors.New("no token stored for this account")
	}
	return v, err
}

func (k storedTokens) Set(id core.ID, token string) error {
	if token == "" {
		return k.store.remove(accountsService, string(id))
	}
	return k.store.add(accountsService, string(id), token)
}
