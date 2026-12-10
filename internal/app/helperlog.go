package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

type helperEvent struct {
	At    time.Time `json:"at"`
	Event string    `json:"event"`
	PID   int       `json:"pid,omitempty"`
	Build string    `json:"build,omitempty"`
	Pane  core.ID   `json:"pane,omitempty"`
	Term  string    `json:"term,omitempty"`
	From  string    `json:"from,omitempty"`
	To    string    `json:"to,omitempty"`
	Why   string    `json:"why,omitempty"`
	Count int       `json:"count,omitempty"`
}

const (
	helperAttached       = "attached"
	helperAttachEnded    = "attach ended"
	helperHandedOver     = "handed over"
	helperCantHand       = "can't hand over"
	helperReplaced       = "replaced"
	helperFoundAgain     = "agent found again"
	helperGone           = "agent gone"
	helperEndedThere     = "agent ended there"
	helperUpdateAsked    = "update asked"
	helperEndedAll       = "ended by the user"
	helperGivenBack      = "terminal given back"
	helperAttachRetry    = "attach tried again"
	helperAttachFailed   = "attach failed"
	helperAnother        = "another helper process answers"
	helperProven         = "agent proven"
	helperProofFailed    = "proof failed"
	helperProofNothing   = "proof got no answer"
	helperProofAnswer    = "proof answer"
	helperResumedInBento = "resumed inside bento"
)

var helperLogMu sync.Mutex

func (a *App) helperLogPath() string {
	if a.HelperLog != "" {
		return a.HelperLog
	}
	if a.Perf == nil {
		return ""
	}
	dir := perf.DefaultFreezeDir(a.Files)
	if dir == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(dir), "helper.jsonl")
}

func (a *App) logHelper(e helperEvent) {
	path := a.helperLogPath()
	if path == "" {
		return
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	helperLogMu.Lock()
	defer helperLogMu.Unlock()
	f, err := a.Files.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}

func (a *App) logHelperAttach(rel helper.Relay) {
	h := &a.helperRun
	h.relayMu.Lock()
	before := h.pid
	h.pid = rel.PID
	h.relayMu.Unlock()
	a.logHelper(helperEvent{Event: helperAttached, PID: rel.PID, Build: rel.Build, Why: "relay at " + rel.Addr})
	if before == 0 || rel.PID == 0 || before == rel.PID {
		return
	}
	why := "the helper before (" + strconv.Itoa(before) + ") has ended"
	if processRuns(before) {
		why = "the helper before (" + strconv.Itoa(before) + ") still runs: two helpers"
	}
	a.logHelper(helperEvent{Event: helperAnother, PID: rel.PID, Build: rel.Build, Why: why})
}

func processRuns(pid int) bool {
	return pid > 0 && syscall.Kill(pid, 0) == nil
}
