package storyboard

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
)

const handMargin = 24

func shotsOf(ks []Keyframe) []int {
	out := make([]int, len(ks))
	n := 0
	for i, k := range ks {
		if i > 0 && !samePanel(ks[i-1], k) {
			n++
		}
		out[i] = n
	}
	return out
}

func outlinedRest(k Keyframe) bool {
	sc, n, rest := SceneOf(k.Name)
	return n > 0 && rest && len(sc.Subject) > 0
}

func samePanel(a, b Keyframe) bool {
	return len(a.Camera.Context) > 0 && len(b.Camera.Context) > 0 && a.Camera.Context[0] == b.Camera.Context[0]
}

type Fault struct {
	At     time.Duration
	Moment string
	Rule   string
	Detail string
}

func (f Fault) String() string {
	return fmt.Sprintf("%.2fs %s: %s: %s", f.At.Seconds(), f.Moment, f.Rule, f.Detail)
}

const (
	RuleTargetOutsideContext = "a hand's target outside its moment's context"
	RuleZoomInsideShot       = "the zoom changed inside a shot"
	RuleContextCut           = "the shot's zoom can't show the moment's context whole"
	RuleHandAtEdge           = "a hand's target too near the view's edge to draw it whole"
)

func (p *Player) fault(rule, detail string, args ...any) {
	p.faults = append(p.faults, Fault{At: p.t, Moment: p.ks[p.i].Name, Rule: rule, Detail: fmt.Sprintf(detail, args...)})
}

func (p *Player) Faults() []Fault { return p.faults }

func (p *Player) Shot() int { return p.shots[p.i] }

func (p *Player) inContext(k Keyframe, t scene.Target) bool {
	if len(k.Camera.Context) == 0 {
		return true
	}
	a, ok := p.s.anchor(t)
	if !ok {
		return true
	}
	u := p.contextOf(k)
	return Centre(a).Round().In(u.Inset(-2))
}
