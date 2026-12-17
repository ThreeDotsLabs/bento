package sni

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/prop"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const (
	watcherName  = "org.kde.StatusNotifierWatcher"
	watcherPath  = "/StatusNotifierWatcher"
	watcherIface = "org.kde.StatusNotifierWatcher"

	callTimeout = 5 * time.Second

	retries = 5
)

var retryEvery = time.Second

type Pixmap struct {
	W, H int
	ARGB []byte
}

type Item struct {
	Label     string
	Disabled  bool
	Separator bool
	Children  []Item
	Click     func()
}

type Options struct {
	ID          string
	Title       string
	Icon        []Pixmap
	HostChanged func(seen bool)
}

type Tray struct {
	conn *dbus.Conn
	opts Options

	ctx    context.Context
	cancel context.CancelFunc
	sig    chan *dbus.Signal
	wake   chan struct{}
	wg     sync.WaitGroup
	once   sync.Once

	opMu           sync.Mutex
	itemProps      *prop.Properties
	shown          bool
	closed         bool
	name           string
	registeredWith string
	attempts       int

	mu       sync.Mutex
	owner    string
	seen     bool
	revision uint32
	nextID   int32
	root     *node
	byID     map[int32]*node
}

var matches = [][]dbus.MatchOption{
	{
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, watcherName),
	},
	{
		dbus.WithMatchInterface(watcherIface),
		dbus.WithMatchMember("StatusNotifierHostRegistered"),
	},
	{
		dbus.WithMatchInterface(watcherIface),
		dbus.WithMatchMember("StatusNotifierHostUnregistered"),
	},
}

func Start(conn *dbus.Conn, o Options) (*Tray, error) {
	icon, err := pixmaps(o.Icon)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	t := &Tray{
		conn:   conn,
		opts:   o,
		ctx:    ctx,
		cancel: cancel,
		sig:    make(chan *dbus.Signal, 32),
		wake:   make(chan struct{}, 1),
		root:   &node{},
	}
	t.byID = map[int32]*node{0: t.root}
	if err := t.export(icon); err != nil {
		t.unexport()
		cancel()
		return nil, fmt.Errorf("sni: export the item: %w", err)
	}
	conn.Signal(t.sig)
	for i, m := range matches {
		if err := conn.AddMatchSignal(m...); err != nil {
			t.removeMatches(i)
			conn.RemoveSignal(t.sig)
			t.unexport()
			cancel()
			return nil, fmt.Errorf("sni: watch for the watcher: %w", err)
		}
	}
	owner := t.ownerNow()
	t.mu.Lock()
	t.owner = owner
	t.mu.Unlock()
	initial := t.readSeen()
	t.mu.Lock()
	t.seen = initial
	t.mu.Unlock()

	t.wg.Add(1)
	crash.Go("the tray item", func() { t.run(initial) })
	return t, nil
}

func (t *Tray) Show(items []Item) {
	t.opMu.Lock()
	defer t.opMu.Unlock()
	if t.closed {
		return
	}
	rev := t.setLayout(items)
	t.shown = true
	changed := t.setStatus(statusActive)
	t.reconcile()
	if changed {
		t.announceStatus(statusActive)
	}
	_ = t.conn.Emit(menuPath, menuIface+".LayoutUpdated", rev, int32(0))
}

func (t *Tray) Hide() {
	t.opMu.Lock()
	defer t.opMu.Unlock()
	if t.closed {
		return
	}
	t.shown = false
	if t.setStatus(statusPassive) {
		t.announceStatus(statusPassive)
	}
	t.reconcile()
}

func (t *Tray) Seen() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.seen
}

func (t *Tray) Close() {
	t.once.Do(func() {
		t.cancel()
		t.wg.Wait()

		t.opMu.Lock()
		t.closed = true
		t.shown = false
		t.reconcile()
		t.unexport()
		t.opMu.Unlock()

		t.removeMatches(len(matches))
		t.conn.RemoveSignal(t.sig)
	})
}

func (t *Tray) removeMatches(n int) {
	for _, m := range matches[:n] {
		_ = t.conn.RemoveMatchSignal(m...)
	}
}

func (t *Tray) reconcile() {
	if !t.shown {
		t.registeredWith = ""
		t.attempts = 0
		if t.name != "" {
			_, _ = t.conn.ReleaseName(t.name)
			t.name = ""
		}
		return
	}
	if t.name == "" && !t.requestName() {
		return
	}
	t.mu.Lock()
	owner := t.owner
	t.mu.Unlock()
	if owner == "" || t.registeredWith == owner {
		return
	}
	ctx, cancel := context.WithTimeout(t.ctx, callTimeout)
	defer cancel()
	err := t.conn.Object(owner, watcherPath).CallWithContext(ctx,
		watcherIface+".RegisterStatusNotifierItem", 0, t.name).Err
	if err == nil {
		t.registeredWith = owner
		t.attempts = 0
		return
	}
	if t.attempts < retries {
		t.attempts++
		select {
		case t.wake <- struct{}{}:
		default:
		}
	}
}

func (t *Tray) requestName() bool {
	for n := 1; n <= 8; n++ {
		name := fmt.Sprintf("org.kde.StatusNotifierItem-%d-%d", os.Getpid(), n)
		reply, err := t.conn.RequestName(name, dbus.NameFlagDoNotQueue)
		if err != nil {
			return false
		}
		switch reply {
		case dbus.RequestNameReplyPrimaryOwner, dbus.RequestNameReplyAlreadyOwner:
			t.name = name
			return true
		}
	}
	return false
}

func (t *Tray) ownerNow() string {
	ctx, cancel := context.WithTimeout(t.ctx, callTimeout)
	defer cancel()
	var owner string
	err := t.conn.BusObject().CallWithContext(ctx,
		"org.freedesktop.DBus.GetNameOwner", 0, watcherName).Store(&owner)
	if err != nil {
		return ""
	}
	return owner
}

func (t *Tray) readSeen() bool {
	t.mu.Lock()
	owner := t.owner
	t.mu.Unlock()
	if owner == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(t.ctx, callTimeout)
	defer cancel()
	var v dbus.Variant
	err := t.conn.Object(owner, watcherPath).CallWithContext(ctx,
		"org.freedesktop.DBus.Properties.Get", 0, watcherIface, "IsStatusNotifierHostRegistered").Store(&v)
	if err != nil {
		return false
	}
	b, _ := v.Value().(bool)
	return b
}

func (t *Tray) refreshSeen() {
	now := t.readSeen()
	t.mu.Lock()
	changed := now != t.seen
	t.seen = now
	t.mu.Unlock()
	if changed {
		t.hostChanged(now)
	}
}

func (t *Tray) hostChanged(seen bool) {
	if t.opts.HostChanged != nil {
		t.opts.HostChanged(seen)
	}
}

func (t *Tray) run(initial bool) {
	defer t.wg.Done()
	if initial {
		t.hostChanged(true)
	}
	var retry <-chan time.Time
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-t.ctx.Done():
			return
		case s, ok := <-t.sig:
			if !ok {
				return
			}
			t.signal(s)
		case <-t.wake:
			if retry == nil {
				timer.Reset(retryEvery)
				retry = timer.C
			}
		case <-retry:
			retry = nil
			t.opMu.Lock()
			t.reconcile()
			t.opMu.Unlock()
		}
	}
}

func (t *Tray) signal(s *dbus.Signal) {
	switch s.Name {
	case "org.freedesktop.DBus.NameOwnerChanged":
		if len(s.Body) != 3 {
			return
		}
		name, _ := s.Body[0].(string)
		owner, _ := s.Body[2].(string)
		if name != watcherName {
			return
		}
		t.mu.Lock()
		t.owner = owner
		t.mu.Unlock()
		t.refreshSeen()
		t.opMu.Lock()
		t.attempts = 0
		t.reconcile()
		t.opMu.Unlock()
	case watcherIface + ".StatusNotifierHostRegistered",
		watcherIface + ".StatusNotifierHostUnregistered":
		t.refreshSeen()
	}
}
