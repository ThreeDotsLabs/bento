package storyboard

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/demo/sound"
)

func filmSound(more ...sound.Cue) []sound.Cue {
	return append([]sound.Cue{{Do: bed(sound.Gagaku)}}, more...)
}

func bentoSound(more ...sound.Cue) []sound.Cue {
	return append([]sound.Cue{{OnBack: true, Do: bed(sound.ShamisenTrap)}}, more...)
}

func narrate(line string) sound.Cue {
	l, _ := sound.LineOf(line)
	return sound.Cue{At: l.Offset, Says: line, Do: func(s sound.Sound) { s.Say(line) }}
}

var hit = sound.Cue{Do: func(s sound.Sound) { s.Play(sound.Jaan) }}

var keyMoment = sound.Cue{Do: func(s sound.Sound) { s.Play(sound.Taiko) }}

func endBed(d time.Duration) sound.Cue {
	return sound.Cue{At: d, Do: func(s sound.Sound) { s.EndBed() }}
}

const (
	closingLine = "s14-end"
	closingWord = "bento."
)

var closing = sound.Cue{At: lineOffset(closingLine), Says: closingLine, Do: func(s sound.Sound) {
	s.Say(closingLine, sound.OnWord{Word: closingWord, Do: func() { s.EndBed() }})
}}

func lineOffset(line string) time.Duration {
	l, _ := sound.LineOf(line)
	return l.Offset
}

const gagakuEndsBefore = 1200 * time.Millisecond

var (
	lastNoteHeard = trackOf(sound.Gagaku).Heard
	afterLastNote = 350 * time.Millisecond
)

const (
	ownWord    = "own."
	musicIn    = 100 * time.Millisecond
	lastLineIn = 950 * time.Millisecond
)

var thenCameBento = sound.Cue{AfterEnd: true, At: lastNoteHeard + afterLastNote, Says: "n09-bento", Do: func(s sound.Sound) {
	s.Say("n09-bento",
		sound.OnWord{Word: ownWord, After: musicIn, Do: func() { s.Bed(sound.ShamisenTrap) }},
		sound.OnWord{Word: ownWord, After: lastLineIn, Says: "n10-sentence", Do: func() { s.Say("n10-sentence") }})
}}

func bed(track string) func(sound.Sound) {
	return func(s sound.Sound) { s.Bed(track) }
}

func trackOf(name string) sound.Track {
	t, _ := sound.TrackOf(name)
	return t
}
