package main

import (
	"fmt"
	"sync"
	"time"
)

const (
	dockBeforeLaunch = iota
	dockLaunched
	dockReopen
	dockMark
	dockAfterReopen
	dockHide
)

const (
	policyRegular    = 0
	policyAccessory  = 1
	policyProhibited = 2
)

const dockRepeatEvery = time.Minute

type dockWatch struct {
	mu            sync.Mutex
	saidAccessory bool
	said          map[string]time.Time
}

func (w *dockWatch) line(moment, policy int, asked, took bool, now time.Time) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if policy == policyAccessory {
		if w.saidAccessory || moment == dockBeforeLaunch {
			return ""
		}
		w.saidAccessory = true
		return "bento's helper: an app with no Dock icon"
	}
	answer := "macOS took the change back to no Dock icon"
	switch {
	case !asked:
		answer = "it did not ask for no Dock icon"
	case !took:
		answer = "macOS refused the change back to no Dock icon"
	}
	s := fmt.Sprintf("bento's helper: %s, macOS had it as %s; %s", dockMomentWords(moment), dockPolicyWords(policy), answer)
	if at, ok := w.said[s]; ok && now.Sub(at) < dockRepeatEvery {
		return ""
	}
	if w.said == nil {
		w.said = map[string]time.Time{}
	}
	w.said[s] = now
	return s
}

func dockMomentWords(moment int) string {
	switch moment {
	case dockBeforeLaunch:
		return "before its launch ended"
	case dockLaunched:
		return "launched"
	case dockReopen:
		return "told to open bento"
	case dockMark:
		return "showing its mark"
	case dockAfterReopen:
		return "2 s after it was told to open bento"
	case dockHide:
		return "taking its mark down"
	}
	return fmt.Sprintf("at moment %d", moment)
}

func dockPolicyWords(policy int) string {
	switch policy {
	case policyRegular:
		return "a regular app, with a Dock icon"
	case policyProhibited:
		return "prohibited, a program with no app"
	}
	return fmt.Sprintf("activation policy %d", policy)
}
