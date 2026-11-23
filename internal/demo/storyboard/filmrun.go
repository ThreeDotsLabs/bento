package storyboard

import (
	"math"
	"time"
)

type projector struct {
	lamp, flutter float64
	low           float64
	leak          float64
	head          float64
	iris          float64
	steady        bool
	lit           bool
	bento         float64
}

func eased(u float64) float64 { return smooth(clamp01(u)) }

var running = projector{lamp: 1, iris: 1}

type slip struct {
	at, takes time.Duration
	low       float64
}

type burst struct {
	at, rise, fall time.Duration
	peak           float64
}

func (b burst) now(t time.Duration) float64 {
	switch t -= b.at; {
	case t < 0:
		return 0
	case t < b.rise:
		return b.peak * float64(t) / float64(b.rise)
	}
	return b.peak * max(0, 1-float64(t-b.rise)/float64(b.fall))
}

const (
	lampOn      = 100 * time.Millisecond
	lampFrom    = 0.55
	lampUp      = 900 * time.Millisecond
	flutterFor  = 1100 * time.Millisecond
	flutterDeep = 0.36
	HeadFor     = 1800 * time.Millisecond
	StartFor    = lampOn + HeadFor
)

var startSlips = []slip{
	{at: lampOn, takes: 260 * time.Millisecond, low: 0.2},
	{at: 620 * time.Millisecond, takes: 120 * time.Millisecond, low: 0.045},
}

var startLeaks = []burst{
	{at: lampOn, rise: 60 * time.Millisecond, fall: 280 * time.Millisecond, peak: 0.5},
	{at: 520 * time.Millisecond, rise: 80 * time.Millisecond, fall: 300 * time.Millisecond, peak: 0.22},
}

func starting(t time.Duration, still bool) projector {
	if still {
		return projector{lamp: clamp01(float64(t) / float64(ColourFade)), iris: 1, steady: true}
	}
	p := projector{iris: 1}
	if t < lampOn {
		return p
	}
	on := t - lampOn
	p.lamp = lampFrom + (1-lampFrom)*eased(float64(on)/float64(lampUp))
	p.flutter = flutterDeep * math.Pow(1-clamp01(float64(on)/float64(flutterFor)), 1.5)
	p.head = 1 - eased(float64(on)/float64(HeadFor))
	for _, s := range startSlips {
		if t >= s.at {
			u := clamp01(float64(t-s.at) / float64(s.takes))
			p.low = s.low * math.Pow(1-u, 3)
		}
	}
	for _, l := range startLeaks {
		p.leak += l.now(t)
	}
	return p
}

const (
	outSag    = 0.12
	outSagFor = 500 * time.Millisecond
	outFrom   = 520 * time.Millisecond
	OutBy     = 800 * time.Millisecond
	tailFor   = 450 * time.Millisecond
	BentoFrom = 940 * time.Millisecond
	BentoIn   = 350 * time.Millisecond
	outDark   = 870 * time.Millisecond
)

var outDips = []burst{
	{at: 130 * time.Millisecond, rise: 70 * time.Millisecond, fall: 70 * time.Millisecond, peak: 0.45},
	{at: 360 * time.Millisecond, rise: 80 * time.Millisecond, fall: 80 * time.Millisecond, peak: 0.55},
}

func goingOut(t time.Duration, still bool) projector {
	if still {
		return projector{lamp: 1, iris: 1, steady: true, bento: clamp01(float64(t) / float64(ColourFade))}
	}
	q := t / filmFrame * filmFrame
	p := projector{iris: 1, steady: true, lit: true}
	p.lamp = (1 - outSag*eased(float64(q)/float64(outSagFor))) * math.Pow(1-eased(float64(q-outFrom)/float64(OutBy-outFrom)), 1.2)
	for _, d := range outDips {
		p.lamp *= 1 - d.now(q)
	}
	p.head = eased(float64(q) / float64(tailFor))
	p.bento = eased(float64(t-BentoFrom) / float64(BentoIn))
	return p
}
