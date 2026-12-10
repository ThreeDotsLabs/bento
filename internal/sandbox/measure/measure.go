package measure

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	WatermillURL = "https://github.com/ThreeDotsLabs/watermill"
	WatermillTag = "v1.5.3"
)

type Step string

const (
	Start           Step = "start"
	NewPrograms     Step = "new-programs"
	SmallFiles      Step = "small-files"
	SmallFilesCache Step = "small-files-cache"
	Build           Step = "build"
	Tests           Step = "tests"
	Git             Step = "git"
	Search          Step = "search"
	Memory          Step = "memory"
	DinDRun         Step = "dind-run"
	DinDBuild       Step = "dind-build"
)

var Steps = []Step{Start, NewPrograms, SmallFiles, SmallFilesCache, Build, Tests, Git, Search, Memory, DinDRun, DinDBuild}

var Labels = map[Step]string{
	Start:           "Until an agent can work",
	NewPrograms:     "New programs (first run of each)",
	SmallFiles:      "5,000 small files in the worktree",
	SmallFilesCache: "5,000 small files in a cache",
	Build:           "Build (watermill, cold)",
	Tests:           "Tests after an edit",
	Git:             "git status on this repository",
	Search:          "Search this repository",
	Memory:          "Memory per agent",
	DinDRun:         "Docker-in-Docker run",
	DinDBuild:       "Docker-in-Docker build",
}

const Rounds = 3

type Run struct {
	Step  Step
	Type  core.SandboxType
	Round int
}

func Order(types []core.SandboxType, steps []Step) []Run {
	var out []Run
	for _, s := range steps {
		for r := 0; r < Rounds; r++ {
			for i := range types {
				out = append(out, Run{Step: s, Type: types[(i+r)%len(types)], Round: r})
			}
		}
	}
	return out
}

type Result struct {
	Value    float64 `json:"value"`
	Skipped  string  `json:"skipped,omitempty"`
	Failed   string  `json:"failed,omitempty"`
	Check    float64 `json:"check,omitempty"`
	Programs int     `json:"programs,omitempty"`
	Output   string  `json:"output,omitempty"`
}

type Sample struct {
	Run
	Result
}

type Summary = core.MeasureSummary

func Summarize(samples []Sample) []Summary {
	type key struct {
		s Step
		t core.SandboxType
	}
	firsts := map[key]float64{}
	rest := map[key][]float64{}
	checks := map[key][]float64{}
	programs := map[key]int{}
	gone := map[key]Result{}
	var order []key
	for _, s := range samples {
		k := key{s.Step, s.Type}
		if _, ok := firsts[k]; !ok {
			if _, ok := gone[k]; !ok {
				order = append(order, k)
			}
		}
		if s.Skipped != "" || s.Failed != "" {
			gone[k] = s.Result
			continue
		}
		programs[k] = max(programs[k], s.Programs)
		if s.Round == 0 {
			firsts[k] = s.Value
			continue
		}
		rest[k] = append(rest[k], s.Value)
		checks[k] = append(checks[k], s.Check)
	}
	var out []Summary
	for _, k := range order {
		sum := Summary{Step: string(k.s), Type: k.t, First: firsts[k], Median: median(rest[k]), Skipped: gone[k].Skipped, Failed: gone[k].Failed, Output: gone[k].Output,
			Check: median(checks[k]), Programs: programs[k], Spread: spread(rest[k])}
		if sum.Median == 0 && sum.Ran() {
			sum.Median = sum.First
		}
		out = append(out, sum)
	}
	return out
}

func spread(v []float64) float64 {
	m := median(v)
	if len(v) < 2 || m <= 0 {
		return 0
	}
	lo, hi := v[0], v[0]
	for _, x := range v {
		lo, hi = min(lo, x), max(hi, x)
	}
	return (hi - lo) / m
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func Say(step Step, base, v float64) string {
	switch step {
	case Start:
		return "ready in " + Seconds(v)
	case Memory:
		return megabytes(v)
	}
	return Compare(base, v)
}

func Format(step Step, v float64) string {
	if step == Memory {
		return megabytes(v)
	}
	return Seconds(v)
}

func megabytes(v float64) string {
	if v < 0.5 {
		return "none"
	}
	return fmt.Sprintf("%.0f MB", v)
}

func Compare(base, v float64) string {
	if base <= 0 || v <= 0 {
		return ""
	}
	r := v / base
	switch {
	case r >= 1/1.1 && r <= 1.1:
		return "same speed"
	case r > 1.1 && r <= 1.5:
		return "slightly slower (" + times(r) + ")"
	case r > 1.5:
		return times(r) + " slower"
	case 1/r <= 1.5:
		return "slightly faster (" + times(1/r) + ")"
	}
	return times(1/r) + " faster"
}

func times(r float64) string {
	if r >= 3 {
		return strconv.Itoa(int(math.Round(r))) + "×"
	}
	s := strconv.FormatFloat(math.Round(r*10)/10, 'f', 1, 64)
	return strings.TrimSuffix(s, ".0") + "×"
}

func Seconds(s float64) string {
	switch {
	case s <= 0:
		return "—"
	case s < 1:
		return fmt.Sprintf("%.0f ms", s*1000)
	case s < 10:
		return fmt.Sprintf("%.1f s", s)
	}
	return fmt.Sprintf("%.0f s", s)
}

type Measurement = core.SandboxMeasurement

type State struct {
	Running   bool
	Preparing string
	Current   string
	Done      int
	Total     int
	Load      float64
	CPUs      int
	Types     []core.SandboxType
	Samples   []Sample
	Started   time.Time
	Problem   string
	Cancelled bool
	Auto      bool
	Stopped   string
	Waiting   bool
}
