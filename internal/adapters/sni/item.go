package sni

import (
	"fmt"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	itemPath  = "/StatusNotifierItem"
	itemIface = "org.kde.StatusNotifierItem"

	statusActive  = "Active"
	statusPassive = "Passive"
)

type pixmap struct {
	W, H int32
	Data []byte
}

type toolTip struct {
	IconName    string
	IconData    []pixmap
	Title       string
	Description string
}

func pixmaps(in []Pixmap) ([]pixmap, error) {
	out := make([]pixmap, 0, len(in))
	for _, p := range in {
		if p.W <= 0 || p.H <= 0 || len(p.ARGB) != p.W*p.H*4 {
			return nil, fmt.Errorf("sni: a %dx%d icon needs %d bytes of ARGB, has %d", p.W, p.H, p.W*p.H*4, len(p.ARGB))
		}
		out = append(out, pixmap{int32(p.W), int32(p.H), p.ARGB})
	}
	return out, nil
}

type itemObj struct{}

func (itemObj) Activate(x, y int32) *dbus.Error          { return nil }
func (itemObj) SecondaryActivate(x, y int32) *dbus.Error { return nil }
func (itemObj) ContextMenu(x, y int32) *dbus.Error       { return nil }
func (itemObj) Scroll(delta int32, orientation string) *dbus.Error {
	return nil
}

func itemSignals() []introspect.Signal {
	none := []introspect.Signal{
		{Name: "NewTitle"}, {Name: "NewIcon"}, {Name: "NewAttentionIcon"},
		{Name: "NewOverlayIcon"}, {Name: "NewToolTip"},
	}
	return append(none, introspect.Signal{
		Name: "NewStatus",
		Args: []introspect.Arg{{Name: "status", Type: "s"}},
	})
}

func (t *Tray) itemPropMap(icon []pixmap) prop.Map {
	ro := func(v interface{}) *prop.Prop { return &prop.Prop{Value: v, Emit: prop.EmitFalse} }
	return prop.Map{itemIface: {
		"Category":            ro("ApplicationStatus"),
		"Id":                  ro(t.opts.ID),
		"Title":               ro(t.opts.Title),
		"Status":              ro(statusPassive),
		"WindowId":            ro(uint32(0)),
		"IconThemePath":       ro(""),
		"IconName":            ro(""),
		"IconPixmap":          ro(icon),
		"OverlayIconName":     ro(""),
		"OverlayIconPixmap":   ro([]pixmap{}),
		"AttentionIconName":   ro(""),
		"AttentionIconPixmap": ro([]pixmap{}),
		"AttentionMovieName":  ro(""),
		"ToolTip":             ro(toolTip{IconData: []pixmap{}, Title: t.opts.Title}),
		"ItemIsMenu":          ro(true),
		"Menu":                ro(dbus.ObjectPath(menuPath)),
	}}
}

func menuProps() prop.Map {
	ro := func(v interface{}) *prop.Prop { return &prop.Prop{Value: v, Emit: prop.EmitFalse} }
	return prop.Map{menuIface: {
		"Version":       ro(uint32(3)),
		"TextDirection": ro("ltr"),
		"Status":        ro("normal"),
		"IconThemePath": ro([]string{}),
	}}
}

func (t *Tray) export(icon []pixmap) error {
	var err error
	if t.itemProps, err = prop.Export(t.conn, itemPath, t.itemPropMap(icon)); err != nil {
		return err
	}
	if err := t.conn.Export(itemObj{}, itemPath, itemIface); err != nil {
		return err
	}
	if err := t.introspectable(itemPath, itemIface, itemObj{}, t.itemProps, itemSignals()); err != nil {
		return err
	}
	menuProps, err := prop.Export(t.conn, menuPath, menuProps())
	if err != nil {
		return err
	}
	menu := &menuObj{t}
	if err := t.conn.Export(menu, menuPath, menuIface); err != nil {
		return err
	}
	return t.introspectable(menuPath, menuIface, menu, menuProps, menuSignals())
}

func (t *Tray) introspectable(path dbus.ObjectPath, iface string, obj interface{}, props *prop.Properties, signals []introspect.Signal) error {
	node := &introspect.Node{
		Name: string(path),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name:       iface,
				Methods:    introspect.Methods(obj),
				Properties: props.Introspection(iface),
				Signals:    signals,
			},
		},
	}
	return t.conn.Export(introspect.NewIntrospectable(node), path, "org.freedesktop.DBus.Introspectable")
}

func (t *Tray) unexport() {
	for _, p := range []struct {
		path  dbus.ObjectPath
		iface string
	}{{itemPath, itemIface}, {menuPath, menuIface}} {
		_ = t.conn.Export(nil, p.path, p.iface)
		_ = t.conn.Export(nil, p.path, "org.freedesktop.DBus.Properties")
		_ = t.conn.Export(nil, p.path, "org.freedesktop.DBus.Introspectable")
	}
}

func (t *Tray) setStatus(s string) bool {
	if t.itemProps.GetMust(itemIface, "Status") == s {
		return false
	}
	t.itemProps.SetMust(itemIface, "Status", s)
	return true
}

func (t *Tray) announceStatus(s string) {
	_ = t.conn.Emit(itemPath, itemIface+".NewStatus", s)
}
