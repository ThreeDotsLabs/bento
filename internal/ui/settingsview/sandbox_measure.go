package settingsview

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *SettingsView) MeasureSoFar(st measure.State) []layout.FlexChild {
	var out []layout.FlexChild
	for _, step := range measure.Steps {
		var parts []string
		for _, t := range st.Types {
			for i := len(st.Samples) - 1; i >= 0; i-- {
				s := st.Samples[i]
				if s.Step == step && s.Type == t {
					val := measure.Format(step, s.Value)
					switch {
					case s.Failed != "":
						val = "failed"
					case s.Skipped != "":
						val = "skipped"
					}
					parts = append(parts, t.Name()+" "+val)
					break
				}
			}
		}
		if len(parts) == 0 {
			continue
		}
		out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area("measure-step:"+string(step), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, measure.Labels[step]).Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, strings.Join(parts, " · ")).Layout),
				)
			})(gtx)
		}), kit.Vspace(3))
	}
	return out
}

func MeasureProgress(st measure.State) string {
	elapsed := time.Since(st.Started)
	out := fmt.Sprintf("%d of %d runs · %s so far", st.Done, st.Total, elapsed.Round(time.Second))
	if st.Done > 0 && st.Total > st.Done {
		left := elapsed / time.Duration(st.Done) * time.Duration(st.Total-st.Done)
		if m := int(left.Round(time.Minute) / time.Minute); m > 0 {
			out += fmt.Sprintf(" · about %d min left", m)
		} else {
			out += " · under a minute left"
		}
	}
	if st.CPUs > 0 && st.Load > float64(st.CPUs) {
		out += fmt.Sprintf(". The Mac is busy (load %.0f on %d CPUs): the numbers may be off.", st.Load, st.CPUs)
	}
	return out
}
