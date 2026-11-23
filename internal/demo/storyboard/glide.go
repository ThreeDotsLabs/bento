package storyboard

import "time"

type glide struct {
	on       bool
	from, by [3]float64
	start    time.Duration
	dur      time.Duration
}

func glideFrom(cx, cy, z *spring, start, dur time.Duration) glide {
	g := glide{on: true, start: start, dur: dur}
	for i, s := range []*spring{cx, cy, z} {
		g.from[i], g.by[i] = s.x, s.target-s.x
	}
	return g
}

func (g glide) to(cam camera) bool {
	end := func(i int) float64 { return g.from[i] + g.by[i] }
	return abs64(end(0)-float64(cam.c.X)) < 0.5 && abs64(end(1)-float64(cam.c.Y)) < 0.5 && abs64(end(2)-float64(cam.z)) < 1e-4
}

func (g *glide) at(t time.Duration, cx, cy, z *spring) {
	u := float64(t-g.start) / float64(g.dur)
	ss := []*spring{cx, cy, z}
	if u >= 1 {
		for _, s := range ss {
			s.rest()
		}
		g.on = false
		return
	}
	u = max(u, 0)
	pos, vel := smootherstep(u)
	for i, s := range ss {
		s.x = g.from[i] + g.by[i]*pos
		s.v = g.by[i] * vel / g.dur.Seconds()
	}
}

func smootherstep(u float64) (pos, slope float64) {
	return u * u * u * (u*(6*u-15) + 10), 30 * u * u * (1 - u) * (1 - u)
}

func abs64(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
