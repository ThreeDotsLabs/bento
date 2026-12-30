package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const remEnvOpencodeAccount = "opencode"

var errNoRemEnvOpencode = errors.New("no OpenCode sign-in of the remote environment's own")

func remEnvOpencodeItem(id core.ID) string { return string(id) + "/opencode" }

func (a *App) readRemEnvOpencode(id core.ID) (agent.OpencodeCredential, error) {
	raw, err := a.remEnvTokens().Get(remEnvOpencodeItem(id))
	if err != nil || raw == "" {
		return agent.OpencodeCredential{}, errNoRemEnvOpencode
	}
	var c agent.OpencodeCredential
	if json.Unmarshal([]byte(raw), &c) != nil || agent.RefreshOf(c) == "" {
		return agent.OpencodeCredential{}, errNoRemEnvOpencode
	}
	return c, nil
}

func (a *App) keepRemEnvOpencode(id core.ID, c *agent.OpencodeCredential) error {
	if c == nil {
		return a.remEnvTokens().Set(remEnvOpencodeItem(id), "")
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return a.remEnvTokens().Set(remEnvOpencodeItem(id), string(b))
}

func remEnvOpencodeKey(c agent.OpencodeCredential) (remenv.RemEnvKey, error) {
	access, expires, ok := agent.AccessOf(c)
	refresh := agent.RefreshOf(c)
	if !ok || refresh == "" || c.ID == "" {
		return remenv.RemEnvKey{}, errors.New("OpenCode's sign-in has nothing to renew it with: sign in again")
	}
	if expires.IsZero() {
		expires = time.Unix(1, 0)
	}
	return remenv.RemEnvKey{Account: remEnvOpencodeAccount, Kind: remenv.KeyOpencode, Agent: string(core.AgentOpencode),
		Key: access, Refresh: refresh, AccountID: c.ID, Expires: expires}, nil
}

func remEnvOpencodeName(c agent.OpencodeCredential) string {
	if c.Label != "" {
		return c.Label
	}
	return "OpenCode account"
}

func remEnvSignInTooOld(h core.RemEnv) bool {
	return h.Revision != 0 && h.Revision < core.RemEnvOpencodeSignInSince
}

func (a *App) offerRemEnvOpencodeUpdate(now time.Time, h core.RemEnv) {
	title := "OpenCode can't sign in on " + h.Name + " yet"
	for _, n := range a.State.Notices {
		if n.Title == title {
			return
		}
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title:   title,
		Body:    fmt.Sprintf("Its bento server is older than revision %d. Update it, then sign in.", core.RemEnvOpencodeSignInSince),
		Actions: []core.NoticeAction{{Label: "Update Now", Cmd: core.UpdateRemEnv{ID: h.ID}}},
	}})
}

func (a *App) remEnvOpencodeDraft(id core.ID, gen uint64) string {
	root := a.Accounts.SignInDir
	if root == "" {
		root = a.Files.TempDir()
	}
	return filepath.Join(root, signInDirPrefix+"opencode-"+string(id)+"-"+strconv.FormatUint(gen, 10))
}

func (a *App) makeOpencodeDraft(r *sheetRun, then func()) {
	gen, dir := r.gen, r.dir
	a.background(func() {
		var err error
		for _, f := range agent.OpencodeDraft(dir).Folders() {
			if err = a.Files.MkdirAll(f, 0o700); err != nil {
				break
			}
		}
		a.post(func() {
			if a.signIn != r || r.gen != gen || r.dir != dir {
				return
			}
			if err != nil {
				a.stopSignIn(a.clock(), r, signInNotReady(err))
				return
			}
			then()
		})
	})
}

func (a *App) remEnvOpencodeDraftLaunch(dir string) agent.Launch {
	l := a.opencodeMacLaunch()
	l.Dir, l.OpencodeDraft = dir, agent.OpencodeDraft(dir)
	return l
}

func (a *App) remEnvOpencodeSignInEnded(r *sheetRun, code int) {
	gen, id, draft := r.gen, r.remEnv, r.dir
	kind, _ := core.OwnProviderSignInOf(r.view.Account.ID)
	f, _ := core.FactsOf(kind)
	h, ok := a.State.RemEnv(id)
	if !ok {
		a.stopSignIn(a.clock(), r, "its remote environment was removed from bento · nothing changed")
		return
	}
	export := a.ExportOpencodeCredentials
	if export == nil || draft == "" {
		a.stopSignIn(a.clock(), r, "this bento can't read "+f.Display+"'s sign-in · nothing changed")
		return
	}
	l := a.remEnvOpencodeDraftLaunch(draft)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		creds, err := export(ctx, l)
		cred, found := agent.AccountSignInOf(creds)
		var handErr error
		if err == nil && found {
			handErr = a.handRemEnvOpencode(ctx, h, cred)
		}
		a.post(func() {
			now := a.clock()
			signed := err == nil && found && handErr == nil
			if signed {
				a.apply(now, core.SetRemEnvOpencodeSignIn{ID: id, Name: remEnvOpencodeName(cred)})
				a.watchKeys(h)
			}
			if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
				return
			}
			switch {
			case signed:
				a.remEnvOpencodeSignedIn(now, r, remEnvOpencodeName(cred))
			case err != nil:
				a.stopSignIn(now, r, "bento couldn't read "+f.Display+"'s sign-in · "+said.Of(err))
			case found:
				a.stopSignIn(now, r, "the sign-in didn't reach "+h.Name+" · "+said.Of(handErr))
			case code != 0 && code != f.ProviderLoginCancelled:
				a.endSignInRun(r)
				r.view.State, r.view.Ending, r.view.EndedAt = core.SignInStopped, core.EndedError, now
				a.countSignIn(r)
				a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
				a.signInChanged()
			case len(creds) > 0:
				a.stopSignIn(now, r, "that was an API key · only an "+f.Display+" account signs in for "+h.Name+", so nothing changed")
			default:
				a.stopSignIn(now, r, f.Display+" ended without a sign-in · nothing changed")
			}
		})
	})
}

func (a *App) remEnvOpencodeSignedIn(now time.Time, r *sheetRun, name string) {
	a.endSignInRun(r)
	r.view.State, r.view.Connected = core.SignInDone, []string{name}
	r.view.CloseAt = now.Add(signInDoneFor)
	a.countSignIn(r)
	a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
	a.signInChanged()
}

func (a *App) handRemEnvOpencode(ctx context.Context, h core.RemEnv, c agent.OpencodeCredential) error {
	k, err := remEnvOpencodeKey(c)
	if err != nil {
		return err
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return err
	}
	defer release()
	hello, err := api.Hello(ctx)
	if err != nil {
		return err
	}
	if err := tokenMayGo(h, a.RemEnvCarriedOff(h.Facts.Arch), hello); err != nil {
		return err
	}
	if !slices.Contains(hello.Capabilities, remenvapi.AgentsOpencodeSignIn) {
		return remEnvNeedsNewer("OpenCode's sign-in", h.Name)
	}
	if err := a.keepRemEnvOpencode(h.ID, &c); err != nil {
		return secretFailedErr("bento couldn't keep the sign-in in the Keychain", err)
	}
	a.markKeyGone(h.ID, remEnvOpencodeAccount, false)
	if err := api.PutKey(ctx, k); err != nil {
		_ = a.keepRemEnvOpencode(h.ID, nil)
		return err
	}
	return nil
}

func (a *App) signOutRemEnvOpencode(now time.Time, id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok {
		return
	}
	a.markKeyGone(id, remEnvOpencodeAccount, true)
	_ = a.keepRemEnvOpencode(id, nil)
	a.apply(now, core.SetRemEnvOpencodeSignIn{ID: id})
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		api, release, err := a.remEnvAPIAsked(h)
		if err != nil {
			return
		}
		defer release()
		if _, err := api.ForgetKey(ctx, remEnvOpencodeAccount); err == nil {
			a.markKeyGone(id, remEnvOpencodeAccount, false)
		}
	})
}

func (a *App) checkRemEnvOpencode(ctx context.Context, api remenv.API, h core.RemEnv) {
	held, err := api.HeldKeys(ctx)
	if err != nil {
		return
	}
	has := slices.Contains(held, remEnvOpencodeAccount)
	if h.OpencodeSignIn == "" {
		if has && a.keyTakenBack(h.ID, remEnvOpencodeAccount) {
			if _, err := api.ForgetKey(ctx, remEnvOpencodeAccount); err == nil {
				a.markKeyGone(h.ID, remEnvOpencodeAccount, false)
			}
		}
		return
	}
	a.watchKeys(h)
	if has {
		return
	}
	_ = a.handRemEnvOpencodeAgain(ctx, api, h)
}

func (a *App) handRemEnvOpencodeAgain(ctx context.Context, api remenv.API, h core.RemEnv) error {
	c, err := a.readRemEnvOpencode(h.ID)
	if err != nil {
		a.post(func() { a.apply(a.now(), core.SetRemEnvOpencodeSignIn{ID: h.ID}) })
		return fmt.Errorf("OpenCode's sign-in for %s isn't in this Mac's Keychain any more: sign in again on its page", h.Name)
	}
	k, err := remEnvOpencodeKey(c)
	if err != nil {
		return err
	}
	return api.PutKey(ctx, k)
}

func (a *App) remEnvOpencodeReady(ctx context.Context, api remenv.API, h core.RemEnv, hello remenv.Hello) error {
	if !slices.Contains(hello.Capabilities, remenvapi.AgentsOpencodeSignIn) {
		return needsNewerServer{"OpenCode's sign-in", h.Name}.inStart()
	}
	held, err := api.HeldKeys(ctx)
	if err != nil {
		return err
	}
	a.watchKeys(h)
	if slices.Contains(held, remEnvOpencodeAccount) {
		return nil
	}
	return a.handRemEnvOpencodeAgain(ctx, api, h)
}

func (a *App) remEnvOpencodeRenewed(h core.RemEnv, r remenv.KeyRenewed) {
	if r.Gone {
		_ = a.keepRemEnvOpencode(h.ID, nil)
		a.post(func() {
			a.apply(a.now(), core.SetRemEnvOpencodeSignIn{ID: h.ID})
			a.offerRemEnvOpencodeSignIn(h.ID)
		})
		return
	}
	c, err := a.readRemEnvOpencode(h.ID)
	if err != nil {
		return
	}
	if c, err = agent.RenewedTo(c, r.Access, r.Refresh, r.Expires); err == nil {
		_ = a.keepRemEnvOpencode(h.ID, &c)
	}
}

func (a *App) offerRemEnvOpencodeSignIn(id core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok {
		return
	}
	title := "Sign in to OpenCode again for " + h.Name
	for _, n := range a.State.Notices {
		if n.Title == title {
			return
		}
	}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{
		Title:   title,
		Body:    h.Name + "'s OpenCode sign-in ran out or was removed, so OpenCode Zen and Go don't run there. OpenCode's sign-in opens again in a terminal on this Mac.",
		Actions: []core.NoticeAction{{Label: "Sign In Again", Cmd: core.SignInRemEnvOpencode{ID: id}}},
	}})
}

func (a *App) remEnvOpencodeStandIn(ctx context.Context, srv agent.OpencodeSignIns, id core.ID) (keep []string, known bool) {
	c, err := a.readRemEnvOpencode(id)
	if err != nil {
		return nil, false
	}
	stands := agent.StandInsOf([]agent.OpencodeCredential{c})
	if len(stands) > 0 {
		_, _ = srv.GiveStandIns(ctx, stands)
	}
	return agent.StandInIDs(stands), true
}
