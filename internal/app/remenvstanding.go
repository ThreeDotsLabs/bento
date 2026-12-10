package app

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func standingKey(id core.ID, job, subject string) string {
	return string(id) + "\x00" + job + "\x00" + subject
}

func (a *App) remEnvJobFailed(id core.ID, s remenv.Standing) {
	st := a.remEnvsState()
	st.mu.Lock()
	if st.stands == nil {
		st.stands = map[string]bool{}
	}
	st.stands[standingKey(id, s.Job, s.Subject)] = true
	st.mu.Unlock()
	a.post(func() {
		if _, ok := a.State.RemEnv(id); !ok {
			return
		}
		l := a.remEnvLive(id)
		s.At = a.now()
		for i, had := range l.Standing {
			if had.Job == s.Job && had.Subject == s.Subject {
				s.Closed = had.Closed
				l.Standing[i] = s
				return
			}
		}
		l.Standing = append(l.Standing, s)
	})
}

func (a *App) remEnvJobWorked(id core.ID, job, subject string) {
	st := a.remEnvsState()
	key := standingKey(id, job, subject)
	st.mu.Lock()
	stands := st.stands[key]
	delete(st.stands, key)
	st.mu.Unlock()
	if !stands {
		return
	}
	a.post(func() {
		l := a.remEnvsState().live[id]
		if l == nil {
			return
		}
		l.Standing = slices.DeleteFunc(l.Standing, func(s remenv.Standing) bool { return s.Job == job && s.Subject == subject })
	})
}

func (a *App) remEnvKeyLeft(id, account core.ID) {
	a.remEnvJobWorked(id, remenv.JobKeyRead, string(account))
	a.remEnvJobWorked(id, remenv.JobKeyHand, string(account))
}

func (a *App) CloseRemEnvFailure(id core.ID, job, subject string) {
	l := a.remEnvsState().live[id]
	if l == nil {
		return
	}
	for i := range l.Standing {
		if l.Standing[i].Job == job && l.Standing[i].Subject == subject {
			l.Standing[i].Closed = true
		}
	}
}

func standingSaid(s remenv.Standing) string {
	return oswords.Say(s.Whole())
}
