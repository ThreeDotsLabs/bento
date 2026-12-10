package app

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const moveWatchEvery = 2 * time.Second

const moveWatchRead = 5 * time.Second

func (a *App) watchMoveConversation(ev core.MoveConvWatchAsked) {
	answer := func(w core.MoveConvWatched) {
		w.PaneID, w.Move = ev.PaneID, ev.Move
		a.apply(a.now(), w)
	}
	at, ok := a.convAtOf(ev.PaneID)
	if !ok {
		a.logWaitingMove(ev.PaneID, "its conversation there can't be read: asked")
		answer(core.MoveConvWatched{Unread: true})
		return
	}
	a.background(func() {
		w := a.watchConversation(at)
		a.post(func() {
			switch {
			case w.Down != "":
				a.logWaitingMove(ev.PaneID, "its place stopped answering while bento watched its conversation: "+w.Down)
			case w.Unread:
				a.logWaitingMove(ev.PaneID, "its conversation there can't be read: asked")
			case w.Written:
				a.logWaitingMove(ev.PaneID, "its conversation there was written to in the watch: asked")
			}
			answer(w)
		})
	})
}

func (a *App) watchConversation(c convAt) core.MoveConvWatched {
	read := func() (int64, error) {
		ctx, cancel := context.WithTimeout(context.Background(), moveWatchRead)
		defer cancel()
		size, found, err := a.convSizeFound(ctx, c)
		if err == nil && !found {
			err = fs.ErrNotExist
		}
		return size, err
	}
	said := func(err error) core.MoveConvWatched {
		if fileErr(err) {
			log.Printf("move: reading a conversation to watch it: %v", err)
			return core.MoveConvWatched{Unread: true}
		}
		return core.MoveConvWatched{Down: "no answer while bento watched its conversation there (" + err.Error() + ")"}
	}
	first, err := read()
	if err != nil {
		return said(err)
	}
	end := time.Now().Add(core.MoveWatchFor)
	for {
		left := time.Until(end)
		if left <= 0 {
			return core.MoveConvWatched{}
		}
		time.Sleep(min(moveWatchEvery, left))
		size, err := read()
		if err != nil {
			return said(err)
		}
		if size != first {
			return core.MoveConvWatched{Written: true}
		}
	}
}

func fileErr(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, fs.ErrInvalid)
}

func (a *App) logMoveOnConversationsWord(ev core.MoveOnConversationsWord) {
	a.logWaitingMove(ev.PaneID, "moved on its conversation's word: "+ev.Place+" listed nothing and its conversation there wasn't written to in 10 s")
}
