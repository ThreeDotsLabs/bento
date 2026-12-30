package settingsview

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type cachesSheet struct {
	found             []caches.Found
	folders           []caches.Folder
	again             widget.Clickable
	add, addOK, empty widget.Clickable
	adding            bool
	addPath, addEnv   widget.Editor
	addProblem        string
}

func (c *cachesSheet) open(u *SettingsView, f *SandboxForm) {
	*c = cachesSheet{}
	if u.Sandbox() != nil && f.spaceID != "" {
		c.found, c.folders = u.Sandbox().SandboxCaches(f.spaceID)
		u.Sandbox().RefreshSandboxCaches(f.spaceID)
	}
	f.Sb.Caches = caches.Choices(f.Sb.Caches, c.found)
}

func (c *cachesSheet) from(name string) string {
	for _, fo := range c.found {
		if fo.Name == name {
			return "Found by " + fo.From
		}
	}
	return "Added by you"
}

const cacheChoiceW unit.Dp = 230

func unfoldedRows(gtx layout.Context, rows []layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(rows))
	for i, w := range rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hairedRow(gtx, i > 0, w)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) cachesSheet(gtx layout.Context, f *SandboxForm) layout.Dimensions {
	c := &f.caches
	if c.again.Clicked(gtx) {
		c.open(u, f)
	}
	if c.empty.Clicked(gtx) {
		f.Confirm = &sandboxConfirm{
			id:    "sandbox-empty-caches",
			title: "Empty %s's caches?",
			rows: []confirmRow{
				{kind: "Loses", value: "what its builds downloaded and compiled: the next build starts from nothing", lost: true},
				{kind: "Keeps", value: "shared caches and your Mac's own"},
			},
			button: "Empty",
			loses:  true,
			apply: func(f *SandboxForm) {
				if u.Sandbox() != nil {
					u.Sandbox().EmptySandboxCaches(f.spaceID)
				}
			},
		}
		return layout.Dimensions{}
	}
	if c.add.Clicked(gtx) {
		c.adding, c.addProblem = !c.adding, ""
		c.addPath.SetText("")
		c.addEnv.SetText("")
	}
	if c.addOK.Clicked(gtx) {
		own, err := caches.Own(c.addPath.Text(), c.addEnv.Text(), f.Sb.Caches)
		if err != nil {
			c.addProblem = err.Error()
		} else {
			f.Sb.Caches = append(f.Sb.Caches, own)
			c.adding, c.addProblem = false, ""
		}
	}
	var rows []layout.Widget
	for i := range f.Sb.Caches {
		rows = append(rows, u.cacheRow(f, i))
	}
	rows = append(rows, u.cachesActions(c, len(f.Sb.Caches) == 0))
	if c.adding {
		rows = append(rows, u.cacheAddForm(c)...)
	}
	if size, ok := u.cachesSize(f); ok {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.ThingView(gtx, Thing{ID: "caches-own", Name: "This space's caches", After: u.Area("caches-size", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, size).Layout),
				Actions: u.smallButton(&c.empty, "btn:caches-empty", "Empty…")})
		})
	}
	rows = append(rows, u.builtInsideRows(f)...)
	return unfoldedRows(gtx, rows)
}

func (u *SettingsView) cacheRow(f *SandboxForm, i int) layout.Widget {
	ch := f.Sb.Caches[i]
	k := caches.KindOf(ch)
	path := kit.CmpOr(ch.Path, k.Path)
	grey := ""
	if ch.Off {
		grey = "Off: its tool downloads and builds in each container."
	}
	choice := func(gtx layout.Context) layout.Dimensions {
		if ch.Off {
			gtx = gtx.Disabled()
		}
		id := "cache-choice:" + ch.Name
		m := u.Settings.Win.Sp.Menu(id)
		m.Width, m.AtTicked = 440, true
		return u.popUpAt(gtx, id, cacheShort(f.Sb.Type, ch.Strategy), string(ch.Strategy), cacheChoiceW, func() []menus.MenuItem { return u.cacheItems(f, i) })
	}
	return u.Area("cache:"+ch.Name, func(gtx layout.Context) layout.Dimensions {
		return u.ThingView(gtx, Thing{ID: "cache:" + ch.Name, Name: k.Label, Beside: u.cacheBeside(f, ch.Name, path), Grey: grey, Caution: ch.Strategy == core.CacheMac && !ch.Off,
			Actions: Actions(choice, func(gtx layout.Context) layout.Dimensions {
				return u.switchOf(gtx, "btn:cache-off:"+ch.Name, !ch.Off, func(on bool) { f.Sb.Caches[i].Off = !on })
			})})
	})
}

func (u *SettingsView) cacheBeside(f *SandboxForm, name, path string) string {
	return f.caches.from(name) + ", kept in " + path
}

func (u *SettingsView) cacheItems(f *SandboxForm, i int) []menus.MenuItem {
	ch := f.Sb.Caches[i]
	k := caches.KindOf(ch)
	var out []menus.MenuItem
	for _, st := range k.Strategies {
		out = append(out, menus.MenuItem{Id: "cache-strategy:" + ch.Name + ":" + string(st), Label: uiview.UpperFirst(cacheStrategyName(f.Sb.Type, ch.Name, st)), Line: cacheCost(f.Sb.Type, ch.Name, st),
			Radio: true, Ticked: ch.Strategy == st, Disabled: macCantCache(f.Sb.Type, st),
			Action: func() { u.pickCache(f, i, st) }})
	}
	return out
}

func (u *SettingsView) pickCache(f *SandboxForm, i int, st core.CacheStrategy) {
	if i >= len(f.Sb.Caches) || macCantCache(f.Sb.Type, st) {
		return
	}
	name := f.Sb.Caches[i].Name
	if st != core.CacheMac || u.granted(f, core.GrantCacheMac, name) {
		f.Sb.Caches[i].Strategy = st
		return
	}
	f.Confirm = &sandboxConfirm{
		id:    "sandbox-cache-mac",
		title: "Let agents in %s write your Mac's own " + caches.KindOf(f.Sb.Caches[i]).Label + "?",
		rows: []confirmRow{
			{kind: "Reaches", value: "the cache your Mac's builds read: whatever an agent writes is used by your Mac's builds"},
			{kind: "Gets", value: "no second copy and no first-build wait"},
			{kind: "Until", value: consentUntil},
		},
		button: "Share My Cache",
		grant:  core.GrantCacheMac, value: name,
		apply: func(f *SandboxForm) { f.Sb.Caches[i].Strategy = core.CacheMac },
	}
}

func (u *SettingsView) cachesActions(c *cachesSheet, none bool) layout.Widget {
	return inGroupRow(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if !none {
					return layout.Dimensions{}
				}
				return u.NoteColour("No project file here that bento keeps a cache for.", theme.TextDim)(gtx)
			}),
			layout.Rigid(u.smallButton(&c.again, "btn:caches-look-again", "Look Again")),
			kit.Hspace(8),
			layout.Rigid(u.smallButton(&c.add, "btn:caches-add", "Add a Cache Folder…")),
		)
	})
}

func (u *SettingsView) cacheAddForm(c *cachesSheet) []layout.Widget {
	return []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, LookRow{ID: "cache-add-path", Label: "Folder inside the sandbox", Control: u.RowField("field:cache-path", &c.addPath, "/home/agent/.cache/bazel", kit.FieldCode)})
		},
		func(gtx layout.Context) layout.Dimensions {
			return u.LookRowView(gtx, LookRow{ID: "cache-add-env", Label: "Variable that points tools at it", Line: "Optional; the Mac sandbox needs it.", Problem: c.addProblem,
				Control: func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.RowField("field:cache-env", &c.addEnv, "BAZEL_CACHE", kit.FieldCode)),
						kit.Hspace(8),
						layout.Rigid(u.smallButton(&c.addOK, "btn:cache-add-ok", "Add")),
					)
				}})
		},
	}
}

func (u *SettingsView) cachesSize(f *SandboxForm) (string, bool) {
	if u.Sandbox() == nil || f.spaceID == "" || f.Sb.Type != core.SandboxDocker && f.Sb.Type != core.SandboxMac {
		return "", false
	}
	st := u.Sandbox().SandboxCacheState(f.spaceID)
	switch {
	case st.Doing == "Emptying":
		return "Emptying…", true
	case st.Problem != "":
		return st.Problem, true
	case !st.At.IsZero():
		return bytesText(st.Bytes) + " on disk", true
	}
	return "Reading…", true
}

func (u *SettingsView) builtInsideRows(f *SandboxForm) []layout.Widget {
	c := &f.caches
	mac := f.Sb.Type == core.SandboxMac
	var out []layout.Widget
	for i, fo := range c.folders {
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			t := Thing{ID: "folder:" + fo.Path, Name: fo.Path, NameMono: true, Beside: "Its own copy in the sandbox: " + fo.Why}
			id, on := "checkbox:folder:"+fo.Path, slices.Contains(f.Sb.Folders, fo.Path)
			if mac {
				t.Actions = u.Area(id+":greyed", func(gtx layout.Context) layout.Dimensions {
					return u.switchOf(gtx.Disabled(), id+":off", on, func(bool) {})
				})
				if i == 0 {
					t.More = u.Area("built-inside-mac", u.NoteColour(MacBuiltInsideWhy, theme.TextDim))
				}
				return u.ThingView(gtx, t)
			}
			t.Actions = func(gtx layout.Context) layout.Dimensions {
				return u.switchOf(gtx, id, on, func(v bool) { f.Sb.Folders = withFolder(c.folders, f.Sb.Folders, fo.Path, v) })
			}
			return u.ThingView(gtx, t)
		})
	}
	return out
}

func withFolder(found []caches.Folder, on []string, path string, v bool) []string {
	var out []string
	for _, fo := range found {
		if fo.Path == path && v || fo.Path != path && slices.Contains(on, fo.Path) {
			out = append(out, fo.Path)
		}
	}
	return out
}

func cacheShort(t core.SandboxType, s core.CacheStrategy) string {
	switch s {
	case core.CacheGoMac, core.CacheMacRead:
		return "From your Mac, read-only"
	case core.CacheCopy:
		return "Copied from your Mac"
	case core.CacheShared:
		if t == core.SandboxVM {
			return "Shared in its VM"
		}
		return "Shared by all spaces"
	case core.CacheMac:
		return "From your Mac, writable"
	}
	return "Fresh in each space"
}

func cacheCost(t core.SandboxType, name string, s core.CacheStrategy) string {
	switch s {
	case core.CacheGoMac:
		return "Skips downloading the Go modules your Mac has, private ones too. go checks each against go.sum, and nothing in the sandbox can change them."
	case core.CacheMacRead:
		return macReadCost(name)
	case core.CacheCopy:
		if t == core.SandboxMac {
			return "Not available: " + sandbox.MacNoCacheCopy + "."
		}
		return "A fast first build, and a second copy on disk."
	case core.CacheShared:
		return "One copy. An agent in one space can affect another space's builds."
	case core.CacheMac:
		return "Nothing is copied. Whatever an agent writes, your Mac's builds use. bento asks you first."
	}
	return "The first build downloads and compiles everything. Nothing on your Mac is readable."
}

func macCantCache(t core.SandboxType, st core.CacheStrategy) bool {
	return t == core.SandboxMac && st == core.CacheCopy
}

func macReadCost(name string) string {
	tool, what := name, "files"
	switch name {
	case "maven":
		tool, what = "Maven", "artifacts"
	case "nuget":
		tool, what = "NuGet", "packages"
	}
	return "The first build downloads nothing " + tool + " already has in " + caches.MacWords(name) + ", private " + what + " included. Nothing in the sandbox can change it."
}

func cachesWords(sb core.Sandbox) string {
	var names []string
	for _, c := range sb.Caches {
		if !c.Off {
			names = append(names, caches.KindOf(c).Label)
		}
	}
	return joinAnd(names)
}

func hairedRow(gtx layout.Context, haired bool, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if haired {
		x := gtx.Dp(lookRowPadX)
		kit.FillRectAt(gtx, image.Rect(x, 0, gtx.Constraints.Max.X-x, max(gtx.Dp(1), 1)), kit.GroupHair())
	}
	return w(gtx)
}
