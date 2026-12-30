//go:build darwin

package main

//#cgo CFLAGS: -fobjc-arc
//#cgo LDFLAGS: -framework AppKit
//#include <stdlib.h>
//void helperRunApp(void);
//void helperShowMark(char *head, char *lines, char *opens, char *open, char *stopAgents, char *stopAll);
//void helperHideMark(void);
//int helperConfirm(char *title, char *message, char *confirm);
import "C"

import (
	"errors"
	"log"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

type macDesk struct {
	ui             chan struct{}
	uiOnce         sync.Once
	exe, statePath string
	lg             *log.Logger
	dock           dockWatch

	mu      sync.Mutex
	mark    helper.Mark
	toaster notify.Toaster
	notes   map[string]helper.Note
	next    int
}

var theDesk *macDesk

func newHelperDesk(exe, statePath string, lg *log.Logger) (helper.Desk, <-chan struct{}) {
	theDesk = &macDesk{ui: make(chan struct{}), exe: exe, statePath: statePath, lg: lg, notes: map[string]helper.Note{}}
	return theDesk, theDesk.ui
}

func (d *macDesk) needUI() { d.uiOnce.Do(func() { close(d.ui) }) }

func runUI() { C.helperRunApp() }

func (d *macDesk) ShowMark(m helper.Mark) {
	d.mu.Lock()
	d.mark = m
	d.mu.Unlock()
	d.needUI()
	opens := make([]byte, len(m.Rows))
	rows := make([]string, len(m.Rows))
	for i, r := range m.Rows {
		rows[i] = r.Text
		opens[i] = '0'
		if r.Open != nil {
			opens[i] = '1'
		}
	}
	stopAgents := ""
	if m.StopAgents != nil {
		stopAgents = m.StopAgents.Name + "…"
	}
	C.helperShowMark(C.CString(m.Head), C.CString(strings.Join(rows, "\n")), C.CString(string(opens)), C.CString(helper.MarkOpen), C.CString(stopAgents), C.CString(m.StopAll.Name+"…"))
}

func (d *macDesk) HideMark() { C.helperHideMark() }

func (d *macDesk) Notify(n helper.Note) error {
	d.mu.Lock()
	if d.toaster == nil {
		var fallback notify.Toaster = nopToaster{}
		if native, ok := notify.NewNativeToaster(macFiles, fallback, d.clicked, nil); ok {
			waitForPermission(native)
			d.toaster = native
		} else {
			d.toaster = fallback
		}
	}
	if _, none := d.toaster.(nopToaster); none {
		d.mu.Unlock()
		return helper.ErrNoService
	}
	if !n.Replace || d.next == 0 {
		d.next++
	}
	id := "helper-" + strconv.Itoa(d.next)
	d.notes[id] = n
	toaster := d.toaster
	d.mu.Unlock()
	err := toaster.Toast(notify.Toast{ID: id, Title: n.Title, Subtitle: n.Subtitle, Body: n.Body})
	if errors.Is(err, notify.ErrNotAsked) {
		return helper.ErrNoService
	}
	return err
}

func (d *macDesk) Seen() bool { return true }

func (d *macDesk) clicked(id string) {
	d.mu.Lock()
	n, ok := d.notes[id]
	d.mu.Unlock()
	if ok && n.Click != nil {
		n.Click()
	}
}

func (d *macDesk) confirm(a helper.Alert) bool {
	d.needUI()
	return C.helperConfirm(C.CString(a.Title), C.CString(a.Message), C.CString(a.Confirm)) == 1
}

func (d *macDesk) OpenBento() {
	prog, args := openBentoCommand(d.exe, d.statePath)
	cmd := exec.Command(prog, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

//export bentoHelperReopen
func bentoHelperReopen() {
	defer crash.Recover("opening bento from its helper")
	if d := theDesk; d != nil {
		crash.Go("opening bento from its helper", d.OpenBento)
	}
}

//export bentoHelperPolicy
func bentoHelperPolicy(moment, was, asked, took C.int) {
	defer crash.Recover("the helper's Dock icon")
	d := theDesk
	if d == nil || d.lg == nil {
		return
	}
	if s := d.dock.line(int(moment), int(was), asked != 0, took != 0, time.Now()); s != "" {
		d.lg.Print(s)
	}
}

//export bentoHelperMenu
func bentoHelperMenu(item C.int) {
	defer crash.Recover("a click in the helper's mark")
	d := theDesk
	if d == nil {
		return
	}
	d.mu.Lock()
	m := d.mark
	d.mu.Unlock()
	stop := func(s helper.MarkStop) {
		if s.Do == nil {
			return
		}
		crash.Go("stopping from the helper's mark", func() {
			if d.confirm(s.Alert) {
				s.Do()
			}
		})
	}
	switch row := int(item) - 3; {
	case item == 0 && m.Open != nil:
		crash.Go("opening bento from its helper's mark", m.Open)
	case item == 1 && m.StopAgents != nil:
		stop(*m.StopAgents)
	case item == 2:
		stop(m.StopAll)
	case row >= 0 && row < len(m.Rows) && m.Rows[row].Open != nil:
		crash.Go("opening bento on an agent from its helper's mark", m.Rows[row].Open)
	}
}

type nopToaster struct{}

func (nopToaster) Toast(notify.Toast) error { return nil }

func waitForPermission(a notify.Asker) {
	for range 50 {
		if a.Permission() != notify.PermissionPending {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

var _ helper.Desk = (*macDesk)(nil)
