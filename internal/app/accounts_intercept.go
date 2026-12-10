package app

import (
	"cmp"
	"errors"
	"log"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const stallAfter = 90 * time.Second

type apiSaid struct {
	mu     sync.Mutex
	panes  map[core.ID]core.APITrouble
	counts map[core.ID]core.APIDay
	tokens map[tokensOf]core.Tokens
	unread map[tokensOf]int
	billed map[tokensOf]bool
	posted bool
}

type tokensOf struct {
	account, pane core.ID
	model         string
}

func (a *App) countRequest(acc, pane core.ID, model string, add core.APIDay, unread bool) {
	a.said.mu.Lock()
	if a.said.counts == nil {
		a.said.counts = map[core.ID]core.APIDay{}
	}
	c := a.said.counts[acc]
	c.Requests += add.Requests
	c.Failed += add.Failed
	c.Input += add.Input
	c.Output += add.Output
	c.CacheRead += add.CacheRead
	c.CacheWrite += add.CacheWrite
	c.Cost += add.Cost
	for _, h := range add.RemEnvs {
		if !slices.Contains(c.RemEnvs, h) {
			c.RemEnvs = append(c.RemEnvs, h)
		}
	}
	a.said.counts[acc] = c
	if add.Cost > 0 {
		if a.said.billed == nil {
			a.said.billed = map[tokensOf]bool{}
		}
		a.said.billed[tokensOf{account: acc, pane: pane, model: model}] = true
	}
	if used := (core.Tokens{Input: add.Input, Output: add.Output, CacheRead: add.CacheRead, CacheWrite: add.CacheWrite}); used != (core.Tokens{}) {
		if a.said.tokens == nil {
			a.said.tokens = map[tokensOf]core.Tokens{}
		}
		of := tokensOf{account: acc, pane: pane, model: model}
		a.said.tokens[of] = a.said.tokens[of].Add(used)
	} else if unread {
		if a.said.unread == nil {
			a.said.unread = map[tokensOf]int{}
		}
		a.said.unread[tokensOf{account: acc, pane: pane, model: model}]++
	}
	if a.said.posted {
		a.said.mu.Unlock()
		return
	}
	a.said.posted = true
	a.said.mu.Unlock()
	if !a.postIfRoom(a.takeCounts) {
		a.said.mu.Lock()
		a.said.posted = false
		a.said.mu.Unlock()
	}
}

func (a *App) takeCounts() {
	a.said.mu.Lock()
	counts, tokens, unread, billed := a.said.counts, a.said.tokens, a.said.unread, a.said.billed
	a.said.counts, a.said.tokens, a.said.unread, a.said.billed, a.said.posted = nil, nil, nil, nil, false
	a.said.mu.Unlock()
	at := a.clock()
	for acc, c := range counts {
		a.apply(at, core.CountAPIRequests{AccountID: acc, At: at, Add: c})
	}
	whose := make([]tokensOf, 0, len(tokens)+len(unread))
	for of := range tokens {
		whose = append(whose, of)
	}
	for of := range unread {
		if _, counted := tokens[of]; !counted {
			whose = append(whose, of)
		}
	}
	for of := range billed {
		if _, counted := tokens[of]; !counted && unread[of] == 0 {
			whose = append(whose, of)
		}
	}
	slices.SortFunc(whose, func(x, y tokensOf) int {
		return cmp.Or(cmp.Compare(x.account, y.account), cmp.Compare(x.pane, y.pane), cmp.Compare(x.model, y.model))
	})
	for _, of := range whose {
		a.apply(at, core.CountAgentTokens{PaneID: of.pane, AccountID: of.account, Model: of.model, Tokens: tokens[of], Unread: unread[of], Billed: billed[of], At: at})
	}
}

type answerWatcher interface {
	head(status int, h http.Header)
	body(p []byte)
	unreachable(err error)
	end(err error)
}

type noWatch struct{}

func (noWatch) head(int, http.Header) {}
func (noWatch) body([]byte)           {}
func (noWatch) unreachable(error)     {}
func (noWatch) end(error)             {}

type answerWatch struct {
	a           *App
	pane        core.ID
	acc         core.Account
	path        string
	service     string
	tap         *intercept.Tap
	sent, first time.Time
	stall       *time.Timer
	mu          sync.Mutex
	stalled     bool
	ended       bool
	passed      bool
	limitsOnly  bool
	org         string
}

func (a *App) watchAnswer(pane core.ID, acc core.Account, req *http.Request, path string) *answerWatch {
	w := a.newWatch(pane, acc, req, path)
	if modelAnswerPath(path) {
		w.stall = time.AfterFunc(a.stallAfter(), w.stalledNow)
	}
	return w
}

func (a *App) watchLimits(pane core.ID, acc core.Account, req *http.Request, path string) *answerWatch {
	w := a.newWatch(pane, acc, req, path)
	w.limitsOnly = true
	return w
}

func (a *App) newWatch(pane core.ID, acc core.Account, req *http.Request, path string) *answerWatch {
	provider := intercept.For(acc.Agent)
	if a.Accounts.Intercept != nil {
		provider = a.Accounts.Intercept(acc.Agent)
	}
	w := &answerWatch{
		a: a, pane: pane, acc: acc, path: path, service: a.apiService(acc),
		tap:  intercept.Start(provider, intercept.Request{Method: req.Method, Path: path, Header: req.Header}),
		sent: a.now(),
	}
	return w
}

func (a *App) apiService(acc core.Account) string {
	if acc.Kind == core.AccountGateway && acc.Gateway.URL != "" {
		return proxyHost(a.proxyBase(acc))
	}
	if acc.Agent == core.AgentCodex {
		if acc.Kind == core.AccountPlan {
			return "ChatGPT"
		}
		return "OpenAI"
	}
	return "Anthropic"
}

func (w *answerWatch) head(status int, h http.Header) {
	w.first = time.Now()
	w.moved()
	w.org = h.Get("anthropic-organization-id")
	w.tap.Head(status, h)
}

func (w *answerWatch) body(p []byte) {
	w.moved()
	w.tap.Body(p)
	w.passOn(w.tap.ID())
}

func (w *answerWatch) passOn(id string) {
	ids := w.a.Accounts.PassedOn
	if w.passed || id == "" || ids == nil || !modelAnswerPath(w.path) {
		return
	}
	w.passed = true
	if err := ids.Pass(w.acc.Agent, id, w.a.clock()); err != nil {
		w.a.passOnFailed.Do(func() { log.Printf("keeping the ids of the answers bento passed on: %v", err) })
	}
}

func (w *answerWatch) moved() {
	if w.stall != nil {
		w.stall.Reset(w.a.stallAfter())
	}
	w.mu.Lock()
	was := w.stalled
	w.stalled = false
	w.mu.Unlock()
	if was {
		w.a.tellTrouble(w.pane, core.APITrouble{})
	}
}

func (a *App) stallAfter() time.Duration {
	if a.Accounts.StallAfter > 0 {
		return a.Accounts.StallAfter
	}
	return stallAfter
}

func (w *answerWatch) stalledNow() {
	crash.Guard("an API answer that stalled", func() {
		w.mu.Lock()
		if w.ended {
			w.mu.Unlock()
			return
		}
		w.stalled = true
		w.mu.Unlock()
		w.a.tellTrouble(w.pane, core.APITrouble{Kind: core.TroubleStalled, Service: w.service, At: w.a.clock().Add(-w.a.stallAfter())})
	})
}

func (w *answerWatch) unreachable(err error) {
	w.stop()
	if modelAnswerPath(w.path) && !w.limitsOnly {
		w.a.tellTrouble(w.pane, core.APITrouble{Kind: core.TroubleUnreachable, Service: w.service, Line: said.Of(err), At: w.a.clock()})
		w.a.countRequest(w.acc.ID, w.pane, "", core.APIDay{Requests: 1, Failed: 1}, false)
	}
	w.log(intercept.Report{Trouble: core.APITrouble{Kind: core.TroubleUnreachable, Line: said.Of(err)}}, false)
}

func (w *answerWatch) end(err error) {
	w.stop()
	r := w.tap.End(err)
	w.passOn(r.ID)
	if len(r.Limits) > 0 {
		at := w.a.clock()
		account, limits, pane := w.acc.ID, r.Limits, w.pane
		w.a.postIfRoom(func() {
			if w.a.limitsCount(account, pane) {
				w.a.apply(at, core.ReportAccountUsage{AccountID: account, Limits: limits, At: at})
			}
		})
	}
	if w.limitsOnly {
		return
	}
	left := errors.Is(err, intercept.ErrAgentLeft)
	switch {
	case !modelAnswerPath(w.path) || left:
	case !r.Trouble.None():
		t := r.Trouble
		t.Service = w.service
		if t.Kind == core.TroubleKey && w.acc.Agent == core.AgentCodex {
			t.Service = "OpenAI"
		}
		if t.At.IsZero() {
			t.At = w.a.clock()
		}
		w.a.tellTrouble(w.pane, t)
		if t.Kind == core.TroubleKey && w.pane != core.CallerConcierge {
			w.a.planKeyRefused(w.acc, w.pane)
		}
	case r.Complete:
		w.a.tellTrouble(w.pane, core.APITrouble{})
		w.a.keyWorks(w.acc)
		if w.org != "" {
			pane, org := w.pane, w.org
			w.a.postIfRoom(func() { w.a.planAnswered(pane, org) })
		}
	}
	if modelAnswerPath(w.path) {
		add := core.APIDay{Requests: 1, Input: r.Usage.Input, Output: r.Usage.Output, CacheRead: r.Usage.CacheRead, CacheWrite: r.Usage.CacheWrite, Cost: r.Usage.Cost}
		if !left && !r.Trouble.None() {
			add.Failed = 1
		}
		w.a.countRequest(w.acc.ID, w.pane, r.Model, add, !left && r.Trouble.None() && r.Complete)
		if w.acc.Agent == core.AgentCodex {
			elapsed := time.Since(w.sent)
			w.a.postIfRoom(func() {
				if w.pane == core.CallerConcierge {
					if s := w.a.conc.session; s == nil || s.started.After(w.sent) {
						return
					}
					if r.Model != "" {
						w.a.conc.metrics.Model = r.Model
					}
					w.a.conc.metrics.APIDuration += elapsed
					return
				}
				s := w.a.sessions.get(w.pane)
				if s == nil || s.started.After(w.sent) {
					return
				}
				ag, ok := w.a.State.AgentForPane(w.pane)
				if !ok || w.a.State.OpencodePane(w.pane) {
					return
				}
				model := ag.Model
				if r.Model != "" {
					model = r.Model
				}
				w.a.apply(w.a.clock(), core.AgentSetInfo{AgentID: ag.ID, Model: model, Effort: ag.Effort, ContextUsed: ag.ContextUsed, Cost: ag.Cost, CostKnown: ag.CostKnown, APIDuration: ag.APIDuration + elapsed})
			})
		}
	}
	w.log(r, left)
}

func (w *answerWatch) stop() {
	if w.stall != nil {
		w.stall.Stop()
	}
	w.mu.Lock()
	w.ended = true
	w.mu.Unlock()
}

func (a *App) tellTrouble(pane core.ID, t core.APITrouble) {
	a.said.mu.Lock()
	last := a.said.panes[pane]
	a.said.mu.Unlock()
	if sameTrouble(last, t) {
		return
	}
	if !a.postIfRoom(func() { a.apply(a.clock(), core.ReportAPITrouble{PaneID: pane, Trouble: t}) }) {
		return
	}
	a.said.mu.Lock()
	if a.said.panes == nil {
		a.said.panes = map[core.ID]core.APITrouble{}
	}
	if t.None() {
		delete(a.said.panes, pane)
	} else {
		a.said.panes[pane] = t
	}
	a.said.mu.Unlock()
}

func sameTrouble(a, b core.APITrouble) bool {
	return a.Kind == b.Kind && a.Service == b.Service && a.Line == b.Line && a.RetryAt.Equal(b.RetryAt)
}

type APILogEntry struct {
	At      time.Time        `json:"at"`
	Pane    core.ID          `json:"pane"`
	Account core.ID          `json:"account"`
	Path    string           `json:"path"`
	Status  int              `json:"status,omitempty"`
	MS      int64            `json:"ms"`
	FirstMS int64            `json:"firstMs,omitempty"`
	Model   string           `json:"model,omitempty"`
	Usage   *intercept.Usage `json:"usage,omitempty"`
	Plan    *intercept.Plan  `json:"plan,omitempty"`
	Trouble string           `json:"trouble,omitempty"`
	Line    string           `json:"line,omitempty"`
	Left    bool             `json:"left,omitempty"`
	Unread  []string         `json:"unread,omitempty"`
}

func (w *answerWatch) log(r intercept.Report, left bool) {
	log := w.a.Accounts.APILog
	if log == nil {
		return
	}
	now := time.Now()
	e := APILogEntry{
		At: w.a.clock(), Pane: w.pane, Account: w.acc.ID, Path: w.path, Status: r.Status,
		MS: now.Sub(w.sent).Milliseconds(), Model: r.Model,
		Trouble: r.Trouble.Kind, Line: r.Trouble.Line, Left: left, Unread: r.Unread,
	}
	if !w.first.IsZero() {
		e.FirstMS = w.first.Sub(w.sent).Milliseconds()
	}
	if !r.Usage.IsZero() {
		u := r.Usage
		e.Usage = &u
	}
	if !r.Plan.IsZero() {
		p := r.Plan
		e.Plan = &p
	}
	crash.Go("writing api.jsonl", func() { log.Record(e) })
}

func DefaultAPILogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "api.jsonl")
}

func modelAnswerPath(path string) bool {
	return path == "/v1/messages" || path == "/v1/responses" || path == "/backend-api/codex/responses"
}
