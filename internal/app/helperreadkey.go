package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

type keySource struct {
	Account core.Account   `json:"account"`
	Dir     string         `json:"dir,omitempty"`
	Allowed bool           `json:"allowed,omitempty"`
	Agents  secrets.Agents `json:"agents,omitzero"`
}

func keySourceOf(b keyBinding) []byte {
	out, err := json.Marshal(keySource{Account: b.account, Dir: b.dir, Allowed: b.allowed, Agents: b.agents})
	if err != nil {
		return nil
	}
	return out
}

func helperApp(fsys files.FS, progs Programs, root string) *App {
	return &App{World: World{Files: fsys, Programs: progs, Accounts: AccountsConfig{CodexHomes: filepath.Join(root, "codex-homes")}}}
}

func KeyReader(fsys files.FS, progs Programs, root string) func(context.Context, []byte) (helper.KeptKey, error) {
	return helperApp(fsys, progs, root).readKeyAgain
}

func (a *App) readKeyAgain(ctx context.Context, source []byte) (helper.KeptKey, error) {
	var s keySource
	if err := json.Unmarshal(source, &s); err != nil {
		return helper.KeptKey{}, err
	}
	if s.Account.Kind == core.AccountPlan && s.Account.Way == core.WayBrowser && s.Account.BrowserSignIn() {
		return helper.KeptKey{}, errors.New("a sign-in Bento's daemon renews is never read again here")
	}
	key, si, err := a.proxyKey(ctx, keyBinding{account: s.Account, dir: s.Dir, allowed: s.Allowed, agents: s.Agents, proxy: true}, true)
	if err != nil {
		return helper.KeptKey{}, err
	}
	return helper.KeptKey{Key: key.Reveal(), ExpiresAt: si.ExpiresAt, AccountID: si.AccountID}, nil
}
