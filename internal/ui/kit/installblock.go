package kit

import (
	"io"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) InstallLine(gtx layout.Context, copyClick *widget.Clickable, id, line string) layout.Dimensions {
	copyText(gtx, copyClick, line)
	return u.TermBlock(gtx, Term{ID: id, Cmd: line, OneLine: true, Copy: copyClick, CopyID: id + ":copy"})
}

func (u *Kit) InstallOutput(gtx layout.Context, copyClick *widget.Clickable, id, output string) layout.Dimensions {
	copyText(gtx, copyClick, said.Scrub(output))
	if strings.TrimSpace(output) == "" {
		output = "Starting…"
	}
	l := u.TermLabel(output)
	l.Color = theme.TextDim
	return u.TermBlock(gtx, Term{ID: id + ":block", Copy: copyClick, CopyID: id + ":copy", Lines: u.Area(id, l.Layout)})
}

func copyText(gtx layout.Context, c *widget.Clickable, text string) {
	if c.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(text))})
	}
}
