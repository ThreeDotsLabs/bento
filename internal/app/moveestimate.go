package app

import (
	"compress/gzip"
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const moveEstimateFor = 30 * time.Second

type moveEstimate struct {
	remenv.MoveEstimate
	at      time.Time
	reading bool
}

func (a *App) MoveEstimate(pane core.ID) remenv.MoveEstimate {
	st := a.remEnvsState()
	if st.moves == nil {
		st.moves = map[core.ID]*moveEstimate{}
	}
	m := st.moves[pane]
	if m == nil {
		m = &moveEstimate{}
		st.moves[pane] = m
	}
	if m.reading || !m.at.IsZero() && a.now().Sub(m.at) < moveEstimateFor {
		return m.MoveEstimate
	}
	_, wt, p, ok := a.State.Pane(pane)
	if !ok {
		return m.MoveEstimate
	}
	m.reading = true
	dir, conv := expandHome(a.Files, wt.Path), a.macTranscript(p.SessionID)
	a.background(func() {
		var e remenv.MoveEstimate
		cw := &countWriter{w: discard{}}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		if a.realAt(dir).Bundle(ctx, cw, "HEAD", "--not", "--remotes") == nil {
			e.CodeBytes = cw.n
		}
		cancel()
		if conv != "" {
			if b, err := readTranscript(a.Files, conv); err == nil {
				e.ConvBytes = int64(len(b))
				gz := &countWriter{w: discard{}}
				zw, _ := gzip.NewWriterLevel(gz, gzip.BestSpeed)
				_, _ = zw.Write(b)
				_ = zw.Close()
				e.ConvGz = gz.n
			}
		}
		e.Ready = true
		a.post(func() {
			m.MoveEstimate, m.at, m.reading = e, a.now(), false
		})
	})
	return m.MoveEstimate
}

type discard struct{}

func (discard) Write(b []byte) (int, error) { return len(b), nil }
