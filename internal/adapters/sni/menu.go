package sni

import (
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const (
	menuPath  = "/MenuBar"
	menuIface = "com.canonical.dbusmenu"
)

type node struct {
	id        int32
	label     string
	disabled  bool
	separator bool
	click     func()
	children  []*node
}

type layoutNode struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

type groupProps struct {
	ID    int32
	Props map[string]dbus.Variant
}

type menuEvent struct {
	ID        int32
	EventID   string
	Data      dbus.Variant
	Timestamp uint32
}

func (n *node) props(names []string) map[string]dbus.Variant {
	all := map[string]dbus.Variant{}
	switch {
	case n.id == 0:
		all["children-display"] = dbus.MakeVariant("submenu")
	case n.separator:
		all["type"] = dbus.MakeVariant("separator")
		all["visible"] = dbus.MakeVariant(true)
		all["enabled"] = dbus.MakeVariant(true)
	default:
		all["label"] = dbus.MakeVariant(strings.ReplaceAll(n.label, "_", "__"))
		all["enabled"] = dbus.MakeVariant(!n.disabled)
		all["visible"] = dbus.MakeVariant(true)
		if len(n.children) > 0 {
			all["children-display"] = dbus.MakeVariant("submenu")
		}
	}
	if len(names) == 0 {
		return all
	}
	out := make(map[string]dbus.Variant, len(names))
	for _, name := range names {
		if v, ok := all[name]; ok {
			out[name] = v
		}
	}
	return out
}

func (n *node) layout(depth int32, names []string) layoutNode {
	out := layoutNode{ID: n.id, Props: n.props(names), Children: []dbus.Variant{}}
	if depth == 0 {
		return out
	}
	if depth > 0 {
		depth--
	}
	for _, c := range n.children {
		out.Children = append(out.Children, dbus.MakeVariant(c.layout(depth, names)))
	}
	return out
}

func build(parent *node, items []Item, next *int32, byID map[int32]*node) {
	for _, it := range items {
		*next++
		n := &node{
			id:        *next,
			label:     it.Label,
			disabled:  it.Disabled,
			separator: it.Separator,
			click:     it.Click,
		}
		byID[n.id] = n
		parent.children = append(parent.children, n)
		build(n, it.Children, next, byID)
	}
}

func (t *Tray) setLayout(items []Item) uint32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	root := &node{}
	byID := map[int32]*node{0: root}
	build(root, items, &t.nextID, byID)
	t.root, t.byID = root, byID
	t.revision++
	return t.revision
}

func (t *Tray) node(id int32) *node {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.byID[id]
}

type menuObj struct{ t *Tray }

func unknownID(id int32) *dbus.Error {
	return dbus.MakeFailedError(fmt.Errorf("no menu item %d", id))
}

func (m *menuObj) GetLayout(parentID, depth int32, names []string) (uint32, layoutNode, *dbus.Error) {
	m.t.mu.Lock()
	defer m.t.mu.Unlock()
	n := m.t.byID[parentID]
	if n == nil {
		return 0, layoutNode{}, unknownID(parentID)
	}
	return m.t.revision, n.layout(depth, names), nil
}

func (m *menuObj) GetGroupProperties(ids []int32, names []string) ([]groupProps, *dbus.Error) {
	m.t.mu.Lock()
	defer m.t.mu.Unlock()
	out := []groupProps{}
	if len(ids) == 0 {
		var walk func(n *node)
		walk = func(n *node) {
			out = append(out, groupProps{n.id, n.props(names)})
			for _, c := range n.children {
				walk(c)
			}
		}
		walk(m.t.root)
		return out, nil
	}
	for _, id := range ids {
		if n := m.t.byID[id]; n != nil {
			out = append(out, groupProps{id, n.props(names)})
		}
	}
	return out, nil
}

func (m *menuObj) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	n := m.t.node(id)
	if n == nil {
		return dbus.Variant{}, unknownID(id)
	}
	v, ok := n.props([]string{name})[name]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(fmt.Errorf("item %d has no property %q", id, name))
	}
	return v, nil
}

func (m *menuObj) Event(id int32, eventID string, _ dbus.Variant, _ uint32) *dbus.Error {
	n := m.t.node(id)
	if n == nil {
		return unknownID(id)
	}
	if eventID == "clicked" && !n.disabled && !n.separator && n.click != nil {
		crash.Go("a tray menu row clicked", n.click)
	}
	return nil
}

func (m *menuObj) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	missing := []int32{}
	for _, e := range events {
		if m.Event(e.ID, e.EventID, e.Data, e.Timestamp) != nil {
			missing = append(missing, e.ID)
		}
	}
	if len(events) > 0 && len(missing) == len(events) {
		return nil, dbus.MakeFailedError(fmt.Errorf("none of the menu items exist"))
	}
	return missing, nil
}

func (m *menuObj) AboutToShow(id int32) (bool, *dbus.Error) {
	if m.t.node(id) == nil {
		return false, unknownID(id)
	}
	return false, nil
}

func (m *menuObj) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	missing := []int32{}
	for _, id := range ids {
		if m.t.node(id) == nil {
			missing = append(missing, id)
		}
	}
	return []int32{}, missing, nil
}

func menuSignals() []introspect.Signal {
	return []introspect.Signal{
		{Name: "ItemsPropertiesUpdated", Args: []introspect.Arg{
			{Name: "updatedProps", Type: "a(ia{sv})"},
			{Name: "removedProps", Type: "a(ias)"},
		}},
		{Name: "LayoutUpdated", Args: []introspect.Arg{
			{Name: "revision", Type: "u"},
			{Name: "parent", Type: "i"},
		}},
		{Name: "ItemActivationRequested", Args: []introspect.Arg{
			{Name: "id", Type: "i"},
			{Name: "timestamp", Type: "u"},
		}},
	}
}
