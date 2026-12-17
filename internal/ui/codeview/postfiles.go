package codeview

import (
	"io"
	"path"
	"slices"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PostFiles struct {
	Paths []string
	Draw  func(gtx layout.Context, path string) layout.Dimensions
}

const postFileLink = "bento-attachment:"

func (m *MdViews) WithPostFiles(id string, f PostFiles) func() {
	if len(f.Paths) == 0 || f.Draw == nil {
		return func() {}
	}
	if m.postFiles == nil {
		m.postFiles = map[string]PostFiles{}
	}
	m.postFiles[id] = f
	return func() { delete(m.postFiles, id) }
}

func placeFiles(src string, f PostFiles) string {
	links := make(map[string]string, len(f.Paths))
	for _, p := range f.Paths {
		links[p] = postFileLink + p
	}
	return forge.PlaceAttachments(src, f.Paths, links)
}

func splitFiles(in []markdown.Inline) (text []markdown.Inline, files []string) {
	for _, il := range in {
		switch {
		case il.Image && strings.HasPrefix(il.Link, postFileLink):
			files = append(files, strings.TrimPrefix(il.Link, postFileLink))
		default:
			for _, w := range strings.Split(il.Text, "\n") {
				if t := strings.TrimSpace(w); strings.HasPrefix(t, postFileLink) && !strings.ContainsAny(t, " \t") {
					files = append(files, strings.TrimPrefix(t, postFileLink))
					il.Text = strings.Replace(il.Text, w, "", 1)
				}
			}
			if strings.TrimSpace(il.Text) != "" {
				text = append(text, il)
			}
		}
	}
	return text, files
}

func (u *CodeView) mdPostFiles(gtx layout.Context, text layout.Widget, f PostFiles, files []string) layout.Dimensions {
	pics := make([]layout.Widget, len(files))
	for i, p := range files {
		pics[i] = func(gtx layout.Context) layout.Dimensions { return f.Draw(gtx, p) }
	}
	children := []layout.FlexChild{}
	if text != nil {
		children = append(children, layout.Rigid(text), layout.Rigid(layout.Spacer{Height: theme.PadSmall}.Layout))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return flowMedia(gtx, pics)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *CodeView) GithubPaste(gtx layout.Context, ed *widget.Editor, wp *uiview.WritePreview) {
	u.GithubPasteTo(gtx, ed, wp, func(p string, fromClipboard bool) {
		name := core.PastedName(p, fromClipboard, func(n string) bool {
			return slices.ContainsFunc(wp.Files, func(f core.PostedFile) bool { return f.Name == n })
		})
		wp.Files = append(wp.Files, core.PostedFile{Name: name, Path: p})
		ed.Insert(pastedText(name))
	})
}

func (u *CodeView) GithubPasteTo(gtx layout.Context, ed *widget.Editor, wp *uiview.WritePreview, take func(path string, fromClipboard bool)) {
	wp.Pastes = true
	area := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &wp.PasteTag)
	area.Pop()
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: ed, Name: "V", Required: keymap.Shortcut()},
		)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			wp.Pasting = true
			gtx.Execute(clipboard.ReadCmd{Tag: &wp.PasteTag})
		}
	}
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &wp.PasteTag, Type: "application/text"})
		if !ok {
			break
		}
		e, ok := ev.(transfer.DataEvent)
		if !ok || !wp.Pasting {
			continue
		}
		wp.Pasting = false
		r := e.Open()
		b, err := io.ReadAll(r)
		_ = r.Close()
		text := string(b)
		switch {
		case err != nil:
		case u.Pulls() != nil && (text == "" || core.NamesPictures(text)):
			typeText := func() { ed.Insert(text) }
			u.Pulls().PasteAttachment(text, func(paths []string, fromClipboard bool, problem string) {
				wp.Problem = problem
				for _, p := range paths {
					take(p, fromClipboard)
				}
			}, typeText)
		default:
			ed.Insert(text)
		}
	}
}

func pastedText(name string) string {
	if _, video, _ := forge.AttachmentType(name); video {
		return "\n" + name + "\n"
	}
	return "![" + strings.TrimSuffix(name, path.Ext(name)) + "](" + name + ")"
}

func (u *CodeView) pastedFiles(id string, wp *uiview.WritePreview, text string) func() {
	files := wp.FilesIn(text)
	if len(files) == 0 {
		return func() {}
	}
	byName := map[string]string{}
	names := make([]string, len(files))
	for i, f := range files {
		names[i], byName[f.Name] = f.Name, f.Path
	}
	return u.MdRef().WithPostFiles(id+":preview", PostFiles{Paths: names, Draw: func(gtx layout.Context, name string) layout.Dimensions {
		d, _ := u.PostFile(gtx, PostFileView{ID: "pasted-file:" + id + ":" + name, Path: byName[name], Name: name})
		return d
	}})
}
