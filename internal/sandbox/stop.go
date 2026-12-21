package sandbox

import (
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type RegistryFind struct {
	Looked   bool
	Backend  string
	OnePress bool
	Why, Err string
}

const StepTools = "Tools"

func ToolStop(space, name, spec string, side core.ChangeSide, p tools.Problem, find RegistryFind) core.StartStop {
	title := name
	if t, ok := tools.Find(name); ok {
		title = t.Title
	}
	key := "tools." + name
	st := core.StartStop{Step: StepTools, Cause: core.CauseSetting,
		Setting: &core.StopSetting{Key: key, Value: spec, Label: title, Side: side}}
	has := space + "'s tools have " + name + "."
	remove := core.StopFix{Kind: core.FixSet, Label: "Remove from " + space, Key: key}
	open := core.StopFix{Kind: core.FixOpen, Label: "Open Image and Tools"}
	switch p.Kind {
	case tools.NeedsTool:
		n := p.Need
		pick, _ := tools.Find(n.Pick)
		remove.Label = "Remove " + name
		if n.Have == "" {
			st.Title = n.For + " needs " + pick.Title + ", which isn't in " + space
			st.Say = name + " installs " + n.For + ", a " + pick.Title + " script (uses " + n.Command + ")."
			if n.Range != "" {
				st.Say += " Requires " + pick.Title + " " + n.Range + "."
			}
			st.Say += " " + space + " doesn't include " + pick.Title + "."
			st.Fixes = []core.StopFix{{Kind: core.FixSet, Label: "Add " + pick.Title + " " + n.Use, Key: "tools." + n.Pick, Value: n.Use}, remove, open}
			break
		}
		st.Title = name + " doesn't support " + pick.Title + " " + n.Have
		st.Say = name + " requires " + pick.Title + " " + n.Range + ", but " + space + " has " + pick.Title + " " + n.Have + "."
		if n.Use != "" {
			st.Title = n.For + " needs a newer " + pick.Title
			st.Fixes = append(st.Fixes, core.StopFix{Kind: core.FixSet, Label: "Use " + pick.Title + " " + n.Use, Key: "tools." + n.Pick, Value: n.Use})
		}
		st.Fixes = append(st.Fixes, open, remove)
	case tools.NoSuchVersion:
		st.Title = title + " " + spec + " doesn't exist"
		st.Say = space + " requests " + title + " " + spec + "."
		if p.Newest != "" {
			st.Say += " The newest " + title + " is " + p.Newest + "."
			st.Fixes = append(st.Fixes, core.StopFix{Kind: core.FixSet, Label: "Use " + title + " " + p.Newest, Key: key, Value: p.Newest})
		}
		st.Fixes = append(st.Fixes, open, remove)
	case tools.UnknownTool:
		const rule = " It isn't one of bento's own picks, and a tool from mise's registry is installed only once its files are frozen by their hashes."
		switch {
		case tools.ReservedName(name) != "":
			st.Title = name + " can't be a space's tool"
			st.Say = has + " " + tools.ReservedName(name) + "."
			st.Fixes = []core.StopFix{remove, open}
		case find.Err != "":
			st.Title = name + " isn't frozen yet"
			st.Say = has + rule + " bento couldn't look in mise's registry: " + find.Err + "."
			st.Fixes = []core.StopFix{remove, open}
		case find.Backend != "" && find.OnePress:
			st.Title = name + " isn't frozen yet"
			st.Say = has + rule + " bento found " + name + " there (" + find.Backend + "), with checksums from its author."
			st.Fixes = []core.StopFix{{Kind: core.FixFreeze, Label: "Freeze " + name + " from mise's registry", Key: key, Value: spec, Tool: name, Backend: find.Backend}, remove, open}
		case find.Backend != "":
			st.Title = name + " isn't frozen yet"
			st.Say = has + rule + " bento found " + name + " there (" + find.Backend + "): " + strings.TrimRight(find.Why, ".") + ". Add it as your own tool in Image and Tools."
			st.Fixes = []core.StopFix{open, remove}
		default:
			st.Title = "Unknown tool: " + name
			st.Say = space + " lists " + name + ", which isn't one of bento's picks (" + strings.Join(tools.Titles()[:3], ", ") + ", …) or an npm package (npm:<package>)"
			if find.Looked {
				st.Say += ", and wasn't found in mise's registry"
			}
			st.Say += "."
			st.Fixes = []core.StopFix{open, remove}
		}
	default:
		st.Setting = nil
		st.Cause = core.CauseOther
		if LooksOffline(p.Text) {
			st.Cause = core.CauseNetwork
		}
		st.Title = title + " couldn't be resolved"
		st.Say = p.Text
	}
	return st
}

func LooksOffline(text string) bool {
	text = strings.ToLower(text)
	for _, w := range []string{"dns", "timed out", "timeout", "connection", "network", "offline", "resolve host", "unreachable", "tls", "503", "502", "429"} {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func StopForAgent(space string, st core.StartStop, setBy string) string {
	var b strings.Builder
	b.WriteString(st.Title + ". " + st.Say)
	if s := st.Setting; s != nil {
		b.WriteString("\nStopped by a setting of " + space + ": " + s.Key + " = " + s.Value + ". " + setBy + ".")
	}
	for i, f := range st.Fixes {
		if i == 0 {
			b.WriteString("\nTo fix, stage one of:")
		}
		switch f.Kind {
		case core.FixFreeze:
			b.WriteString("\n- propose_tools " + f.Tool + " (search_tools \"" + f.Tool + "\" finds " + f.Backend + "): freezes its files")
		case core.FixSet:
			if f.Key == "packages" {
				b.WriteString("\n- propose_tools with action remove for the package " + f.Tool)
			} else if f.Value == "" {
				b.WriteString("\n- propose_settings " + f.Key + " removed")
			} else {
				b.WriteString("\n- propose_settings " + f.Key + " = " + f.Value)
			}
		case core.FixOpen:
			b.WriteString("\n- or the user changes it in Space Settings › Image and tools")
		}
	}
	if st.Setting != nil {
		b.WriteString("\nOnce the setting is fixed, the tabs it stopped start again by themselves.")
	}
	return b.String()
}

func ToolsRead(sb core.Sandbox) string {
	names := make([]string, 0, len(sb.Toolchains))
	for n := range sb.Toolchains {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n + "=" + sb.Toolchains[n])
		if ft, ok := sb.Frozen[n]; ok {
			b.WriteString(" frozen " + ft.For + "@" + ft.Version + " " + ft.Backend)
		}
		b.WriteByte('\n')
	}
	b.WriteString("packages=" + strings.Join(sb.Packages, ",") + "\n")
	return b.String()
}

const StepPackages = "Packages"

var noPackage = regexp.MustCompile(`Unable to locate package (\S+)`)

func MissingPackage(said string, packages []string) string {
	for _, m := range noPackage.FindAllStringSubmatch(said, -1) {
		if slices.Contains(packages, m[1]) {
			return m[1]
		}
	}
	return ""
}

func PackageStop(space, pkg string, side core.ChangeSide) core.StartStop {
	return core.StartStop{Step: StepPackages, Cause: core.CauseSetting,
		Setting: &core.StopSetting{Key: "packages", Value: pkg, Label: "Packages", Side: side},
		Title:   "Debian has no package " + pkg,
		Say:     space + " lists package " + pkg + ", which isn't in Debian 13, so the space's packages can't be built.",
		Fixes: []core.StopFix{
			{Kind: core.FixSet, Label: "Remove " + pkg, Key: "packages", Tool: pkg},
			{Kind: core.FixOpen, Label: "Open Image and Tools"},
		}}
}
