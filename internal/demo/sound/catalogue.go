package sound

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"
)

//go:embed assets/*.mp3 assets/lines.json
var assets embed.FS

func Asset(file string) ([]byte, error) { return assets.ReadFile("assets/" + file) }

type Track struct {
	Name, File             string
	Length                 time.Duration
	LoopEnd                time.Duration
	Bar, Beat              time.Duration
	Ending, EndFade, Heard time.Duration
	GainDB                 float64
}

func (t Track) Gain() float64 { return math.Pow(10, t.GainDB/20) }

type Effect struct {
	Name, File string
	Gain       float64
	Dip        float64
	DipFor     time.Duration
}

type Line struct {
	Name, File, Text string
	Keyframe         string
	Offset           time.Duration
	Duration         time.Duration
	Words            []Word
}

type Word struct {
	Text       string
	Start, End time.Duration
}

const (
	Gagaku       = "gagaku"
	ShamisenTrap = "shamisen-trap"
	Jaan         = "jaan"
	Taiko        = "taiko"
)

const musicDown = 0.7943

const bar140 = 4 * 60 * time.Second / 140

var Tracks = []Track{
	{
		Name: Gagaku, File: "gagaku.mp3", Length: 30040 * time.Millisecond,
		Ending: 27 * time.Second, EndFade: 250 * time.Millisecond, Heard: 1400 * time.Millisecond, GainDB: -2,
	},
	{
		Name: ShamisenTrap, File: "shamisen-trap.mp3", Length: 30040 * time.Millisecond,
		LoopEnd: 16 * bar140, Bar: bar140, Beat: bar140 / 4, Ending: 16 * bar140, GainDB: -7,
	},
}

var Effects = []Effect{
	{
		Name: Jaan, File: "jaan.mp3", Gain: 0.07 * musicDown, Dip: 0.8, DipFor: time.Second,
	},
	{
		Name: Taiko, File: "taiko.mp3", Gain: 2.0 * musicDown,
	},
}

func TrackOf(name string) (Track, bool) {
	for _, t := range Tracks {
		if t.Name == name {
			return t, true
		}
	}
	return Track{}, false
}

func EffectOf(name string) (Effect, bool) {
	for _, e := range Effects {
		if e.Name == name {
			return e, true
		}
	}
	return Effect{}, false
}

func LineOf(name string) (Line, bool) {
	for _, l := range Lines() {
		if l.Name == name {
			return l, true
		}
	}
	return Line{}, false
}

func (l Line) WordEnd(word string) (time.Duration, bool) {
	for _, w := range l.Words {
		if w.Text == word {
			return w.End, true
		}
	}
	return 0, false
}

func (l Line) Spoken() time.Duration {
	if len(l.Words) == 0 {
		return l.Duration
	}
	return l.Words[len(l.Words)-1].End
}

type linesFile struct {
	Lines []lineJSON `json:"lines"`
}

type lineJSON struct {
	ID       string   `json:"id"`
	Keyframe string   `json:"keyframe"`
	Offset   float64  `json:"offset"`
	Text     string   `json:"text"`
	File     string   `json:"file"`
	Duration float64  `json:"duration"`
	Words    [][3]any `json:"words"`
}

var (
	linesOnce  sync.Once
	lines      []Line
	linesError error
)

func Lines() []Line {
	loadLines()
	return lines
}

func LinesError() error {
	loadLines()
	return linesError
}

func loadLines() {
	linesOnce.Do(func() {
		b, err := Asset("lines.json")
		if err != nil {
			linesError = err
			return
		}
		lines, linesError = parseLines(b)
	})
}

func parseLines(b []byte) ([]Line, error) {
	var f linesFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("lines.json: %w", err)
	}
	var out []Line
	for _, l := range f.Lines {
		line := Line{Name: l.ID, File: l.File, Text: l.Text, Keyframe: l.Keyframe, Offset: seconds(l.Offset), Duration: seconds(l.Duration)}
		for _, w := range l.Words {
			text, ok := w[0].(string)
			start, ok1 := w[1].(float64)
			end, ok2 := w[2].(float64)
			if !ok || !ok1 || !ok2 {
				return nil, fmt.Errorf("lines.json: %s: a word is not [text, start, end]: %v", l.ID, w)
			}
			line.Words = append(line.Words, Word{Text: text, Start: seconds(start), End: seconds(end)})
		}
		out = append(out, line)
	}
	return out, nil
}

func seconds(s float64) time.Duration { return time.Duration(s*1000+0.5) * time.Millisecond }
