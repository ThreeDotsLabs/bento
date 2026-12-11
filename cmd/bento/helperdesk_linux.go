//go:build linux

package main

import (
	"bytes"
	"image"
	"image/png"
	"log"
	"os/exec"
	"strconv"
	"sync"
	"syscall"

	"github.com/godbus/dbus/v5"
	"golang.org/x/image/draw"

	"github.com/ThreeDotsLabs/bento/internal/adapters/sni"
	"github.com/ThreeDotsLabs/bento/internal/appicon"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

type linuxDesk struct {
	exe, statePath string
	lg             *log.Logger
	tray           *sni.Tray

	mu      sync.Mutex
	toaster notify.Toaster
	notes   map[string]helper.Note
	next    int
}

func newHelperDesk(exe, statePath string, lg *log.Logger) (helper.Desk, <-chan struct{}) {
	d := &linuxDesk{exe: exe, statePath: statePath, lg: lg, notes: map[string]helper.Note{}}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		lg.Printf("desk: no session bus, no tray mark: %v", err)
		return d, nil
	}
	tray, err := sni.Start(conn, sni.Options{ID: "bento", Title: "Bento", Icon: trayIcon(),
		HostChanged: func(seen bool) { lg.Printf("desk: a tray host shows marks: %v", seen) }})
	if err != nil {
		lg.Printf("desk: no tray mark: %v", err)
		_ = conn.Close()
		return d, nil
	}
	d.tray = tray
	return d, nil
}

func runUI() {}

func (d *linuxDesk) ShowMark(m helper.Mark) {
	if d.tray != nil {
		d.tray.Show(trayItems(m))
	}
}

func (d *linuxDesk) HideMark() {
	if d.tray != nil {
		d.tray.Hide()
	}
}

func trayItems(m helper.Mark) []sni.Item {
	items := []sni.Item{{Label: m.Head, Disabled: true}}
	for _, r := range m.Rows {
		items = append(items, sni.Item{Label: r.Text, Disabled: r.Open == nil, Click: r.Open})
	}
	items = append(items, sni.Item{Separator: true}, sni.Item{Label: helper.MarkOpen, Click: m.Open})
	stop := func(s helper.MarkStop) sni.Item {
		return sni.Item{Label: s.Name, Children: []sni.Item{{Label: s.Step, Click: s.Do}, {Label: s.Note, Disabled: true}}}
	}
	if m.StopAgents != nil {
		items = append(items, stop(*m.StopAgents))
	}
	return append(items, stop(m.StopAll))
}

func (d *linuxDesk) Notify(n helper.Note) error {
	d.mu.Lock()
	if d.toaster == nil {
		if native, ok := notify.NewNativeToaster(macFiles, nil, d.clicked, nil); ok {
			d.toaster = native
		}
	}
	if d.toaster == nil {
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
	return toaster.Toast(notify.Toast{ID: id, Title: n.Title, Subtitle: n.Subtitle, Body: n.Body})
}

func (d *linuxDesk) clicked(id string) {
	d.mu.Lock()
	n, ok := d.notes[id]
	d.mu.Unlock()
	if ok && n.Click != nil {
		n.Click()
	}
}

func (d *linuxDesk) OpenBento() {
	prog, args := openBentoCommand(d.exe, d.statePath)
	cmd := exec.Command(prog, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }()
	}
}

func (d *linuxDesk) Seen() bool { return d.tray != nil && d.tray.Seen() }

func trayIcon() []sni.Pixmap {
	src, err := png.Decode(bytes.NewReader(appicon.PNG()))
	if err != nil {
		return nil
	}
	var out []sni.Pixmap
	for _, size := range []int{22, 32, 48, 64} {
		dst := image.NewNRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		argb := make([]byte, 0, size*size*4)
		for i := 0; i < len(dst.Pix); i += 4 {
			argb = append(argb, dst.Pix[i+3], dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2])
		}
		out = append(out, sni.Pixmap{W: size, H: size, ARGB: argb})
	}
	return out
}

var _ helper.Desk = (*linuxDesk)(nil)
