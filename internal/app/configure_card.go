package app

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
)

type cardSecrets struct {
	mu   sync.Mutex
	vals map[core.ID]secrets.Value
}

func (a *App) PasteSecret(item core.ID, value string) {
	s := &a.cardSecrets
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vals == nil {
		s.vals = map[core.ID]secrets.Value{}
	}
	if strings.TrimSpace(value) == "" {
		delete(s.vals, item)
		return
	}
	s.vals[item] = secrets.NewValue(value)
}

func (a *App) takeSecret(item core.ID) (secrets.Value, bool) {
	s := &a.cardSecrets
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.vals[item]
	delete(s.vals, item)
	return v, ok && !v.Empty()
}

func secretItem(space, name string) string { return core.SecretItem(space, name) }

func (a *App) setKeychainSecret(item, value string) error {
	return a.secrets().add(secretsService, item, value)
}

func keychainCommand(item, value string) (args []string, stdin string, err error) {
	return keychainAddCommand(secretsService, item, value)
}

func keychainAddCommand(service, item, value string) (args []string, stdin string, err error) {
	if strings.ContainsAny(item, "\r\n") {
		return nil, "", fmt.Errorf("the secret's name %q has a line break: the Keychain item can't be named with it", item)
	}
	quote := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	line := "add-generic-password -U -s " + quote(service) + " -a " + quote(item) + " -X " + hex.EncodeToString([]byte(value)) + "\n"
	return []string{"-i"}, line, nil
}

func (a *App) executeSecret(it core.ApprovalItem, ch core.SettingChange, done rowDone) {
	v, ok := a.takeSecret(it.ID)
	if !ok {
		done.onErr(errors.New("the secret's value isn't here any more (bento quit since it was pasted): paste it again and Retry From Here"))
		return
	}
	sp, ok := a.State.Space(ch.SpaceID)
	if !ok {
		done.onErr(errors.New("the space is gone"))
		return
	}
	item := secretItem(sp.Name, strings.TrimPrefix(ch.Key, "sandbox.secrets."))
	set := a.SetKeychainSecret
	if set == nil {
		set = a.setKeychainSecret
	}
	by := a.changeByNow()
	a.background(func() {
		err := set(item, v.Reveal())
		a.post(func() {
			defer a.actAs(by)()
			if err != nil {
				done.onErr(secretFailedErr("bento couldn't keep its value in the Keychain", err))
				return
			}
			ch.Value, ch.Secret = "{keychain: "+item+"}", false
			before := a.lastChangeID(ch)
			if err := a.writeSettingChange(a.now(), ch); err != nil {
				done.onErr(err)
				return
			}
			done(rowResult{Out: a.changeOut(ch, before), Note: oswords.Say("its value is in your Keychain as " + item + "; the file names the item")})
		})
	})
}

func (a *App) lastChangeID(ch core.SettingChange) core.ID {
	last, _ := a.State.LastSettingsChange(ch.SpaceID, ch.Key)
	return last.ID
}

func (a *App) changeOut(ch core.SettingChange, before core.ID) map[string]string {
	last, ok := a.State.LastSettingsChange(ch.SpaceID, ch.Key)
	if !ok || last.ID == before {
		return nil
	}
	return map[string]string{core.ChangeOutHistory: string(last.ID)}
}

func (a *App) executeChangeSetting(now time.Time, it core.ApprovalItem, done rowDone) {
	ch, _ := core.SettingChangeOf(it)
	if ch.Secret {
		a.executeSecret(it, ch, done)
		return
	}
	if ch.Key == core.RepoTrustKey {
		a.executeRepoTrust(now, it, ch, done)
		return
	}
	before := a.lastChangeID(ch)
	if err := a.writeSettingChange(now, ch); err != nil {
		done.onErr(err)
		return
	}
	done(rowResult{Out: a.changeOut(ch, before)})
}

func (a *App) executeRepoTrust(now time.Time, it core.ApprovalItem, ch core.SettingChange, done rowDone) {
	card, ok := a.applyingCardOf(it.ID)
	if !ok {
		done.onErr(errors.New("only you set a repository Trusted or Restricted, on an agent's card you approve: this row isn't on one"))
		return
	}
	before := a.lastChangeID(ch)
	cmd := core.SetRepoTrust{SpaceID: ch.SpaceID, Trusted: ch.Value == core.RepoTrustTrusted, Asker: core.TrustByCard,
		CardID: card, ItemID: it.ID, Via: core.TrustViaCard}
	if err := a.Dispatch(now, cmd); err != nil {
		done.onErr(err)
		return
	}
	if got := a.State.RepoTrustOf(ch.SpaceID).Trusted; got != cmd.Trusted {
		done.onErr(fmt.Errorf("couldn't set %s's repository %s", ch.SpaceName, map[bool]string{true: "Trusted", false: "Restricted"}[cmd.Trusted]))
		return
	}
	done(rowResult{Out: a.changeOut(ch, before)})
}

func (a *App) applyingCardOf(itemID core.ID) (core.ID, bool) {
	for _, c := range a.State.Approvals {
		if c.State != core.CardApplying {
			continue
		}
		if _, ok := c.Item(itemID); ok {
			return c.ID, true
		}
	}
	return "", false
}
