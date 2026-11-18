package notify

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Kind int

const (
	Input Kind = iota
	Done
	Usage
	Message
	PR
)

var Kinds = []Kind{Input, Done, Usage, Message, PR}

func (k Kind) String() string {
	switch k {
	case Done:
		return "done"
	case Usage:
		return "usage"
	case Message:
		return "message"
	case PR:
		return "pr"
	}
	return "input"
}

type Event struct {
	Key  core.ID
	Kind Kind
}

type Toast struct {
	ID       string
	Title    string
	Subtitle string
	Body     string
	Action   ToastAction
}

type ToastAction struct{ ID, Title string }

const actionSep = "#"

func ActionClick(id, action string) string { return id + actionSep + action }

func CutAction(click string) (id, action string) {
	if i := strings.LastIndex(click, actionSep); i >= 0 {
		return click[:i], click[i+len(actionSep):]
	}
	return click, ""
}

var ErrDenied = errors.New("notifications are turned off for bento in System Settings")

type Permission int

const (
	PermissionNone Permission = iota
	PermissionPending
	PermissionGranted
	PermissionDenied
)

const Delay = time.Second

type pending struct {
	kind Kind
	at   time.Time
}

type Notifier struct {
	pending  map[core.ID]pending
	Log      *Log
	Describe func(key core.ID) Detail
}

func (n *Notifier) record(e Entry) {
	if n.Log == nil {
		return
	}
	if n.Describe != nil {
		d := n.Describe(core.ID(e.Key))
		e.Title, e.Where, e.Waiting, e.Tab, e.Active = d.Title, d.Where, d.Waiting, d.Tab, d.Active
	}
	n.Log.Record(e)
}

func New() *Notifier { return &Notifier{pending: map[core.ID]pending{}} }

func (n *Notifier) Observe(key core.ID, status core.Status, visible, focused bool, now time.Time) {
	kind, announce := Input, true
	switch status {
	case core.Blocked:
	case core.Done:
		kind = Done
	default:
		announce = false
	}
	e := Entry{At: now, Event: "observe", Key: string(key), Status: status.String(), Visible: visible, Focused: focused}
	if announce {
		e.Kind = kind.String()
	}
	_, had := n.pending[key]
	if !announce || (visible && focused) {
		delete(n.pending, key)
		switch {
		case had:
			e.Result = "cancelled"
		case announce:
			e.Result = "watched"
		default:
			return
		}
		n.record(e)
		return
	}
	if p, ok := n.pending[key]; ok && p.kind == kind {
		e.Result = "kept"
		n.record(e)
		return
	}
	n.pending[key] = pending{kind: kind, at: now.Add(Delay)}
	e.Result = "scheduled"
	n.record(e)
}

func (n *Notifier) Hurry(now time.Time, key core.ID) {
	p, ok := n.pending[key]
	if !ok || !p.at.After(now) {
		return
	}
	p.at = now
	n.pending[key] = p
	n.record(Entry{At: now, Event: "hurry", Key: string(key), Kind: p.kind.String(), Result: "due now"})
}

func (n *Notifier) Forget(now time.Time, key core.ID) {
	p, ok := n.pending[key]
	if !ok {
		return
	}
	delete(n.pending, key)
	n.record(Entry{At: now, Event: "forget", Key: string(key), Kind: p.kind.String(), Result: "dropped"})
}

func (n *Notifier) Due(now time.Time) []Event {
	var out []Event
	for id, p := range n.pending {
		if !now.Before(p.at) {
			out = append(out, Event{Key: id, Kind: p.kind})
		}
	}
	slices.SortFunc(out, func(a, b Event) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Key, b.Key))
	})
	for _, ev := range out {
		delete(n.pending, ev.Key)
		n.record(Entry{At: now, Event: "due", Key: string(ev.Key), Kind: ev.Kind.String()})
	}
	return out
}

func (n *Notifier) NextDue() (t time.Time, ok bool) {
	for _, p := range n.pending {
		if !ok || p.at.Before(t) {
			t, ok = p.at, true
		}
	}
	return t, ok
}

type Player interface {
	Play(kind Kind, custom string) error
}

type Toaster interface {
	Toast(t Toast) error
}
