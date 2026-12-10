package settingsview

import (
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func TestOutputName(a core.Account) string {
	if name := strings.TrimSpace(a.Name); name != "" {
		return "Test of " + name
	}
	return "Test of the account"
}

func TestOutputShown(t core.AccountTest) bool {
	return !t.Running && !t.OK && t.Output != ""
}

func (u *SettingsView) testOutputOpens() bool {
	d := u.ShownDialog()
	return d.Kind() == uiview.DialogNone || SettingsWindow(d.Kind()) && !d.IsDraft()
}

func (u *SettingsView) openTestOutput(a core.Account, t core.AccountTest) {
	u.openOutput(core.OpenOutputTab{Name: TestOutputName(a), Text: t.Output})
}

func (u *SettingsView) openOutput(open core.OpenOutputTab) {
	if SettingsWindow(u.ShownDialog().Kind()) {
		u.CloseDialog()
		if SettingsWindow(u.ShownDialog().Kind()) {
			return
		}
	}
	u.Sink().Push(open)
}

func (u *SettingsView) outputBox(gtx layout.Context, label string, o uiview.Output, st *uiview.OutputState) layout.Dimensions {
	if o.Open != nil && !u.testOutputOpens() {
		o.Open = nil
	}
	if o.Open != nil && o.Ended && st.Open.Clicked(gtx) {
		u.openOutput(*o.Open)
	}
	return u.OutputBox(gtx, label, o, st)
}

func (u *SettingsView) testOutputLink(gtx layout.Context, id string, lead int, a core.Account, t core.AccountTest) layout.Dimensions {
	if !TestOutputShown(t) || !u.testOutputOpens() {
		return layout.Dimensions{}
	}
	p := &u.Settings.acc
	c, ok := p.outputLinks[id]
	if !ok {
		if p.outputLinks == nil {
			p.outputLinks = map[string]*widget.Clickable{}
		}
		c = &widget.Clickable{}
		p.outputLinks[id] = c
	}
	if c.Clicked(gtx) && p.sheet == "" {
		u.openTestOutput(a, t)
	}
	return layout.Inset{Top: 4, Left: unit.Dp(float32(lead) / gtx.Metric.PxPerDp)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.LinkSized(gtx, c, id+":open-output", "Open Output in a Tab", theme.TextSizeSmall)
	})
}

func (u *SettingsView) withTestOutput(line layout.Widget, id string, lead func(layout.Context) int, a core.Account, t core.AccountTest) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !TestOutputShown(t) || !u.testOutputOpens() {
			return line(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(line),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.testOutputLink(gtx, id, lead(gtx), a, t)
			}),
		)
	}
}

type testOutputBoxState struct {
	at  time.Time
	out uiview.OutputState
}

const testOutputBoxGap unit.Dp = 6

func (u *SettingsView) testOutputBox(gtx layout.Context, id string, of core.ID, t core.AccountTest, onCard bool) layout.Dimensions {
	if !TestOutputShown(t) || strings.TrimSpace(t.Output) == "" {
		return layout.Dimensions{}
	}
	p := &u.Settings.acc
	key := id + " " + string(of)
	st := p.outputBoxes[key]
	if st == nil || !st.at.Equal(t.At) {
		if p.outputBoxes == nil {
			p.outputBoxes = map[string]*testOutputBoxState{}
		}
		st = &testOutputBoxState{at: t.At}
		p.outputBoxes[key] = st
	}
	return layout.Inset{Top: testOutputBoxGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.OutputBox(gtx, id+":output", uiview.Output{Text: t.Output, Failed: true, Ended: true, Well: onCard}, &st.out)
	})
}
