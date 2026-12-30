package main

import (
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/app"
)

type openHanded struct {
	folder string
	answer chan app.OpenAnswer
	ended  atomic.Bool
}

func (o *openHanded) take() bool { return o.ended.CompareAndSwap(false, true) }

const (
	openTakeWait = 25 * time.Second
	openAddWait  = 45 * time.Second
)

var openNotTaken = app.OpenAnswer{Line: "bento didn't answer in time. Check its window.", Code: 1}

func handOver(opens chan<- *openHanded, folder string, wake func()) (app.OpenAnswer, bool) {
	o := &openHanded{folder: folder, answer: make(chan app.OpenAnswer, 1)}
	late := time.NewTimer(openTakeWait)
	defer late.Stop()
	select {
	case opens <- o:
	case <-late.C:
		return openNotTaken, false
	}
	wake()
	select {
	case a := <-o.answer:
		return a, true
	case <-late.C:
	}
	if o.take() {
		return openNotTaken, false
	}
	late.Reset(openAddWait)
	select {
	case a := <-o.answer:
		return a, true
	case <-late.C:
		return openNotTaken, false
	}
}
