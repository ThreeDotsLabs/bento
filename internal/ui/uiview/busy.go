package uiview

import (
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type Actions interface {
	Busy(key string) bool
	Failed(key string) bool
	Reason(key string) string
	BusySince(key string) time.Time
}

type RunHost interface {
	PushCmd(cmd core.Command)
	RunActions() Actions
	RunSite(cmd core.Command) string
}

type ActionRun struct {
	key     string
	Active  bool
	at      time.Time
	seen    bool
	Refused bool
	Reason  string
	body    string
	site    string
}

func (r *ActionRun) Start(u RunHost, gtx layout.Context, cmd core.Command) {
	r.StartAt(u, gtx.Now, cmd)
}

func (r *ActionRun) StartAt(u RunHost, now time.Time, cmd core.Command) {
	u.PushCmd(cmd)
	keys := core.BusyKeys(cmd)
	*r = ActionRun{Active: len(keys) > 0, at: now, seen: false, site: u.RunSite(cmd)}
	if r.Active {
		r.key = keys[0]
	}
	if act, ok := cmd.(core.PRAction); ok {
		r.body = act.Body
	}
}

func (r *ActionRun) Site() string {
	if r.site == "" {
		return forge.GitHubWords.Site
	}
	return r.site
}

func (r *ActionRun) Poll(u RunHost, gtx layout.Context) (running, done, ok bool) {
	acts := u.RunActions()
	if !r.Active {
		if !r.Refused || acts == nil || !acts.Busy(r.key) {
			return false, false, false
		}
		r.Active, r.seen, r.at = true, true, gtx.Now
		r.Refused, r.Reason = false, ""
		return true, false, false
	}
	if acts == nil {
		r.Active = false
		return false, true, true
	}
	if !gtx.Now.After(r.at) {
		return true, false, false
	}
	if acts.Busy(r.key) {
		r.seen = true
		return true, false, false
	}
	r.Active = false
	ok = r.seen && !acts.Failed(r.key)
	if !ok {
		r.Refused, r.Reason = true, acts.Reason(r.key)
	}
	return false, true, ok
}

func (r *ActionRun) Holds(text string) bool {
	return strings.TrimSpace(text) == strings.TrimSpace(r.body)
}

func (r *ActionRun) Running() bool { return r.Active }

func (r *ActionRun) Since() time.Time {
	if !r.Active {
		return time.Time{}
	}
	return r.at
}
