package app

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

const detectedOtherTTL = 7 * 24 * time.Hour

var probeBackoffs = []time.Duration{
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
}

func probeBackoff(failures int) time.Duration {
	if failures <= 0 {
		return probeBackoffs[0]
	}
	idx := failures - 1
	if idx >= len(probeBackoffs) {
		idx = len(probeBackoffs) - 1
	}
	return probeBackoffs[idx]
}

type detectedHostEntry struct {
	Kind forge.Kind `json:"kind"`
	At   time.Time  `json:"at"`
}

type HostProbeState struct {
	Probing   bool
	ProbeErr  string
	NextRetry time.Time
}

type hostProbeRun struct {
	probing   bool
	since     time.Time
	probeErr  string
	failures  int
	nextRetry time.Time
}

type forgeProbes struct {
	mu      sync.Mutex
	saving  sync.Mutex
	entries map[string]detectedHostEntry
	states  map[string]*hostProbeRun
}

func (p *forgeProbes) stateLocked(host string) *hostProbeRun {
	if p.states == nil {
		p.states = map[string]*hostProbeRun{}
	}
	st, ok := p.states[host]
	if !ok {
		st = &hostProbeRun{}
		p.states[host] = st
	}
	return st
}

func (p *forgeProbes) snapshot() (map[string]forge.Kind, map[string]time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.entries) == 0 {
		return nil, nil
	}
	kinds := make(map[string]forge.Kind, len(p.entries))
	ats := make(map[string]time.Time, len(p.entries))
	for h, e := range p.entries {
		kinds[h] = e.Kind
		ats[h] = e.At
	}
	return kinds, ats
}

func normalizeProbeHost(host string) string {
	h := core.GitLabHostOf(host)
	return strings.TrimPrefix(h, "www.")
}

func (a *App) HostProbe(host string) HostProbeState {
	h := normalizeProbeHost(host)
	if h == "" {
		return HostProbeState{}
	}
	a.probes.mu.Lock()
	defer a.probes.mu.Unlock()
	st, ok := a.probes.states[h]
	if !ok {
		return HostProbeState{}
	}
	return HostProbeState{
		Probing:   st.probing,
		ProbeErr:  st.probeErr,
		NextRetry: st.nextRetry,
	}
}

func (a *App) ResolveHost(host string) HostResolution {
	return a.resolveHost(host)
}

func (a *App) RetryHostProbe(host string) {
	h := normalizeProbeHost(host)
	if h == "" || a.resolveHost(h).Source == HostSourceBuiltin {
		return
	}
	a.probes.mu.Lock()
	st := a.probes.stateLocked(h)
	if st.probing {
		a.probes.mu.Unlock()
		return
	}
	_, hadEntry := a.probes.entries[h]
	delete(a.probes.entries, h)
	st.probeErr, st.failures, st.nextRetry = "", 0, time.Time{}
	st.probing, st.since = true, a.now()
	a.probes.mu.Unlock()
	if hadEntry {
		a.publishForges()
		a.saveDetectedHosts()
	}
	a.runProbe(h)
}

func (a *App) ForgetCodeHost(host string) {
	a.invalidateDetectedHost(host)
}

func (a *App) HostState(worktreeID core.ID) forge.HostState {
	sp, _, ok := a.spaceOfWorktree(worktreeID)
	if !ok {
		return forge.HostState{}
	}
	host := a.forgeForSpace(sp.ID).Host
	if host == "" {
		host = sp.ForgeHost
	}
	st := a.hostState(host)
	if st.Host == "" {
		a.pulls.mu.Lock()
		st.Nowhere = a.pulls.space(sp.ID).nowhere
		a.pulls.mu.Unlock()
	}
	return st
}

func (a *App) hostState(host string) forge.HostState {
	h := normalizeProbeHost(host)
	if h == "" {
		return forge.HostState{}
	}
	res := a.resolveHost(h)
	st := forge.HostState{Host: h, Kind: res.Kind, Source: res.Source}
	a.probes.mu.Lock()
	if run, ok := a.probes.states[h]; ok {
		st.Probing, st.ProbeErr = run.probing, run.probeErr
		if run.probing {
			st.ProbingSince = run.since
		}
	}
	a.probes.mu.Unlock()
	return st
}

func (a *App) CodeHosts() []forge.CodeHost {
	hosts := a.codeHostNames()
	out := make([]forge.CodeHost, 0, len(hosts))
	for _, h := range hosts {
		ch := forge.CodeHost{HostState: a.hostState(h)}
		if ch.Source == HostSourceCLI {
			switch ch.Kind {
			case forge.KindGitLab:
				ch.CLI = "glab"
			case forge.KindGitHubEnterprise:
				ch.CLI = "gh"
			}
		}
		if ch.Kind == forge.KindGitLab {
			ch.SignIn = a.hostSignIn(h)
		}
		out = append(out, ch)
	}
	return out
}

func (a *App) codeHostNames() []string {
	seen := map[string]bool{}
	add := func(raw string) {
		if h := normalizeProbeHost(raw); h != "" && a.resolveHost(h).Source != HostSourceBuiltin && !a.sshAlias(h) {
			seen[h] = true
		}
	}
	for h := range a.State.Settings.HostKinds {
		add(h)
	}
	for _, h := range a.State.Settings.GitLabHosts {
		add(h)
	}
	for _, h := range a.glabHosts {
		add(h)
	}
	for _, h := range a.ghHosts {
		add(h)
	}
	a.probes.mu.Lock()
	for h := range a.probes.entries {
		add(h)
	}
	a.probes.mu.Unlock()
	for i := range a.State.Spaces {
		add(a.State.Spaces[i].ForgeHost)
	}
	a.pulls.mu.Lock()
	for _, s := range a.pulls.bySpace {
		add(s.host)
	}
	a.pulls.mu.Unlock()
	return slices.Sorted(maps.Keys(seen))
}

func (a *App) loadDetectedHosts() {
	path := a.Forges.HostKindsFile
	if path == "" {
		return
	}
	fsys := a.Files
	a.background(func() {
		b, err := fsys.ReadFile(path)
		if err != nil {
			return
		}
		var raw map[string]detectedHostEntry
		if json.Unmarshal(b, &raw) != nil || len(raw) == 0 {
			return
		}
		valid := make(map[string]detectedHostEntry, len(raw))
		for k, e := range raw {
			h := normalizeProbeHost(k)
			if h == "" || a.resolveHost(h).Source == HostSourceBuiltin {
				continue
			}
			switch e.Kind {
			case forge.KindGitLab, forge.KindGitHubEnterprise, forge.KindOther:
				valid[h] = e
			}
		}
		if len(valid) == 0 {
			return
		}
		a.post(func() {
			a.probes.mu.Lock()
			if a.probes.entries == nil {
				a.probes.entries = map[string]detectedHostEntry{}
			}
			changed := false
			for h, e := range valid {
				if _, exists := a.probes.entries[h]; !exists {
					a.probes.entries[h] = e
					changed = true
				}
			}
			a.probes.mu.Unlock()
			if changed {
				a.publishForges()
			}
		})
	})
}

func (a *App) saveDetectedHosts() {
	path := a.Forges.HostKindsFile
	if path == "" {
		return
	}
	a.probes.mu.Lock()
	snap := maps.Clone(a.probes.entries)
	a.probes.mu.Unlock()
	if snap == nil {
		snap = map[string]detectedHostEntry{}
	}
	fsys := a.Files
	a.background(func() {
		a.probes.saving.Lock()
		defer a.probes.saving.Unlock()
		b, err := json.MarshalIndent(snap, "", "  ")
		if err != nil {
			return
		}
		b = append(b, '\n')
		if err := fsys.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return
		}
		_ = spacefile.WriteAtomic(fsys, path, b)
	})
}

func (a *App) invalidateDetectedHost(host string) {
	h := normalizeProbeHost(host)
	if h == "" {
		return
	}
	a.probes.mu.Lock()
	_, hadEntry := a.probes.entries[h]
	delete(a.probes.entries, h)
	delete(a.probes.states, h)
	a.probes.mu.Unlock()
	if hadEntry {
		a.publishForges()
		a.saveDetectedHosts()
	}
}

func (a *App) probeHost(host string) {
	a.probeHostWith(host, false)
}

func (a *App) probeHostWith(host string, force bool) {
	h := normalizeProbeHost(host)
	if h == "" || a.resolveHost(h).Source == HostSourceBuiltin || a.sshAlias(h) {
		return
	}
	if !force {
		if res := a.resolveHost(h); res.Kind.Known() {
			return
		}
	}
	now := a.now()
	a.probes.mu.Lock()
	st := a.probes.stateLocked(h)
	if st.probing {
		a.probes.mu.Unlock()
		return
	}
	if !force && !st.nextRetry.IsZero() && now.Before(st.nextRetry) {
		a.probes.mu.Unlock()
		return
	}
	st.probing, st.since = true, now
	a.probes.mu.Unlock()
	a.runProbe(h)
}

func (a *App) runProbe(h string) {
	probe := a.Forges.Probe
	if probe == nil {
		probe = func(ctx context.Context, host string) forge.ProbeResult {
			return forge.ProbeHost(ctx, nil, host)
		}
	}
	a.background(func() {
		res := probe(context.Background(), h)
		a.post(func() {
			a.probeFinished(h, res)
		})
	})
}

func (a *App) probeFinished(host string, res forge.ProbeResult) {
	now := a.now()
	persist := false
	var kind forge.Kind

	a.probes.mu.Lock()
	st := a.probes.stateLocked(host)
	st.probing = false
	switch res.Outcome {
	case forge.ProbeMatched:
		if res.Kind == forge.KindGitLab || res.Kind == forge.KindGitHubEnterprise {
			st.probeErr = ""
			st.failures = 0
			st.nextRetry = time.Time{}
			if a.probes.entries == nil {
				a.probes.entries = map[string]detectedHostEntry{}
			}
			a.probes.entries[host] = detectedHostEntry{Kind: res.Kind, At: now}
			kind = res.Kind
			persist = true
		}
	case forge.ProbeOther:
		st.probeErr = ""
		st.failures = 0
		st.nextRetry = time.Time{}
		if a.probes.entries == nil {
			a.probes.entries = map[string]detectedHostEntry{}
		}
		a.probes.entries[host] = detectedHostEntry{Kind: forge.KindOther, At: now}
		kind = forge.KindOther
		persist = true
	default:
		st.failures++
		st.nextRetry = now.Add(probeBackoff(st.failures))
		if res.Err != nil {
			st.probeErr = said.Of(res.Err)
		} else {
			st.probeErr = "couldn't reach " + host
		}
	}
	a.probes.mu.Unlock()

	if !persist {
		return
	}
	a.publishForges()
	a.saveDetectedHosts()

	resolved := a.resolveHost(host)
	if resolved.Source != HostSourceDetected {
		return
	}
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		on := strings.EqualFold(sp.ForgeHost, host)
		if !on {
			a.pulls.mu.Lock()
			on = strings.EqualFold(a.pulls.space(sp.ID).host, host)
			a.pulls.mu.Unlock()
		}
		if on {
			a.apply(now, core.SetSpaceForge{
				SpaceID: sp.ID,
				Kind:    coreForgeKindOf(kind),
				Host:    host,
			})
		}
	}
	if kind == forge.KindGitLab {
		_ = a.forgeForHost(host).Token()
		a.refreshPullsOn(host)
		a.rereadPagesOn(host)
	}
}
