package app

import (
	"context"
	"fmt"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func remEnvOpencodeKeyID(p core.Provider) string { return "opencode-" + string(p) }

func remEnvOpencodeOwnKey(id string) bool {
	return slices.ContainsFunc(core.Providers, func(p core.Provider) bool { return remEnvOpencodeKeyID(p) == id })
}

func (a *App) remEnvOpencodeLacking(paneID core.ID) []core.Provider {
	var out []core.Provider
	for _, p := range core.Providers {
		if _, _, ok := a.State.ProviderAccountFor(paneID, p); !ok {
			out = append(out, p)
		}
	}
	return out
}

type readCreds func(ctx context.Context) ([]agent.OpencodeCredential, error)

func (a *App) remEnvOwnKeysReader() readCreds {
	export := a.ExportOpencodeCredentials
	if export == nil || !a.State.Settings.OpencodeSignInBoxed {
		return nil
	}
	l := a.opencodeMacLaunch()
	return func(ctx context.Context) ([]agent.OpencodeCredential, error) { return export(ctx, l) }
}

func (a *App) remEnvOpencodeOwnKeys(ctx context.Context, api remenv.API, h core.RemEnv, read readCreds, lacking []core.Provider) ([]remenv.ProviderAccount, error) {
	creds, err := read(ctx)
	if err != nil {
		return nil, fmt.Errorf("this Mac's OpenCode keys weren't read: %w", err)
	}
	var out []remenv.ProviderAccount
	for _, p := range lacking {
		key, ok := agent.OpencodeKeyFor(creds, string(p))
		if !ok {
			continue
		}
		if len(out) == 0 {
			hello, err := api.Hello(ctx)
			if err != nil {
				return nil, err
			}
			if err := tokenMayGo(h, a.RemEnvCarriedOff(h.Facts.Arch), hello); err != nil {
				return nil, err
			}
		}
		k := remenv.RemEnvKey{Account: remEnvOpencodeKeyID(p), Kind: remenv.KeyAPIKey, Agent: keyAgent(core.Account{Agent: p.Agent()}), Key: key}
		name := remenv.ProviderAnthropic
		if p == core.ProviderOpenAI {
			name = remenv.ProviderResponses
		}
		if err := api.PutKey(ctx, k); err != nil {
			return nil, fmt.Errorf("this Mac's OpenCode key of %s wasn't handed over to %s: %w", p, h.Name, err)
		}
		out = append(out, remenv.ProviderAccount{Provider: name, Account: &remenv.AgentAccount{ID: k.Account, Kind: k.Kind, Agent: k.Agent}})
	}
	return out, nil
}

func remEnvMissingLeft(h core.RemEnv, missing []string, own []remenv.ProviderAccount) []string {
	var covered []string
	for _, p := range core.Providers {
		name := remenv.ProviderAnthropic
		if p == core.ProviderOpenAI {
			name = remenv.ProviderResponses
		}
		if slices.ContainsFunc(own, func(o remenv.ProviderAccount) bool { return o.Provider == name }) {
			covered = append(covered, core.RemEnvProviderMissing(h, p, core.Account{}, false))
		}
	}
	return slices.DeleteFunc(slices.Clone(missing), func(why string) bool { return slices.Contains(covered, why) })
}

func remEnvProvidersIn(have, own []remenv.ProviderAccount) []remenv.ProviderAccount {
	out := append(slices.Clone(have), own...)
	slices.SortStableFunc(out, func(x, y remenv.ProviderAccount) int {
		rank := func(p string) int {
			if p == remenv.ProviderAnthropic {
				return 0
			}
			return 1
		}
		return rank(x.Provider) - rank(y.Provider)
	})
	return out
}
