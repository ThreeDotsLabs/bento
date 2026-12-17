package settingsview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
)

type AskSheets struct {
	sheets  map[string]*asksheet.Sheet
	results map[string]*asksheet.ResultLine
}

func (s *AskSheets) Of(id string) *asksheet.Sheet {
	if s.sheets == nil {
		s.sheets = map[string]*asksheet.Sheet{}
	}
	sh, ok := s.sheets[id]
	if !ok {
		sh = &asksheet.Sheet{}
		s.sheets[id] = sh
	}
	return sh
}

func (s *AskSheets) ResultOf(id string) *asksheet.ResultLine {
	if s.results == nil {
		s.results = map[string]*asksheet.ResultLine{}
	}
	r, ok := s.results[id]
	if !ok {
		r = &asksheet.ResultLine{}
		s.results[id] = r
	}
	return r
}

func (u *SettingsView) AskSheet(gtx layout.Context, a *asksheet.Ask) (layout.Dimensions, asksheet.Press) {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(asksheet.MaxWidth))
	gtx.Constraints.Min.X = 0
	return u.askSheet(gtx, a)
}

func (u *SettingsView) PageAskSheet(gtx layout.Context, a *asksheet.Ask) (layout.Dimensions, asksheet.Press) {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return u.askSheet(asksheet.InPage(gtx, LookValueX(gtx, gtx.Constraints.Max.X)), a)
}

func (u *SettingsView) askSheet(gtx layout.Context, a *asksheet.Ask) (layout.Dimensions, asksheet.Press) {
	var press asksheet.Press
	dims := asksheet.Frame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
		d, p := u.Sheets.Of(a.ID).Layout(u.MenusOf(), gtx, a)
		press = p
		return d
	})
	return dims, press
}
