package codeview

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func SymbolsLoadingLine(loading []string) string {
	switch len(loading) {
	case 0:
		return ""
	case 1:
		return loading[0] + " is still loading: its names aren't here yet"
	}
	names := strings.Join(loading[:len(loading)-1], ", ") + " and " + loading[len(loading)-1]
	return names + " are still loading: their names aren't here yet"
}

func (u *CodeView) symbolsLoadingRow(line string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: kit.ListSide, Right: kit.ListSide, Top: theme.PadSmall, Bottom: 10}.Layout(gtx,
			kit.LabelledBox("symbols:loading", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, line).Layout))
	}
}
