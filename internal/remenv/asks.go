package remenv

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"
)

const (
	AskHeld     = "held"
	AskRead     = "read"
	AskOpencode = "opencode"
)

type AskWhose int

const (
	BentosCall AskWhose = iota + 1
	AgentsOwn
)

var AskKinds = map[string]AskWhose{
	AskHeld:     BentosCall,
	AskRead:     BentosCall,
	AskOpencode: AgentsOwn,
}

func MayAnswer(kind string) bool { return AskKinds[kind] == AgentsOwn }

type OwnAsk struct {
	ID                              uint64
	Kind                            string
	Server, Tool, Object, Args, Why string
}

type AskOutcome int

const (
	AskEnded AskOutcome = iota
	AskAllowed
	AskDenied
)

const (
	maxAskName   = 128
	maxAskObject = 512
	maxAskWhy    = 512
	maxAskArgs   = 32 << 10
	maxAskLines  = 400
	MaxOwnAsks   = 16
	maxAskDone   = 64
)

func CheckOwnAsk(a OwnAsk) (OwnAsk, error) {
	if a.ID == 0 {
		return OwnAsk{}, errors.New("an ask without an id")
	}
	if _, ok := AskKinds[a.Kind]; !ok {
		return OwnAsk{}, errors.New("an ask of a kind bento doesn't know")
	}
	line := func(s string, max int) string {
		s, _, _ = strings.Cut(RemEnvWords(s, max, 1), "\n")
		return strings.TrimSpace(s)
	}
	a.Server, a.Tool = line(a.Server, maxAskName), line(a.Tool, maxAskName)
	if a.Server == "" || a.Tool == "" {
		return OwnAsk{}, errors.New("an ask that names no tool")
	}
	a.Object, a.Why = line(a.Object, maxAskObject), line(a.Why, maxAskWhy)
	a.Args = RemEnvWords(a.Args, maxAskArgs, maxAskLines)
	return a, nil
}

type AskSink interface {
	Ask(asker, name string, a OwnAsk)
	Answered(id uint64, by, byName string, allow bool)
	Settled(asker string, id uint64, byName string, out AskOutcome)
}

type AskRelay struct {
	mu     sync.Mutex
	apps   map[string]askApp
	asks   []RelayedAsk
	queued []QueuedAnswer
	done   []AskKey
}

type askApp struct {
	name string
	sink AskSink
}

type AskKey struct {
	Asker string `json:"asker"`
	ID    uint64 `json:"id"`
}

type RelayedAsk struct {
	Asker     string `json:"asker"`
	AskerName string `json:"askerName"`
	Ask       OwnAsk `json:"ask"`
}

type QueuedAnswer struct {
	Asker  string `json:"asker"`
	ID     uint64 `json:"id"`
	By     string `json:"by"`
	ByName string `json:"byName"`
	Allow  bool   `json:"allow"`
	Kind   string `json:"kind,omitempty"`
}

type RelayState struct {
	Asks   []RelayedAsk   `json:"asks,omitempty"`
	Queued []QueuedAnswer `json:"queued,omitempty"`
	Done   []AskKey       `json:"done,omitempty"`
}

func (r *AskRelay) Attach(device, name string, sink AskSink) {
	if device == "" {
		return
	}
	r.mu.Lock()
	if r.apps == nil {
		r.apps = map[string]askApp{}
	}
	r.apps[device] = askApp{name: name, sink: sink}
	var calls []func()
	for _, x := range r.asks {
		if x.Asker != device {
			calls = append(calls, func() { sink.Ask(x.Asker, x.AskerName, x.Ask) })
		}
	}
	r.queued = slices.DeleteFunc(r.queued, func(q QueuedAnswer) bool {
		if q.Asker != device {
			return false
		}
		calls = append(calls, func() { sink.Answered(q.ID, q.By, q.ByName, q.Allow) })
		return true
	})
	r.mu.Unlock()
	run(calls)
}

func (r *AskRelay) Detach(device string, sink AskSink) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a, ok := r.apps[device]; ok && a.sink == sink {
		delete(r.apps, device)
	}
}

func (r *AskRelay) Post(device string, a OwnAsk) {
	a, err := CheckOwnAsk(a)
	if device == "" || err != nil {
		return
	}
	key := AskKey{device, a.ID}
	r.mu.Lock()
	app, ok := r.apps[device]
	n := 0
	for _, x := range r.asks {
		if x.Asker == device {
			n++
		}
	}
	if !ok || n >= MaxOwnAsks || slices.Contains(r.done, key) || slices.ContainsFunc(r.asks, func(x RelayedAsk) bool { return x.Asker == device && x.Ask.ID == a.ID }) {
		r.mu.Unlock()
		return
	}
	r.asks = append(r.asks, RelayedAsk{Asker: device, AskerName: app.name, Ask: a})
	calls := r.others(func(s AskSink) { s.Ask(device, app.name, a) }, device)
	r.mu.Unlock()
	run(calls)
}

func (r *AskRelay) Open(device string, ids []uint64) {
	if device == "" {
		return
	}
	r.mu.Lock()
	var calls []func()
	r.asks = slices.DeleteFunc(r.asks, func(x RelayedAsk) bool {
		if x.Asker != device || slices.Contains(ids, x.Ask.ID) {
			return false
		}
		r.ended(AskKey{device, x.Ask.ID})
		calls = append(calls, r.others(func(s AskSink) { s.Settled(device, x.Ask.ID, "", AskEnded) }, device)...)
		return true
	})
	r.queued = slices.DeleteFunc(r.queued, func(q QueuedAnswer) bool { return q.Asker == device && !slices.Contains(ids, q.ID) })
	r.mu.Unlock()
	run(calls)
}

func (r *AskRelay) End(device string, id uint64, out AskOutcome) {
	r.mu.Lock()
	i := slices.IndexFunc(r.asks, func(x RelayedAsk) bool { return x.Asker == device && x.Ask.ID == id })
	if device == "" || i < 0 {
		r.mu.Unlock()
		return
	}
	r.asks = slices.Delete(r.asks, i, i+1)
	r.ended(AskKey{device, id})
	out = CheckOutcome(out)
	by := ""
	if out != AskEnded {
		by = r.apps[device].name
	}
	calls := r.others(func(s AskSink) { s.Settled(device, id, by, out) }, device)
	r.mu.Unlock()
	run(calls)
}

func (r *AskRelay) Answer(device, asker string, id uint64, allow bool) {
	r.mu.Lock()
	i := slices.IndexFunc(r.asks, func(x RelayedAsk) bool { return x.Asker == asker && x.Ask.ID == id })
	app, attached := r.apps[device]
	if device == "" || device == asker || i < 0 || !attached || !MayAnswer(r.asks[i].Ask.Kind) {
		r.mu.Unlock()
		return
	}
	kind := r.asks[i].Ask.Kind
	r.asks = slices.Delete(r.asks, i, i+1)
	r.ended(AskKey{asker, id})
	out := AskDenied
	if allow {
		out = AskAllowed
	}
	var calls []func()
	if to, ok := r.apps[asker]; ok {
		calls = append(calls, func() { to.sink.Answered(id, device, app.name, allow) })
	} else {
		r.queued = append(r.queued, QueuedAnswer{Asker: asker, ID: id, By: device, ByName: app.name, Allow: allow, Kind: kind})
		if len(r.queued) > maxAskDone {
			r.queued = r.queued[len(r.queued)-maxAskDone:]
		}
	}
	calls = append(calls, r.others(func(s AskSink) { s.Settled(asker, id, app.name, out) }, asker, device)...)
	r.mu.Unlock()
	run(calls)
}

func (r *AskRelay) State() RelayState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return RelayState{Asks: slices.Clone(r.asks), Queued: slices.Clone(r.queued), Done: slices.Clone(r.done)}
}

func (r *AskRelay) Restore(st RelayState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asks = nil
	for _, x := range st.Asks {
		if a, err := CheckOwnAsk(x.Ask); err == nil && x.Asker != "" {
			x.Ask = a
			r.asks = append(r.asks, x)
		}
	}
	r.queued = slices.DeleteFunc(slices.Clone(st.Queued), func(q QueuedAnswer) bool { return !MayAnswer(q.Kind) })
	r.done = slices.Clone(st.Done)
}

func (r *AskRelay) ended(k AskKey) {
	r.done = append(r.done, k)
	if len(r.done) > maxAskDone {
		r.done = r.done[len(r.done)-maxAskDone:]
	}
}

func (r *AskRelay) others(f func(AskSink), out ...string) []func() {
	var calls []func()
	for dev, a := range r.apps {
		if !slices.Contains(out, dev) {
			calls = append(calls, func() { f(a.sink) })
		}
	}
	return calls
}

func run(calls []func()) {
	for _, c := range calls {
		c()
	}
}

type AskBox struct {
	mu      sync.Mutex
	open    []OwnAsk
	ended   []EndedAsk
	changed chan struct{}
}

type EndedAsk struct {
	ID  uint64
	Out AskOutcome
}

func (b *AskBox) Post(a OwnAsk) {
	b.mu.Lock()
	if !slices.ContainsFunc(b.open, func(x OwnAsk) bool { return x.ID == a.ID }) {
		b.open = append(b.open, a)
	}
	b.mu.Unlock()
	b.poke()
}

func (b *AskBox) End(id uint64, out AskOutcome) {
	b.mu.Lock()
	n := len(b.open)
	b.open = slices.DeleteFunc(b.open, func(x OwnAsk) bool { return x.ID == id })
	if len(b.open) != n {
		b.ended = append(b.ended, EndedAsk{id, out})
		if len(b.ended) > maxAskDone {
			b.ended = b.ended[len(b.ended)-maxAskDone:]
		}
	}
	b.mu.Unlock()
	b.poke()
}

func (b *AskBox) Open() []OwnAsk {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.open)
}

func (b *AskBox) TakeEnded() []EndedAsk {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.ended
	b.ended = nil
	return e
}

func (b *AskBox) Changed() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.changed == nil {
		b.changed = make(chan struct{}, 1)
	}
	return b.changed
}

func (b *AskBox) poke() {
	b.mu.Lock()
	if b.changed == nil {
		b.changed = make(chan struct{}, 1)
	}
	c := b.changed
	b.mu.Unlock()
	select {
	case c <- struct{}{}:
	default:
	}
}

func CheckMac(device, name string) (string, string, bool) {
	if !deviceIDRe.MatchString(device) {
		return "", "", false
	}
	return device, MacName(name), true
}

func MacName(name string) string {
	name = Line(strings.Map(func(r rune) rune {
		switch {
		case r == '"':
			return '\''
		case unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, strings.TrimSpace(firstLine(name))), 64)
	if name = strings.TrimSpace(name); name == "" {
		return "another Mac"
	}
	return name
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.ReplaceAll(s, "\r", "\n"), "\n")
	return s
}

func CheckOutcome(out AskOutcome) AskOutcome {
	if out != AskAllowed && out != AskDenied {
		return AskEnded
	}
	return out
}
