package app

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/usagerec"
)

type usageRecording struct {
	loading, loaded bool
	waiting         []usagerec.Row
	writing         bool
	writes          sync.WaitGroup
}

const usageRecordBacklog = 5000

func (a *App) loadUsageRecord() {
	rec, u := a.UsageRecord, &a.usageRec
	if rec == nil || u.loading || u.loaded {
		return
	}
	u.loading = true
	a.background(func() {
		got, err := rec.Load()
		a.post(func() {
			u.loading, u.loaded = false, true
			load := core.LoadUsageRecord{Rows: got.Rows, Skipped: got.Skipped, Path: rec.Path()}
			if err != nil {
				load.Err = err.Error()
			}
			a.apply(a.now(), load)
			a.writeUsageRecord()
		})
	})
}

func (a *App) handleUsageRecord(e core.Event) {
	ev, ok := e.(core.UsageRecorded)
	if !ok || a.UsageRecord == nil {
		return
	}
	a.usageRec.waiting = append(a.usageRec.waiting, ev.Rows...)
	a.loadUsageRecord()
	a.writeUsageRecord()
}

func (a *App) writeUsageRecord() {
	rec, u := a.UsageRecord, &a.usageRec
	if rec == nil || !u.loaded || u.writing || len(u.waiting) == 0 {
		return
	}
	rows := u.waiting
	u.waiting, u.writing = nil, true
	u.writes.Add(1)
	a.background(func() {
		err := rec.Append(rows)
		u.writes.Done()
		a.post(func() {
			u.writing = false
			if err != nil {
				u.waiting = append(rows, u.waiting...)
				if over := len(u.waiting) - usageRecordBacklog; over > 0 {
					u.waiting = u.waiting[over:]
				}
				a.apply(a.now(), core.UsageRecordFailed{Path: rec.Path(), Why: err.Error()})
				return
			}
			a.apply(a.now(), core.UsageRecordWorks{})
			a.writeUsageRecord()
		})
	})
}

func (a *App) closeUsageRecord() {
	rec, u := a.UsageRecord, &a.usageRec
	if rec == nil {
		return
	}
	u.writes.Wait()
	if len(u.waiting) == 0 {
		return
	}
	if rec.Append(u.waiting) == nil {
		u.waiting = nil
	}
}
