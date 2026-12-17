package appsettings

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const sidebarGroup = "In the sidebars"

func SidebarKey(window string) string { return "interface.sidebar." + window }

func sidebarRows() []Row {
	out := make([]Row, 0, len(core.SizedWindows))
	for _, w := range core.SidebarOrder() {
		r := switchRow(SidebarKey(w.Key), pageGeneral, w.Title+" in the sidebar", "", AtOnce, switchNeutral,
			func(st core.Settings) bool { return st.InSidebar(w.Key) },
			func(_ *core.State, on bool) core.Command { return core.SetSidebarWindow{Window: w.Key, Off: !on} })
		r.Group = sidebarGroup
		r.AgentHelp = "Off takes the " + w.Title + " window's button off its strip while the window is closed; its key, Search and agents' tools still open it."
		out = append(out, r)
	}
	return out
}
