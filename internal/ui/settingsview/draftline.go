package settingsview

import (
	"image"
	"path/filepath"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type DraftLine struct {
	ID, Words string
	Ink       kit.Colour
	UseRoot   string
	Runs      string
}

const draftUseRootRoom = 120

func draftHint() DraftLine {
	return DraftLine{ID: "repo:unchecked", Words: "Or paste a git link: it's cloned on Create.", Ink: theme.TextDim}
}

var draftLongest = folderRefused("darwin", "~/Documents/acme/shop")

var draftLongestRuns = folderRunsLine(spacefile.Mine.Rel(), core.SandboxVM, "Needs Lima")

var draftLongestInside = core.InsideRepoLine("~/src/monorepo")

func folderName(path string) string {
	name := filepath.Base(strings.TrimRight(path, "/"))
	if name == "." || name == "~" || name == "/" {
		return ""
	}
	return name
}

func (u *SettingsView) DraftLineNow(d SettingsDialog) DraftLine {
	u.checkPath(d)
	switch {
	case d.RepoErr() == "" && strings.TrimSpace(d.PathField().Text()) == "":
		return draftHint()
	case DraftReading(d) && !u.lookIsSlow(d):
		return d.Draft().line
	}
	line := u.draftLine(d)
	line.Runs = u.draftRunsLine(d)
	return line
}

func (u *SettingsView) draftRunsLine(d SettingsDialog) string {
	dr, file := d.Draft(), d.Sandbox().repo
	t := file.Sandbox.Type
	if d.Repo().Root == "" || dr.makeFolder || dr.link != "" || dr.like != nil || !file.HasSandbox || !file.Sandbox.On() || d.Sandbox().Sb.Type != t {
		return ""
	}
	why := ""
	if u.Sandbox() != nil {
		if _, known := u.Sandbox().SandboxDetection(); known {
			if can, words, _ := u.TypeState(t); !can {
				why, _, _ = strings.Cut(words, ": ")
			}
		}
	}
	return folderRunsLine(SandboxFileOf(file), t, why)
}

func SandboxFileOf(file sandbox.RepoFile) string {
	if file.Shared && file.Project.Type == file.Sandbox.Type {
		return spacefile.Project.Rel() + " (the team's)"
	}
	return spacefile.Mine.Rel()
}

func folderRunsLine(file string, t core.SandboxType, why string) string {
	line := "This folder's " + file + " says " + uiview.PresetName(t)
	if why != "" {
		return line + ", and agents can't start there now. " + uiview.UpperFirst(strings.TrimSuffix(why, ".")) + "."
	}
	return line + ", so agents run there."
}

func (u *SettingsView) draftLine(d SettingsDialog) DraftLine {
	dr, repo := d.Draft(), d.Repo()
	branch := "Git repository · branch " + repo.Branch
	switch {
	case d.RepoErr() != "":
		return DraftLine{ID: "repo:invalid", Words: d.RepoErr(), Ink: theme.Danger}
	case u.lookIsSlow(d):
		return DraftLine{ID: "repo:reading", Words: draftReadingLine(d), Ink: theme.TextDim}
	case dr.makeFolder && repo.Inside == "":
		return DraftLine{ID: "repo:create", Words: core.FolderToCreate(strings.TrimRight(DraftFolder(d), "/")), Ink: theme.TextDim}
	case dr.link != "":
		return DraftLine{ID: "repo:link", Words: "A git link: cloned into " + dr.dest + " on Create · Settings › GitHub says where clones go", Ink: theme.TextDim}
	case u.insideRoot(d) != "":
		return u.draftInsideLine(d)
	case repo.Git && u.usedRoot(d) && dr.inside.subFile:
		rel, _ := filepath.Rel(dr.inside.root, dr.inside.from)
		return DraftLine{ID: "repo:ok", Words: branch + ". " + core.UnreadSubFileLine(rel, uiview.TildeUI(u.Home(), dr.inside.root)), Ink: theme.TextDim}
	case repo.Git:
		return DraftLine{ID: "repo:ok", Words: branch, Ink: theme.TextDim}
	case repo.Root != "":
		return DraftLine{ID: "repo:folder", Words: core.FolderLine, Ink: theme.TextDim}
	}
	return draftHint()
}

func (u *SettingsView) draftInsideLine(d SettingsDialog) DraftLine {
	in, root := &d.Draft().inside, u.insideRoot(d)
	shown := uiview.TildeUI(u.Home(), root)
	if sp, ok := u.State().SpaceAtFolder(root, func(p string) string { return uiview.ExpandHomeUI(u.Home(), p) }); ok {
		return DraftLine{ID: "repo:inside", Words: core.InsideSpaceLine(shown, sp.Name), Ink: theme.TextDim}
	}
	if !in.shown {
		in.shown = true
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.InsideRepository.SheetsShown++ })
	}
	words := core.InsideRepoLine(shown)
	if d.Draft().makeFolder {
		words = core.FolderToCreateInside(strings.TrimRight(DraftFolder(d), "/"), shown)
	}
	return DraftLine{ID: "repo:inside", Words: words, Ink: theme.TextDim, UseRoot: core.UseRootLabel(filepath.Base(root))}
}

func (u *SettingsView) DraftUsedRoot(gtx layout.Context, d SettingsDialog) bool {
	if !d.Draft().inside.useRoot.Clicked(gtx) {
		return false
	}
	root := u.insideRoot(d)
	if root == "" {
		return false
	}
	u.useInsideRoot(d, root, d.Repo().Root)
	return true
}

func (u *SettingsView) draftLineSlot(gtx layout.Context, d SettingsDialog, line DraftLine) layout.Dimensions {
	if line.ID != "path-picking:field:path" {
		d.Draft().line = line
	}
	size := image.Pt(gtx.Constraints.Max.X, u.draftSlotHeight(gtx))
	gtx.Constraints = layout.Constraints{Max: size}
	words := u.Label(theme.FontUI, theme.TextSizeSmall, line.Ink, line.Words)
	runs := u.Area("repo:runs", u.NoteColour(oswords.Say(line.Runs), theme.TextDim))
	line1 := u.textLine(gtx, theme.FontUI, theme.TextSizeSmall)
	words.MaxLines = max((size.Y+line1/2)/line1, 1)
	if line.Runs != "" {
		words.MaxLines = max(words.MaxLines-(u.noteTall(gtx, line.Runs, size.X)+line1/2)/line1, 1)
	}
	layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{layout.Rigid(u.Area(line.ID, words.Layout))}
			if line.Runs != "" {
				rows = append(rows, layout.Rigid(runs))
			}
			dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			d.Draft().lineH = gtx.Dp(4) + dims.Size.Y
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if line.UseRoot == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &d.Draft().inside.useRoot, "btn:new-space-use-root", line.UseRoot, false)
			})
		}),
	)
	return layout.Dimensions{Size: size}
}

func (u *SettingsView) draftSlotHeight(gtx layout.Context) int {
	w := gtx.Constraints.Max.X
	return max(u.noteTall(gtx, draftLongest, w), u.noteTall(gtx, draftLongestInside, w-gtx.Dp(draftUseRootRoom)),
		u.textLine(gtx, theme.FontUI, theme.TextSizeSmall)+u.noteTall(gtx, draftLongestRuns, w))
}

func (u *SettingsView) noteTall(gtx layout.Context, words string, w int) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(w, 1), 1<<20)}
	unseen := op.Record(gtx.Ops)
	dims := u.NoteColour(words, theme.TextDim)(gtx)
	unseen.Stop()
	return dims.Size.Y
}
