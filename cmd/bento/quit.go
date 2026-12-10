package main

import (
	"fmt"
	"log"
	"os"
	"runtime/pprof"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/app"
	"github.com/ThreeDotsLabs/bento/internal/closeguard"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

const quitCloseWait = 500 * time.Millisecond

const quitWakeEvery = 50 * time.Millisecond

type windowAtQuit int

const (
	quitHides windowAtQuit = iota
	quitCloses
)

func windowOnQuit(platformHides bool) windowAtQuit {
	if platformHides {
		return quitHides
	}
	return quitCloses
}

func endsWithoutClose(restart, closesLate bool) bool { return restart && closesLate }

func beginQuitting(a *app.App, view *ui.UI, restart bool, ended func(error)) *app.Quitting {
	for _, line := range writeUnsaved(a, view.LeaveSaves()) {
		log.Printf("not saved on quit: %s", line)
	}
	keepSheetAtQuit(a, view.SheetAtQuit(), time.Now())
	loop := quitLoopFacts(a)
	q := a.StartQuitting(restart)
	crash.Go("quitting", func() {
		q.Step("queueReport")
		sends := quitAnalytics(a, loop)
		q.Step("startReportSender")
		if sends {
			startReportSender(analyticsDir)
		}
		q.Step("quitKeyTally")
		quitKeyTally()
		err := a.CloseQuitting(q)
		log.Printf("quit took %v: %s", q.Took(time.Now()).Round(10*time.Millisecond), strings.Join(q.Said(), "; "))
		ended(err)
	})
	return q
}

var leaving = &processEnd{
	exit:        os.Exit,
	fatal:       func(err error) { log.Fatal(err) },
	relaunch:    relaunch,
	stopProfile: pprof.StopCPUProfile,
	restarting:  restarting.Load,
	after:       func(d time.Duration, f func()) { time.AfterFunc(d, f) },
	wake:        closeguard.WakeApp,
}

type processEnd struct {
	once  sync.Once
	began atomic.Bool

	restartExit int

	exit        func(code int)
	fatal       func(err error)
	relaunch    func() error
	stopProfile func()
	restarting  func() bool
	after       func(d time.Duration, f func())
	wake        func()

	closed atomic.Bool
}

func (p *processEnd) end(err error) {
	p.once.Do(func() {
		p.began.Store(true)
		if err != nil {
			p.fatal(err)
			return
		}
		if p.restarting() {
			if p.restartExit != 0 && updatedExecutable == "" {
				p.exit(p.restartExit)
				return
			}
			if err := p.relaunch(); err != nil {
				p.fatal(fmt.Errorf("restarting: %w", err))
				return
			}
		}
		p.stopProfile()
		p.exit(0)
	})
}

func (p *processEnd) bound(err error, release func()) {
	p.after(quitCloseWait, func() {
		if p.began.Load() || p.closed.Load() {
			return
		}
		log.Printf("the window's close didn't come %v after the quit's work; bento ends without it", quitCloseWait)
		if !p.restarting() {
			release()
		}
		p.end(err)
	})
}

func (p *processEnd) quitBound(done func() bool, held func(), release func()) {
	p.after(app.QuitBound, func() {
		if p.began.Load() || done() {
			return
		}
		held()
		if !p.restarting() {
			release()
		}
		p.end(nil)
	})
}

func (p *processEnd) windowClosed() { p.closed.Store(true) }

func (p *processEnd) wakeClose() {
	var waited time.Duration
	var next func()
	next = func() {
		if p.closed.Load() || p.began.Load() || waited >= quitCloseWait {
			return
		}
		p.wake()
		waited += quitWakeEvery
		p.after(quitWakeEvery, next)
	}
	next()
}
