package machelper

import (
	"fmt"
	"io"
	"net"
	"net/http"

	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

type counter interface {
	CountedHelperAnswer(term, account string, responses bool, inner http.Handler) http.Handler
	HasHelperAllowance(term string) bool
	SetHelperAllowances(as []*remenvv1.KeptAllowance)
	HelperUsage() []*remenvv1.UsageReport
	TookHelperUsage(seq uint64)
	WatchHelperUsage() (changed <-chan struct{}, stop func())
}

func (r *relay) counted(k helper.KeptKey, responses bool, inner http.Handler) http.Handler {
	h := inner
	if r.usage != nil {
		account := k.UsageAccount
		if account == "" {
			account = k.Account
		}
		h = r.usage.CountedHelperAnswer(k.Term, account, responses, inner)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !modelroute.Answer(req.Method, req.URL.Path) {
			h.ServeHTTP(w, req)
			return
		}
		rp, ok := r.beginReply(k.Term)
		if !ok {
			abortReply(w)
			return
		}
		defer r.endReply(rp)
		h.ServeHTTP(&replyWriter{w: w, rp: rp}, req)
	})
}

func (r *relay) allowedNow(k helper.KeptKey) bool {
	if !k.Budgeted {
		return true
	}
	return r.usage != nil && r.usage.HasHelperAllowance(k.Term)
}

func (r *relay) usageOpened() ([]*remenvv1.UsageReport, uint64) {
	if r.usage == nil {
		return nil, 0
	}
	reps := r.usage.HelperUsage()
	if len(reps) == 0 {
		return nil, 0
	}
	return reps, reps[len(reps)-1].GetSeq()
}

func (r *relay) sendUsage(write func(*remenvv1.ServerFrame) error, sent uint64, done <-chan struct{}) {
	if r.usage == nil {
		return
	}
	changed, stop := r.usage.WatchHelperUsage()
	defer stop()
	for {
		var fresh []*remenvv1.UsageReport
		for _, rep := range r.usage.HelperUsage() {
			if rep.GetSeq() > sent {
				fresh = append(fresh, rep)
			}
		}
		if len(fresh) > 0 {
			if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Usage{Usage: &remenvv1.KeptUsage{Reports: fresh}}}); err != nil {
				return
			}
			sent = fresh[len(fresh)-1].GetSeq()
		}
		select {
		case <-done:
			return
		case <-changed:
		}
	}
}

func usageOf(r *remenvv1.UsageReport) remenv.UsageReport {
	u := remenv.UsageReport{Seq: r.GetSeq(), TerminalID: r.GetTerminalId(), Account: r.GetAccount(), Model: r.GetModel(),
		Input: r.GetInput(), Output: r.GetOutput(), CacheRead: r.GetCacheRead(), CacheWrite: r.GetCacheWrite(),
		Failed: r.GetFailed(), Unread: r.GetUnread(), At: r.GetAt().AsTime(), Lost: r.GetLost(), Hold: remenv.HoldWord(r.GetHold())}
	for _, l := range r.GetLimits() {
		u.Limits = append(u.Limits, remenv.RemEnvLimit{Kind: l.GetKind(), Scope: l.GetScope(), Percent: l.GetPercent(), ResetsAt: l.GetResetsAt().AsTime()})
	}
	return u
}

func keptAllowances(as []remenv.Allowance) *remenvv1.KeptAllowances {
	ka := &remenvv1.KeptAllowances{}
	for _, a := range as {
		ka.Allowances = append(ka.Allowances, &remenvv1.KeptAllowance{TerminalId: a.TerminalID, Held: a.Held, Sentence: a.Sentence,
			Limitless: a.Limitless, Left: a.Left, AtLimit: a.AtLimit, Ended: a.Ended})
	}
	return ka
}

type connWriter struct {
	c     net.Conn
	h     http.Header
	wrote bool
}

func (w *connWriter) Header() http.Header {
	if w.h == nil {
		w.h = http.Header{}
	}
	return w.h
}

func (w *connWriter) WriteHeader(code int) {
	if w.wrote {
		return
	}
	w.wrote = true
	h := w.Header()
	for k := range h {
		if modelroute.HopByHop(k) {
			h.Del(k)
		}
	}
	h.Set("Connection", "close")
	_, _ = fmt.Fprintf(w.c, "HTTP/1.1 %d %s\r\n", code, http.StatusText(code))
	_ = h.Write(w.c)
	_, _ = io.WriteString(w.c, "\r\n")
}

func (w *connWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.c.Write(p)
}

func (w *connWriter) Flush() {}

func answerWith(w http.ResponseWriter, resp *http.Response) {
	for k, vs := range resp.Header {
		if !modelroute.HopByHop(k) {
			w.Header()[k] = vs
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
