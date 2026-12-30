package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func keyKind(acc core.Account) string {
	switch {
	case chatgptAccount(acc):
		return remenv.KeyChatGPT
	case acc.Kind == core.AccountGateway:
		return remenv.KeyGateway
	}
	return remenv.KeyAPIKey
}

func keyAgent(acc core.Account) string {
	if acc.Agent.Name() == string(core.AgentCodex) {
		return string(core.AgentCodex)
	}
	return ""
}

func remEnvKeyID(id core.ID) string {
	if remenv.ValidItemID(string(id)) {
		return string(id)
	}
	sum := sha256.Sum256([]byte(id))
	return "p-" + hex.EncodeToString(sum[:15])
}

func (a *App) remEnvKeyBinding(acc core.Account) keyBinding {
	b := keyBinding{account: acc}
	if !acc.Project() {
		return b
	}
	sp, ok := a.State.Space(acc.SpaceID)
	if !ok {
		return b
	}
	b.dir = expandPath(a.Files, sp.Path)
	sc, has := keyScript(a.Files, sp, acc)
	b.allowed = !has || a.scriptAllowed(sp, sc)
	b.refused = a.accountRefused(acc)
	return b
}

func (a *App) remEnvKeyBindings(accs []core.Account) []keyBinding {
	out := make([]keyBinding, 0, len(accs))
	for _, acc := range accs {
		out = append(out, a.remEnvKeyBinding(acc))
	}
	return out
}

func (a *App) remEnvKeyFor(ctx context.Context, id core.ID, b keyBinding, fresh bool) (remenv.RemEnvKey, error) {
	acc := b.account
	if chatgptAccount(acc) {
		si, err := a.readRemEnvChatGPT(id, acc.ID)
		if err != nil {
			return remenv.RemEnvKey{}, err
		}
		return chatgptKey(acc, si), nil
	}
	v, err := a.accountKey(ctx, b, fresh)
	if err != nil {
		return remenv.RemEnvKey{}, noKey{account: acc.Name, err: err}
	}
	k := remenv.RemEnvKey{Account: remEnvKeyID(acc.ID), Kind: keyKind(acc), Agent: keyAgent(acc), Key: v.Reveal()}
	if acc.Kind == core.AccountGateway {
		u, err := remenv.CheckGatewayURL(acc.Gateway.URL)
		if err != nil {
			return remenv.RemEnvKey{}, fmt.Errorf("%s's address can't go to a remote environment: %w", acc.Name, err)
		}
		k.GatewayURL = u.String()
	}
	return k, nil
}

type noKey struct {
	account string
	err     error
}

func (e noKey) Error() string { return e.account + " has no key: " + e.err.Error() }
func (e noKey) Unwrap() error { return e.err }

func keySum(k remenv.RemEnvKey) [32]byte {
	return sha256.Sum256([]byte(k.Kind + "\x00" + k.GatewayURL + "\x00" + k.Key))
}

type needsNewerServer struct{ what, remEnv string }

func remEnvNeedsNewer(what, remEnv string) error { return needsNewerServer{what, remEnv} }

func (n needsNewerServer) Error() string {
	return n.what + " needs a newer server on " + n.remEnv + ": " + core.UpdateRemEnvWay(n.remEnv)
}

func (n needsNewerServer) inStart() error {
	return &remenv.Failed{Sentence: fmt.Sprintf("%s needs a newer server on %s.", n.what, n.remEnv)}
}

func (a *App) handKey(ctx context.Context, api remenv.API, h core.RemEnv, b keyBinding) error {
	acc := b.account
	hello, err := api.Hello(ctx)
	if err != nil {
		return err
	}
	if err := tokenMayGo(h, a.RemEnvCarriedOff(h.Facts.Arch), hello); err != nil {
		return err
	}
	k, err := a.remEnvKeyFor(ctx, h.ID, b, false)
	if errors.Is(err, errNoRemEnvChatGPT) {
		var si remEnvChatGPT
		if si, err = a.signInChatGPTFor(ctx, h.ID, acc); err == nil {
			k = chatgptKey(acc, si)
		}
	}
	if err != nil {
		return err
	}
	if k.Kind == remenv.KeyChatGPT && !slices.Contains(hello.Capabilities, remenvv1.Accounts_WatchKeys_FullMethodName) {
		return remEnvNeedsNewer("Codex", h.Name)
	}
	if err := api.PutKey(ctx, k); err != nil {
		if errors.Is(err, remenv.ErrNoKeys) {
			return remEnvNeedsNewer(acc.Name+"'s key", h.Name)
		}
		return err
	}
	st := a.remEnvsState()
	st.mu.Lock()
	if st.keySums == nil {
		st.keySums = map[string][32]byte{}
	}
	st.keySums[string(h.ID)+"/"+string(acc.ID)] = keySum(k)
	st.mu.Unlock()
	return nil
}

func (a *App) checkKeys(ctx context.Context, api remenv.API, h core.RemEnv, accounts []keyBinding, fresh bool) {
	if len(h.Keys) == 0 {
		return
	}
	held, err := api.HeldKeys(ctx)
	if err != nil {
		return
	}
	for _, id := range h.Keys {
		i := slices.IndexFunc(accounts, func(b keyBinding) bool { return b.account.ID == id })
		if i < 0 {
			_, _ = api.ForgetKey(ctx, remEnvKeyID(id))
			a.post(func() { a.apply(a.now(), core.SetRemEnvKey{ID: h.ID, Account: id}) })
			a.remEnvKeyLeft(h.ID, id)
			continue
		}
		b := accounts[i]
		acc := b.account
		if a.keyTakenBack(h.ID, id) {
			continue
		}
		if acc.Project() && !b.allowed {
			continue
		}
		k, err := a.remEnvKeyFor(ctx, h.ID, b, fresh)
		if err != nil {
			if acc.Project() {
				words, why := keyNotReadAgain(acc.Name, a.spaceNameOf(acc), h.Name, err)
				a.remEnvJobFailed(h.ID, remenv.Standing{Job: remenv.JobKeyRead, Subject: string(id), Words: words, Why: why})
			}
			continue
		}
		a.remEnvJobWorked(h.ID, remenv.JobKeyRead, string(id))
		if k.Kind == remenv.KeyChatGPT {
			a.watchKeys(h)
			if slices.Contains(held, remEnvKeyID(id)) {
				continue
			}
		}
		st := a.remEnvsState()
		st.mu.Lock()
		sum, known := st.keySums[string(h.ID)+"/"+string(id)]
		st.mu.Unlock()
		if slices.Contains(held, remEnvKeyID(id)) && known && sum == keySum(k) {
			a.remEnvJobWorked(h.ID, remenv.JobKeyHand, string(id))
			continue
		}
		err = a.handKey(ctx, api, h, b)
		if err != nil && takenBackRefusal(err) {
			words, why := keyNotHandedBack(acc.Name, h.Name, err)
			a.remEnvJobFailed(h.ID, remenv.Standing{Job: remenv.JobKeyHand, Subject: string(id), Words: words, Why: why})
			return
		}
		if err == nil {
			a.remEnvJobWorked(h.ID, remenv.JobKeyHand, string(id))
		}
		if a.keyTakenBack(h.ID, id) {
			_, _ = api.ForgetKey(ctx, remEnvKeyID(id))
		}
	}
}

func keyNotReadAgain(account, space, remEnv string, err error) (words, why string) {
	var unread noKey
	if errors.As(err, &unread) {
		err = unread.err
	}
	return "The key of " + account + " from " + space + "'s files wasn't read again for " + remEnv + ".", whySentence(err)
}

func keyNotHandedBack(account, remEnv string, err error) (words, why string) {
	return "The key of " + account + " wasn't handed back to " + remEnv + ".", whySentence(err)
}

func whySentence(err error) string {
	why := said.Of(err)
	if bentosSentence(why) && (strings.HasSuffix(why, ".") || strings.Contains(why, " said: ")) {
		return why
	}
	return wordsSentence(why)
}

func (a *App) keysChanged() {
	for _, h := range a.State.Settings.RemEnvs {
		if len(h.Keys) > 0 && h.Revision != 0 && a.RemEnvs.Link != nil {
			a.checkRemEnvKeys(h, true)
		}
	}
}

func (a *App) checkRemEnvKeys(h core.RemEnv, fresh bool) {
	accounts := a.remEnvKeyBindings(a.State.RemEnvKeyAccounts())
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		api, release, err := a.remEnvAPI(h)
		if err != nil {
			return
		}
		defer release()
		a.checkKeys(ctx, api, h, accounts, fresh)
	})
}

func (a *App) keyTakenBack(id, account core.ID) bool {
	st := a.remEnvsState()
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.keyGone[string(id)+"/"+string(account)]
}

func (a *App) markKeyGone(id, account core.ID, gone bool) {
	st := a.remEnvsState()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.keyGone == nil {
		st.keyGone = map[string]bool{}
	}
	if gone {
		st.keyGone[string(id)+"/"+string(account)] = true
	} else {
		delete(st.keyGone, string(id)+"/"+string(account))
	}
}

func (a *App) HandOverRemEnvKey(id, account core.ID) {
	h, ok := a.State.RemEnv(id)
	acc, aok := a.State.Account(account)
	if !ok || !aok || a.RemEnvs.Link == nil || h.Revision == 0 || !slices.ContainsFunc(a.State.RemEnvKeyAccounts(), func(x core.Account) bool { return x.ID == account }) {
		return
	}
	l := a.remEnvLive(id)
	if l.Doing != "" {
		return
	}
	b := a.remEnvKeyBinding(acc)
	if acc.Project() && !b.allowed {
		if sp, ok := a.State.Space(acc.SpaceID); ok {
			if sc, has := keyScript(a.Files, sp, acc); has {
				a.withScript(a.now(), sp, sc, "Handing its key over to "+h.Name, "", func(_ time.Time, run bool) {
					if run {
						a.HandOverRemEnvKey(id, account)
					}
				})
			}
		}
		return
	}
	doing, what, op := "Handing over the key of "+acc.Name+"…", "key", "hand-key"
	wait := time.Minute
	ctx, cancel := a.beginRemEnvChore(h, op, doing, "Handing the "+what+" of "+acc.Name+" to "+h.Name, false, []core.RemEnvChoreStep{
		{Kind: "hand", Doing: "Handing the " + what + " of " + acc.Name + " to " + h.Name, Done: "Handed the " + what + " of " + acc.Name + " to " + h.Name, Who: "This Mac is handing the " + what + " of " + acc.Name + " to bento's server on " + h.Name},
	}, wait)
	a.markKeyGone(id, account, false)
	a.background(func() {
		defer cancel()
		err := func() error {
			api, release, err := a.remEnvAPIAsked(h)
			if err != nil {
				return err
			}
			defer release()
			return a.handKey(ctx, api, h, b)
		}()
		a.post(func() {
			a.endRemEnvChore(id, err, "The "+what+" of "+acc.Name+" is on "+h.Name, "", "The "+what+" of "+acc.Name+" wasn't handed to "+h.Name)
			if err != nil {
				l.Said = remenv.After("The key of "+acc.Name+" wasn't handed over", err)
				a.Analytics.Error(analytics.WithActor(context.Background(), analytics.You), err)
				return
			}
			if count, ok := keyHandedOver[keyKind(acc)]; ok {
				a.Analytics.CountBy(analytics.You, count)
			}
			a.apply(a.now(), core.SetRemEnvKey{ID: id, Account: account, Held: true})
		})
	})
}

func (a *App) TakeBackRemEnvKey(id, account core.ID) {
	h, ok := a.State.RemEnv(id)
	if !ok || a.RemEnvs.Link == nil {
		return
	}
	l := a.remEnvLive(id)
	if l.Doing != "" {
		return
	}
	l.Said = ""
	taken := func(*reportpb.Usage) {}
	if acc, ok := a.State.Account(account); ok {
		if count, ok := keyTakenBack[keyKind(acc)]; ok {
			taken = count
		}
	}
	ctx, cancel := a.beginRemEnvChore(h, "take-back-key", "Taking back the key…", "Removing a key from "+h.Name, false, []core.RemEnvChoreStep{
		{Kind: "forget", Doing: "Removing a key from " + h.Name, Done: "Removed a key from " + h.Name, Who: "bento's server on " + h.Name + " is forgetting the key"},
	}, time.Minute)
	a.choreAgain(id, func() { a.TakeBackRemEnvKey(id, account) })
	a.markKeyGone(id, account, true)
	a.remEnvKeyLeft(id, account)
	a.background(func() {
		defer cancel()
		var err error
		revoked := false
		if h.Revision != 0 {
			api, release, aerr := a.remEnvAPIAsked(h)
			if err = aerr; err == nil {
				revoked, err = api.ForgetKey(ctx, remEnvKeyID(account))
				release()
			}
		}
		chatgpt, chatgptErr := false, error(nil)
		if si, serr := a.readRemEnvChatGPT(id, account); serr == nil {
			chatgpt = true
			chatgptErr = errors.New("this bento can't end a ChatGPT sign-in at OpenAI")
			if a.RemEnvs.RevokeChatGPT != nil {
				chatgptErr = a.RemEnvs.RevokeChatGPT(ctx, si.Refresh)
			}
			_ = a.keepRemEnvChatGPT(id, account, remEnvChatGPT{})
			if chatgptErr == nil || revoked {
				err = nil
			}
		}
		a.post(func() {
			a.endRemEnvChore(id, err, "The key is removed from "+h.Name, "", "The key wasn't removed from "+h.Name)
			if chatgpt {
				unsure := " " + remEnvChatGPTUnsure(h.Name)
				if chatgptErr != nil {
					l.Said = "The ChatGPT sign-in left " + h.Name + " and this Mac, but OpenAI didn't say it ended it: " + chatgptErr.Error() + "." + unsure
				} else {
					l.Said = "The ChatGPT sign-in left " + h.Name + " and this Mac, and bento asked OpenAI to end it." + unsure
				}
			} else if err != nil && !errors.Is(err, remenv.ErrNoKeys) {
				l.Said = remenv.After("The key wasn't removed", err)
				a.Analytics.Error(analytics.WithActor(context.Background(), analytics.You), err)
				return
			}
			a.Analytics.CountBy(analytics.You, taken)
			st := a.remEnvsState()
			st.mu.Lock()
			delete(st.keySums, string(id)+"/"+string(account))
			st.mu.Unlock()
			a.apply(a.now(), core.SetRemEnvKey{ID: id, Account: account})
		})
	})
}

func (a *App) tickedKeyAccounts(h core.RemEnv) []core.Account {
	var out []core.Account
	for _, acc := range a.State.RemEnvKeyAccounts() {
		if slices.Contains(h.Choice.Keys, string(acc.ID)) {
			out = append(out, acc)
		}
	}
	return out
}

func (a *App) remEnvAgentAccount(paneID core.ID, h core.RemEnv, kind core.AgentKind) (*remenv.AgentAccount, string) {
	acc, _, ok := a.State.AccountFor(paneID, kind)
	codex := kind.Name() == string(core.AgentCodex)
	if !ok || acc.Agent.Name() != kind.Name() {
		if codex {
			return nil, "Codex on " + h.Name + " needs an account of Codex's: pick one in the tab's Account menu"
		}
		return nil, ""
	}
	if !codex && acc.Kind != core.AccountAPIKey && acc.Kind != core.AccountGateway && !acc.SignsInItself() {
		return nil, ""
	}
	return a.remEnvAccountOf(h, acc)
}

func (a *App) remEnvAccountOf(h core.RemEnv, acc core.Account) (*remenv.AgentAccount, string) {
	if acc.SignsInItself() {
		if why := a.State.PlaceIn(h.ID).PlanSignInOff(); why != "" {
			return nil, why
		}
		return remEnvPlanAccount(h, acc), ""
	}
	if !slices.Contains(h.Keys, acc.ID) {
		if chatgptAccount(acc) {
			return nil, h.Name + " holds no ChatGPT sign-in of its own for " + acc.Name + ": sign in for it on its page, Settings › Remote Environments › " + h.Name
		}
		if acc.Project() {
			return nil, h.Name + " holds no key of " + acc.Name + " from " + a.spaceNameOf(acc) + "'s files: hand it over on its page, Settings › Remote Environments › " + h.Name
		}
		return nil, h.Name + " holds no key of " + acc.Name + ": hand it over on its page, Settings › Remote Environments › " + h.Name
	}
	return remEnvAgentAccountOf(acc), ""
}

func remEnvAgentAccountOf(acc core.Account) *remenv.AgentAccount {
	out := &remenv.AgentAccount{ID: remEnvKeyID(acc.ID), Kind: keyKind(acc), Agent: keyAgent(acc)}
	if acc.Kind == core.AccountGateway {
		out.Opus, out.Sonnet, out.Haiku = acc.Gateway.Opus, acc.Gateway.Sonnet, acc.Gateway.Haiku
	}
	return out
}

func (a *App) spaceNameOf(acc core.Account) string {
	if sp, ok := a.State.Space(acc.SpaceID); ok {
		return sp.Name
	}
	return "its space"
}

func (a *App) freshenRemEnvKeys(ctx context.Context, api remenv.API, h core.RemEnv, binds []keyBinding) error {
	_, err := a.freshenRemEnvKeysN(ctx, api, h, binds, false)
	return err
}

func (a *App) freshenRemEnvKeysN(ctx context.Context, api remenv.API, h core.RemEnv, binds []keyBinding, always bool) (int, error) {
	handed := 0
	for _, b := range binds {
		acc := b.account
		if !acc.Project() || !b.allowed {
			continue
		}
		k, err := a.remEnvKeyFor(ctx, h.ID, b, false)
		if err != nil {
			return handed, remEnvStepFailed("The key of "+acc.Name+" from its space's files wasn't read on this Mac", err)
		}
		st := a.remEnvsState()
		st.mu.Lock()
		sum, known := st.keySums[string(h.ID)+"/"+string(acc.ID)]
		st.mu.Unlock()
		if known && sum == keySum(k) && !always {
			continue
		}
		if err := a.handKey(ctx, api, h, b); err != nil {
			var newer needsNewerServer
			if errors.As(err, &newer) {
				return handed, newer.inStart()
			}
			return handed, remEnvStepFailed("The changed key of "+acc.Name+" wasn't handed over to "+h.Name, err)
		}
		handed++
	}
	return handed, nil
}

func (a *App) startKeyBindings(h core.RemEnv, accs ...core.Account) []keyBinding {
	var out []keyBinding
	for _, acc := range accs {
		if acc.Project() && !acc.SignsInItself() && slices.Contains(h.Keys, acc.ID) {
			out = append(out, a.remEnvKeyBinding(acc))
		}
	}
	return out
}

func takenBackRefusal(err error) bool {
	return strings.Contains(err.Error(), "took this Mac back")
}

func remEnvChatGPTUnsure(remEnv string) string {
	return remEnv + " may have renewed it since this Mac last heard: to be sure, sign that session out at chatgpt.com › Settings › Security."
}
