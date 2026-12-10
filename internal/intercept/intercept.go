package intercept

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Request struct {
	Method string
	Path   string
	Header http.Header
}

type Provider interface {
	Watch(req Request) Watch
}

type Watch interface {
	Head(status int, h http.Header)
	Body(p []byte)
	ID() string
	End(err error) Report
}

var ErrAgentLeft = errors.New("the agent hung up")

type Report struct {
	Status   int
	ID       string
	Model    string
	Limits   []core.UsageLimit
	Plan     Plan
	Usage    Usage
	Trouble  core.APITrouble
	Complete bool
	Unread   []string
}

type Plan struct {
	Status   string `json:"status,omitempty"`
	Claim    string `json:"claim,omitempty"`
	Fallback string `json:"fallback,omitempty"`
	Overage  string `json:"overage,omitempty"`
}

func (p Plan) IsZero() bool { return p == Plan{} }

type Usage struct {
	Input      int64   `json:"input,omitempty"`
	Output     int64   `json:"output,omitempty"`
	CacheRead  int64   `json:"cacheRead,omitempty"`
	CacheWrite int64   `json:"cacheWrite,omitempty"`
	Cost       float64 `json:"cost,omitempty"`
}

func (u Usage) IsZero() bool { return u == Usage{} }

func price(f *float64) (float64, bool) {
	if f == nil || math.IsNaN(*f) || math.IsInf(*f, 0) || *f < 0 {
		return 0, false
	}
	return *f, true
}

const (
	MaxRead   = 64 << 20
	MaxUnread = 8
)

type Tap struct {
	w       Watch
	status  int
	read    int
	stopped string
	id      string
	packed  bool
	gz      []byte
}

func Start(p Provider, req Request) *Tap {
	t := &Tap{}
	if p == nil {
		return t
	}
	req.Header = req.Header.Clone()
	t.guard("start", func() { t.w = p.Watch(req) })
	return t
}

func (t *Tap) Head(status int, h http.Header) {
	t.status = status
	if t.w == nil {
		return
	}
	h = h.Clone()
	if strings.EqualFold(strings.TrimSpace(h.Get("Content-Encoding")), "gzip") {
		t.packed = true
		h.Del("Content-Encoding")
		h.Del("Content-Length")
	}
	t.guard("head", func() { t.w.Head(status, h) })
}

func (t *Tap) Body(p []byte) {
	if t.w == nil || len(p) == 0 {
		return
	}
	if t.read+len(p) > MaxRead {
		t.stop("the answer is longer than " + fmt.Sprint(MaxRead>>20) + " MB")
		return
	}
	t.read += len(p)
	if t.packed {
		t.gz = append(t.gz, p...)
		return
	}
	t.guard("body", func() { t.w.Body(p) })
	if t.w != nil && t.id == "" {
		t.guard("id", func() { t.id = t.w.ID() })
	}
}

func (t *Tap) ID() string { return t.id }

func (t *Tap) End(err error) Report {
	if t.packed {
		t.unpack()
	}
	var r Report
	if t.w != nil {
		w := t.w
		t.guard("end", func() { r = w.End(err) })
	}
	if r.ID == "" {
		r.ID = t.id
	}
	r.Status = t.status
	if t.stopped != "" {
		r.Unread = note(r.Unread, "stopped reading: "+t.stopped)
	}
	return r
}

func (t *Tap) unpack() {
	gz, packed := t.gz, t.packed
	t.gz, t.packed = nil, false
	if t.w == nil || !packed || len(gz) == 0 {
		return
	}
	noted := func(why string) {
		if t.stopped == "" {
			t.stopped = why
		}
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		noted("the answer's gzip: " + err.Error())
		return
	}
	buf := make([]byte, 32<<10)
	unpacked := 0
	for t.w != nil {
		n, rerr := zr.Read(buf)
		if unpacked += n; unpacked > MaxRead {
			noted("the answer is longer than " + fmt.Sprint(MaxRead>>20) + " MB")
			break
		}
		if n > 0 {
			p := buf[:n]
			t.guard("body", func() { t.w.Body(p) })
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			noted("the answer's gzip: " + rerr.Error())
			break
		}
	}
	if t.w != nil && t.id == "" {
		t.guard("id", func() { t.id = t.w.ID() })
	}
}

func (t *Tap) guard(stage string, f func()) {
	if rep, ok := crash.Catch("reading an API answer ("+stage+")", f); !ok {
		t.stop("panic in " + stage + ": " + rep.Value)
	}
}

func (t *Tap) stop(why string) {
	if t.stopped == "" {
		t.stopped = why
	}
	t.w = nil
}

func note(notes []string, s string) []string {
	for _, n := range notes {
		if n == s {
			return notes
		}
	}
	if len(notes) >= MaxUnread {
		return notes
	}
	return append(notes, s)
}

func retryAfter(h http.Header, now time.Time) time.Time {
	v := h.Get("Retry-After")
	if v == "" {
		return time.Time{}
	}
	var secs int
	if _, err := fmt.Sscanf(v, "%d", &secs); err == nil && secs >= 0 {
		return now.Add(time.Duration(secs) * time.Second)
	}
	if at, err := http.ParseTime(v); err == nil {
		return at
	}
	return time.Time{}
}
