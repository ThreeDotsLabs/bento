package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/claudesignin"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
)

func remEnvPlanAccount(h core.RemEnv, acc core.Account) *remenv.AgentAccount {
	return &remenv.AgentAccount{ID: remEnvPlanFolder(h, acc), Kind: remenv.KeySignIn}
}

func remEnvPlanFolder(h core.RemEnv, acc core.Account) string {
	return remEnvKeyID(acc.SignInFolder(core.SignInOnRemEnv(h.ID)))
}

func (a *App) remEnvClaude(ctx context.Context, h core.RemEnv, api remenv.API) (version, sum string, err error) {
	link := a.RemEnvs.Link
	if link == nil {
		return "", "", errors.New("this bento can't reach remote environments")
	}
	store := a.Sandbox.Claude
	store.Files = a.Files
	if store.Dir == "" {
		store.Dir = filepath.Join(a.sandboxCache(), "claude")
	}
	version = a.Sandbox.ClaudeVersion
	if version == "" {
		version = claudebin.ParseVersion(agent.CheckClaude(a.Files, "claude").Version)
	}
	if version == "" {
		return "", "", errors.New("bento can't tell which Claude Code to run there: no claude on this Mac")
	}
	dir, err := store.Ensure(ctx, version, claudebin.Platform(h.Facts.Arch, false), nil)
	if err != nil {
		return "", "", fmt.Errorf("getting Claude Code %s for %s: %w", version, h.Name, err)
	}
	program, err := a.Files.ReadFile(filepath.Join(dir, "claude"))
	if err != nil {
		return "", "", err
	}
	s := sha256.Sum256(program)
	sum = hex.EncodeToString(s[:])
	there, err := api.HasClaude(ctx, version, sum)
	if err != nil {
		return "", "", err
	}
	if !there {
		if err := link.PutClaude(ctx, h.Name, h.Target, version, program, sum, func(remenv.Sent) {}); err != nil {
			return "", "", fmt.Errorf("sending Claude Code %s to %s: %w", version, h.Name, err)
		}
	}
	return version, sum, nil
}

func (a *App) remEnvPlanCall(ctx context.Context, h core.RemEnv, acc core.Account, api remenv.API) (remenv.PlanSignIn, error) {
	version, sum, err := a.remEnvClaude(ctx, h, api)
	if err != nil {
		return remenv.PlanSignIn{}, err
	}
	return remenv.PlanSignIn{Account: remEnvPlanFolder(h, acc), ClaudeVersion: version, ClaudeSHA256: sum}, nil
}

func (a *App) readRemEnvPlan(ctx context.Context, h core.RemEnv, acc core.Account) (core.SignInReading, error) {
	api, release, err := a.remEnvAPI(h)
	if err != nil {
		return core.SignInReading{}, err
	}
	defer release()
	call, err := a.remEnvPlanCall(ctx, h, acc, api)
	if err != nil {
		return core.SignInReading{}, err
	}
	st, err := api.ClaudeSignInStatus(ctx, call)
	if err != nil {
		return core.SignInReading{}, remEnvPlanErr(h, err)
	}
	return claudesignin.ParseRun("claude on "+h.Name, st.Output, st.Code, st.Said)
}

func remEnvPlanErr(h core.RemEnv, err error) error {
	if errors.Is(err, remenv.ErrNoPlanSignIn) {
		return errors.New(core.UpdateRemEnvWay(h.Name) + ": bento's server on " + h.Name + " can't keep a Claude plan's sign-in yet")
	}
	return err
}

func (a *App) remEnvPlanRun(r *planRun, h core.RemEnv, acc core.Account, signOut bool) {
	var mu sync.Mutex
	var there string
	create := func(ctx context.Context, api remenv.API, _ io.Writer, cols, rows int) (string, error) {
		call, err := a.remEnvPlanCall(ctx, h, acc, api)
		if err != nil {
			return "", err
		}
		call.SignOut, call.Cols, call.Rows = signOut, cols, rows
		id, err := api.ClaudeSignIn(ctx, call)
		if err != nil {
			return "", remEnvPlanErr(h, err)
		}
		return id, nil
	}
	kept := func(id string) {
		mu.Lock()
		there = id
		mu.Unlock()
	}
	s := a.serverTerminalWith("", h, termGrid{cols: planSignInCols, rows: planSignInRows}, create, kept, nil)
	if s == nil {
		a.apply(a.now(), core.PlanSignInEnded{ID: r.id, Why: errNoScreen.Error()})
		return
	}
	stop := func() {
		mu.Lock()
		id := there
		mu.Unlock()
		if id == "" {
			return
		}
		api, release, err := a.remEnvAPI(h)
		if err != nil {
			return
		}
		defer release()
		ctx, cancel := context.WithTimeout(context.Background(), signInReadFor)
		defer cancel()
		_ = api.CloseTerminal(ctx, id)
	}
	r.sess, r.stop, r.remEnv = s, stop, &h
}

func oauthAccountOf(r core.SignInReading) string {
	if !r.SignedIn {
		return ""
	}
	b, err := withSignIn(nil, r)
	if err != nil {
		return ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	var out bytes.Buffer
	if json.Compact(&out, m["oauthAccount"]) != nil {
		return ""
	}
	return out.String()
}

func (a *App) readRemEnvPlans(h core.RemEnv) {
	if a.ClaudeSignIns == nil || a.signIns.remEnvsRead[h.ID] {
		return
	}
	if a.signIns.remEnvsRead == nil {
		a.signIns.remEnvsRead = map[core.ID]bool{}
	}
	a.signIns.remEnvsRead[h.ID] = true
	place := core.SignInOnRemEnv(h.ID)
	for _, acc := range a.State.Settings.Accounts {
		if _, read := a.State.SignInAt(acc.ID, place); acc.SignsInItself() && read {
			a.readSignInAs(acc, place, signInReason{cause: core.SignInLooked}, nil)
		}
	}
}

func (a *App) checkSignInThere(pane, to core.ID) {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.Kind != core.PaneAgent || to == "" {
		return
	}
	acc, ok := a.State.Account(p.AccountRan)
	if !ok {
		acc, _, ok = a.State.AccountFor(pane, core.AgentClaude)
	}
	if !ok || !bindsPassively(acc, core.AgentClaude, a.State.PlaceIn(to)) || a.ClaudeSignIns == nil {
		return
	}
	a.readSignInAs(acc, core.SignInOnRemEnv(to), signInReason{cause: core.SignInLooked, pane: pane}, nil)
}

type planListed struct {
	Account string    `json:"account"`
	As      string    `json:"as"`
	ReadAt  time.Time `json:"read_at,omitzero"`
}

func (a *App) plansListed(h core.RemEnv) []planListed {
	var out []planListed
	place := core.SignInOnRemEnv(h.ID)
	for _, acc := range a.State.Settings.Accounts {
		if r, read := a.State.SignInAt(acc.ID, place); read && r.SignedIn && acc.SignsInItself() {
			out = append(out, planListed{Account: acc.Name, As: r.Email, ReadAt: r.At})
		}
	}
	return out
}
