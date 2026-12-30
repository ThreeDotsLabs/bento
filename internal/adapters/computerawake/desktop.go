package computerawake

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
)

const (
	Who = "Bento"
	Why = "Agents are working"
)

const callWait = 3 * time.Second

const settle = 15 * time.Second

const (
	login1     = "org.freedesktop.login1"
	login1Path = "/org/freedesktop/login1"

	kdeName = "org.kde.Solid.PowerManagement.PolicyAgent"
	kdePath = "/org/kde/Solid/PowerManagement/PolicyAgent"
	gnome   = "org.gnome.SessionManager"
	gnomeAt = "/org/gnome/SessionManager"
	fdoPM   = "org.freedesktop.PowerManagement"
	fdoPMAt = "/org/freedesktop/PowerManagement/Inhibit"
	fdoPMI  = "org.freedesktop.PowerManagement.Inhibit"
)

type manager struct {
	name, path string
	inhibit    func(d *desktop, display bool) (cookie uint32, err error)
	undo       string
}

var managers = []manager{
	{kdeName, kdePath, func(d *desktop, display bool) (cookie uint32, err error) {
		what := uint32(1)
		if display {
			what |= 4
		}
		return cookie, d.session.call(kdeName, kdePath, kdeName+".AddInhibition", what, Who, Why).Store(&cookie)
	}, kdeName + ".ReleaseInhibition"},
	{gnome, gnomeAt, func(d *desktop, display bool) (cookie uint32, err error) {
		flags := uint32(4)
		if display {
			flags |= 8
		}
		return cookie, d.session.call(gnome, gnomeAt, gnome+".Inhibit", Who, uint32(0), Why, flags).Store(&cookie)
	}, gnome + ".Uninhibit"},
	{fdoPM, fdoPMAt, func(d *desktop, _ bool) (cookie uint32, err error) {
		return cookie, d.session.call(fdoPM, fdoPMAt, fdoPMI+".Inhibit", Who, Why).Store(&cookie)
	}, fdoPMI + ".UnInhibit"},
}

type taken struct {
	m       manager
	owner   string
	cookie  uint32
	display bool
	at      time.Time
}

type desktop struct {
	getenv          func(string) string
	system, session bus
	asked           *taken
	locks           map[string]*os.File
}

func newDesktop(getenv func(string) string) *desktop {
	return &desktop{
		getenv:  getenv,
		system:  bus{connect: func() (*dbus.Conn, error) { return dbus.ConnectSystemBus() }},
		session: bus{connect: sessionBus},
		locks:   map[string]*os.File{},
	}
}

func sessionBus() (*dbus.Conn, error) {
	conn, err := dbus.SessionBusPrivateNoAutoStartup()
	if err != nil {
		return nil, err
	}
	if err = conn.Auth(nil); err == nil {
		err = conn.Hello()
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func (d *desktop) close() {
	for _, f := range d.locks {
		_ = f.Close()
	}
	d.system.close()
	d.session.close()
}

func (d *desktop) is(names ...string) bool {
	for _, n := range strings.Split(strings.ToLower(d.getenv("XDG_CURRENT_DESKTOP")), ":") {
		if slices.Contains(names, n) {
			return true
		}
	}
	return false
}

func (d *desktop) hold(ask computerawake.Ask) (got computerawake.Answer) {
	var why []string
	say := func(err error) {
		if err != nil {
			why = append(why, err.Error())
		}
	}
	m, owner := d.manager()
	kde := m != nil && m.name == kdeName
	var sleep, idle error
	if kde {
		d.unlock("sleep")
		d.unlock("idle")
	} else {
		sleep = d.lock("sleep", "block-weak", "block")
		idle = errors.New("not asked")
		if ask.Display {
			idle = d.lock("idle", "block")
			say(idle)
		} else {
			d.unlock("idle")
		}
	}
	displayTaken := idle == nil
	switch {
	case m != nil:
		err := d.ask(*m, owner, ask.Display)
		say(err)
		got.Idle = gotOf(err)
		if kde && err == nil && d.blocked() {
			got.Idle = computerawake.Blocked
		}
		if m.name != fdoPM {
			displayTaken = got.Idle == computerawake.Held
		}
	case d.is("sway", "hyprland", "river", "niri", "labwc", "wlroots"):
		d.undo()
		got.Idle = computerawake.Refused
		if ask.Display && displayTaken {
			got.Idle = computerawake.Held
		}
	default:
		d.undo()
		say(sleep)
		got.Idle = gotOf(sleep)
	}
	if ask.Display {
		got.Display = computerawake.Refused
		if displayTaken {
			got.Display = computerawake.Held
		}
	}
	switch {
	case !ask.Lid:
		d.unlock("handle-lid-switch")
	case kde || !d.is("gnome") && d.lidTaken():
		d.unlock("handle-lid-switch")
		got.Lid = computerawake.Refused
	default:
		err := d.lock("handle-lid-switch", "block")
		say(err)
		got.Lid = gotOf(err)
	}
	got.Why = strings.Join(why, "; ")
	return got
}

func gotOf(err error) computerawake.Got {
	if err != nil {
		return computerawake.Refused
	}
	return computerawake.Held
}

func (d *desktop) manager() (*manager, string) {
	for i := range managers {
		if owner := d.session.owner(managers[i].name); owner != "" {
			return &managers[i], owner
		}
	}
	return nil, ""
}

func (d *desktop) ask(m manager, owner string, display bool) error {
	was := d.asked
	if was != nil && was.owner == owner && was.display == display {
		return nil
	}
	cookie, err := m.inhibit(d, display)
	if err != nil {
		return err
	}
	d.undo()
	d.asked = &taken{m: m, owner: owner, cookie: cookie, display: display, at: time.Now()}
	return nil
}

func (d *desktop) undo() {
	if d.asked == nil {
		return
	}
	_ = d.session.call(d.asked.m.name, d.asked.m.path, d.asked.m.undo, d.asked.cookie).Err
	d.asked = nil
}

func (d *desktop) blocked() bool {
	var v dbus.Variant
	err := d.session.call(kdeName, kdePath, "org.freedesktop.DBus.Properties.Get", kdeName, "RequestedInhibitions").Store(&v)
	if rows, ok := v.Value().([][]any); err == nil && ok {
		for _, r := range rows {
			if len(r) == 5 && r[1] == Who && r[2] == Why {
				flags, _ := r[4].(uint32)
				return flags&2 == 0
			}
		}
		return false
	}
	if time.Since(d.asked.at) < settle {
		return false
	}
	c := d.session.call(kdeName, kdePath, kdeName+".ListInhibitions")
	if c.Err != nil || len(c.Body) != 1 {
		return false
	}
	switch rows := c.Body[0].(type) {
	case [][]any:
		return !slices.ContainsFunc(rows, func(r []any) bool { return len(r) == 2 && r[0] == Who && r[1] == Why })
	case [][]string:
		return !slices.ContainsFunc(rows, func(r []string) bool { return len(r) == 2 && r[0] == Who && r[1] == Why })
	}
	return false
}

func (d *desktop) lidTaken() bool {
	var rows [][]any
	if d.system.call(login1, login1Path, login1+".Manager.ListInhibitors").Store(&rows) != nil {
		return false
	}
	for _, r := range rows {
		if len(r) != 6 || r[3] != "block" || r[5] == uint32(os.Getpid()) {
			continue
		}
		if what, _ := r[0].(string); slices.Contains(strings.Split(what, ":"), "handle-lid-switch") {
			return true
		}
	}
	return false
}

func (d *desktop) lock(what string, modes ...string) (err error) {
	if d.locks[what] != nil {
		return nil
	}
	for _, mode := range modes {
		var fd dbus.UnixFD
		if err = d.system.call(login1, login1Path, login1+".Manager.Inhibit", what, Who, Why, mode).Store(&fd); err == nil {
			d.locks[what] = os.NewFile(uintptr(fd), what)
			return nil
		}
		var said dbus.Error
		if !errors.As(err, &said) || said.Name != "org.freedesktop.DBus.Error.InvalidArgs" {
			return err
		}
	}
	return err
}

func (d *desktop) unlock(what string) {
	if f := d.locks[what]; f != nil {
		_ = f.Close()
		delete(d.locks, what)
	}
}

type bus struct {
	connect func() (*dbus.Conn, error)
	conn    *dbus.Conn
}

func (b *bus) call(dest, path, method string, args ...any) *dbus.Call {
	if b.conn != nil && !b.conn.Connected() {
		b.close()
	}
	if b.conn == nil {
		conn, err := b.connect()
		if err != nil {
			return &dbus.Call{Err: err}
		}
		b.conn = conn
	}
	ctx, cancel := context.WithTimeout(context.Background(), callWait)
	defer cancel()
	return b.conn.Object(dest, dbus.ObjectPath(path)).CallWithContext(ctx, method, 0, args...)
}

func (b *bus) owner(name string) (owner string) {
	_ = b.call("org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus.GetNameOwner", name).Store(&owner)
	return owner
}

func (b *bus) close() {
	if b.conn != nil {
		_ = b.conn.Close()
		b.conn = nil
	}
}
