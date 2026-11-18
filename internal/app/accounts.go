package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/term"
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
		x.Keep == y.Keep && x.Handover == y.Handover && x.KeyVar == y.KeyVar && x.Gateway == y.Gateway &&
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
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't write " + layer.Rel(), Body: err.Error() + "\nThe space keeps the change until bento quits.", SpacePath: sp.Path}})
		return
	}
	if f, err := spacefile.Read(a.Files, root); err == nil {
		a.spaceFiles[sp.ID] = f.Hash
	}
}

const SandboxTokenName = "Sandbox token"

func (a *App) migrateAccounts(now time.Time) {
	if a.State.Settings.AccountsMigrated {
		return
	}
	if !slices.ContainsFunc(a.State.Spaces, func(sp core.Space) bool { return sp.Sandbox.Type != core.SandboxNone }) {
		return
	}
	defer a.apply(now, core.MarkAccountsMigrated{})
	tok, err := a.signInStore().Get()
	if err != nil || tok == "" {
		return
	}
	if _, ok := a.State.AccountNamed("", core.AgentClaude, SandboxTokenName); !ok {
		a.apply(now, core.AddAccount{Account: core.Account{Name: SandboxTokenName, Agent: core.AgentClaude, Kind: core.AccountPlan, Way: core.WayPaste}})
	}
	acc, ok := a.State.AccountNamed("", core.AgentClaude, SandboxTokenName)
	if !ok {
		return
	}
	if err := a.accountTokens().Set(acc.ID, tok); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't move the sandbox token", Body: err.Error() + "\nSettings › Accounts: sign the account in again."}})
		return
	}
	for _, sp := range a.State.Spaces {
		if sp.Sandbox.Type == core.SandboxNone || sp.Account != "" {
			continue
		}
		if _, _, own := a.State.SpaceAccount(sp.ID, core.AgentClaude); own {
			continue
		}
		a.apply(now, core.SetSpaceAccount{SpaceID: sp.ID, Name: SandboxTokenName, Mine: true})
	}
}

type AccountsConfig struct {
	Tokens         TokenStore
	Sources        KeySources
	Now            func() time.Time
	Ask            func(ctx context.Context, acc core.Account, key secrets.Value) AccountTest
	SignInTerminal func(term.Options) (*term.Session, error)
	Models         func(ctx context.Context, base string) ([]GatewayModel, error)
	CodexHomes     string
	CodexHome      string
	CADir          string
	OpenedURL      map[string]string
	Intercept      func(core.AgentKind) intercept.Provider
	StallAfter     time.Duration
	HoldPing       time.Duration
	SignInProgram  func(core.AgentKind) string
	TestProgram    func(core.AgentKind) string
	TestFor        time.Duration
	SignInDir      string
	ForgetKeychain func(service string) error
	APILog         *LineLog
}

type TokenStore interface {
	Get(id core.ID) (string, error)
	Set(id core.ID, token string) error
}

func (a *App) accountTokens() TokenStore {
	if a.Accounts.Tokens != nil {
		return a.Accounts.Tokens
	}
	return keychainTokens{progs: a.programs()}
}

type keychainTokens struct{ progs Programs }

const accountsService = "bento accounts"

func (k keychainTokens) Get(id core.ID) (string, error) {
	out, _, err := k.progs.Spawn(spawn.Cmd{Path: "security", Args: []string{"find-generic-password", "-s", accountsService, "-a", string(id), "-w"}})
	if err != nil {
		return "", errors.New("no token stored for this account")
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (k keychainTokens) Set(id core.ID, token string) error {
	if token == "" {
		err := k.progs.Command(context.Background(), "security", "delete-generic-password", "-s", accountsService, "-a", string(id)).Run()
		if exited(err) {
			return nil
		}
		return err
	}
	cmd := k.progs.Command(context.Background(), "security", "add-generic-password", "-U", "-s", accountsService, "-a", string(id), "-w", token)
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New("the Keychain refused it: " + strings.TrimSpace(string(out)))
	}
	return nil
}
