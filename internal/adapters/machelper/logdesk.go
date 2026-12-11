package machelper

import (
	"log"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/helper"
)

func LogDesk(lg *log.Logger) helper.Desk { return logDesk{lg: lg} }

type logDesk struct{ lg *log.Logger }

func (d logDesk) ShowMark(m helper.Mark) {
	rows := make([]string, 0, len(m.Rows)+1)
	for _, r := range m.Rows {
		if r.Open != nil {
			rows = append(rows, r.Text+" ›")
			continue
		}
		rows = append(rows, r.Text)
	}
	if m.StopAgents == nil {
		rows = append(rows, "no Stop All Agents")
	}
	d.lg.Printf("desk: the mark: %s", strings.Join(rows, " | "))
}

func (d logDesk) HideMark() { d.lg.Printf("desk: no mark") }

func (d logDesk) Notify(n helper.Note) error {
	d.lg.Printf("desk: a notification: %s", n.Title)
	return nil
}

func (d logDesk) Seen() bool { return true }

func (d logDesk) OpenBento() { d.lg.Printf("desk: open bento") }
