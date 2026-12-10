package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const keptSettle = time.Second

func (a *App) keptCmdSettled(now time.Time, id core.ID, s *session) {
	kept := s.keptCmd
	if kept == nil || now.Sub(s.started) < keptSettle {
		return
	}
	s.keptCmd = nil
	end := s.keptEnd
	s.keptEnd = nil
	if s.cmdOpen {
		s.cmdAt = kept.At
		a.apply(now, core.ShellCommandStarted{PaneID: id, Line: kept.Line, Since: kept.At})
		return
	}
	e := commandEnd{from: fromPolling, line: kept.Line, start: kept.At, whileClosed: true}
	if end != nil {
		e.from, e.hasCode, e.code, e.output, e.dropped = fromMarks, end.HasCode, end.Code, end.Output, end.Dropped
	}
	a.commandEnded(now, id, s, e)
}
