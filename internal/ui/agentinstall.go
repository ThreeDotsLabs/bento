package ui

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type installsSeen struct {
	running          map[string]bool
	drawn, drawnPrev map[string]bool
	looked           time.Time
}

const anInstalledEvery = 5 * time.Second

const agentInstallInfoFor = 8 * time.Second

func (u *UI) NoteAgentInstallDrawn(word string) {
	if u.installs.drawn == nil {
		u.installs.drawn = map[string]bool{}
	}
	u.installs.drawn[word] = true
	u.lookForAnInstalled()
}

func (u *UI) lookForAnInstalled() {
	if _, busy := u.state.AgentInstallRunning(); busy || !u.noAgentProgram() {
		return
	}
	s := &u.installs
	if s.looked.IsZero() {
		s.looked = u.now
	}
	if u.now.Sub(s.looked) >= anInstalledEvery {
		s.looked = u.now
		u.agentSrc.LookForInstalledAgent()
	}
	u.WakeAt(s.looked.Add(anInstalledEvery))
}

func (u *UI) reportEndedInstalls() {
	s := &u.installs
	s.drawnPrev, s.drawn = s.drawn, s.drawnPrev
	clear(s.drawn)
	for _, in := range u.state.AgentInstalls {
		if in.Running {
			if s.running == nil {
				s.running = map[string]bool{}
			}
			s.running[in.Word] = true
			continue
		}
		if !s.running[in.Word] {
			continue
		}
		delete(s.running, in.Word)
		if s.drawnPrev[in.Word] {
			continue
		}
		u.sink.Push(core.AddNotice{Notice: u.agentInstallNotice(in)})
	}
}

func (u *UI) agentInstallNotice(in core.AgentInstall) core.Notice {
	name := u.state.AgentWordName(in.Word)
	switch in.End {
	case core.AgentInstalled:
		fd, _ := u.state.FoundAgentOf(in.Word)
		title := name + " installed"
		if v := strings.TrimSpace(versionNumber(fd.Version)); v != "" {
			title = name + " " + v + " installed"
		}
		return core.Notice{Kind: agentInstallNoticeKind, Info: true, Title: title,
			Body:  "In " + uiview.TildeUI(u.Home(), filepath.Dir(fd.Path)) + ". New spaces can run it now.",
			Until: u.now.Add(agentInstallInfoFor)}
	case core.AgentInstallNotFound:
		return core.Notice{Kind: agentInstallNoticeKind, Title: name + " installed, but bento doesn't find it", Body: in.Why}
	}
	return core.Notice{Kind: agentInstallNoticeKind, Title: "Couldn't install " + name, Body: in.Why}
}

const agentInstallNoticeKind = "agent-install"
