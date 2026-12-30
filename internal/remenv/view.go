package remenv

import (
	"errors"
	"slices"
	"strings"
	"time"
)

type Connecting struct {
	Name              string
	Target            Target
	Running           bool
	Since             time.Time
	Typical, Forecast time.Duration
	Sentence, Output  string
	ChangedKey        *ChangedKeyError
	Problem           string
	Asked             []QuestionKind
}

type Question struct {
	RemEnv string
	Prompt string
	Seq    int
}

type QuestionKind int

const (
	AsksOther QuestionKind = iota
	AsksPassword
	AsksPassphrase
	AsksCode
	AsksHostKey
)

func (q Question) Kind() QuestionKind {
	p := strings.ToLower(q.Prompt)
	if strings.HasPrefix(q.Prompt, "(") {
		switch {
		case strings.Contains(p, "password") || strings.Contains(p, "passphrase"):
			return AsksPassword
		case strings.Contains(p, "code") || strings.Contains(p, "otp") || strings.Contains(p, "token"):
			return AsksCode
		}
		return AsksOther
	}
	switch {
	case strings.Contains(p, "passphrase"):
		return AsksPassphrase
	case strings.Contains(p, "authenticity of host") || strings.Contains(p, "fingerprint") || strings.Contains(p, "(yes/no"):
		return AsksHostKey
	case strings.Contains(p, "password"):
		return AsksPassword
	case strings.Contains(p, "code") || strings.Contains(p, "otp") || strings.Contains(p, "token"):
		return AsksCode
	}
	return AsksOther
}

func (k QuestionKind) Secret() bool { return k == AsksPassword || k == AsksPassphrase }

func WayOf(asked []QuestionKind) string {
	pass, code := false, false
	for _, k := range asked {
		switch k {
		case AsksPassword:
			pass = true
		case AsksCode:
			code = true
		}
	}
	way := "key"
	if pass {
		way = "password"
	}
	if code {
		way += "+code"
	}
	return way
}

type Live struct {
	Reading       bool
	At            time.Time
	Hello         Hello
	Stats         Stats
	Listening     []Listener
	Problem       string
	ProblemOutput string
	Doing         string
	Chore         Chore
	Said          string
	Answer        time.Duration
	Pings         []time.Duration
	Disk          DiskUse
	DiskAt        time.Time
	Loads         []LoadAt
	Up, Down      float64
	Greyed        map[string]string
	UpdateNot     string
	UpdateAgain   time.Time
	UpdateSaid    string
	UpdateWaits   bool
	Agents        []RemEnvAgent
	TakenBack     []TakenMac
	AgentSpaces   map[string]string
	Standing      []Standing
}

type Standing struct {
	Job, Subject string
	Words, Why   string
	At           time.Time
	Closed       bool
}

const (
	JobKeyRead = "key-read"
	JobKeyHand = "key-hand"
)

func (s Standing) Whole() string {
	if s.Why == "" {
		return s.Words
	}
	return s.Words + " " + s.Why
}

func (l Live) Shown() []Standing {
	var out []Standing
	for _, s := range l.Standing {
		if !s.Closed {
			out = append(out, s)
		}
	}
	return out
}

const (
	ControlRemoveDocker = "remove-docker"
	ControlDisk         = "disk"
	ControlTakeBack     = "take-back"
	ControlKeys         = "keys"
	ControlListening    = "listening"
	ControlStats        = "stats"
	ControlAgents       = "agents"
)

type SetupLive struct {
	Sent     Sent
	Progress Progress
	LinesRun bool
	Waiting  LinesWait
	Probe    []ProbeStep
}

type LinesWait struct {
	Lines       *RootLines
	Marks       []LineMark
	Checked     time.Time
	Looking     bool
	LookErr     string
	Next        time.Time
	FailedAt    int
	RootKey     bool
	RootRunning bool
	RootOut     string
	RootErr     string
}

const RootOutKept = 16 << 10

type LoadAt struct {
	At   time.Time
	Load float64
}

const LoadWindow = 10 * time.Minute

const KeptPings = 5

func WithPing(pings []time.Duration, p time.Duration) []time.Duration {
	out := append(append([]time.Duration(nil), pings...), p)
	if len(out) > KeptPings {
		out = out[len(out)-KeptPings:]
	}
	return out
}

func (l Live) Ping() (time.Duration, bool) {
	if len(l.Pings) == 0 {
		return 0, false
	}
	s := slices.Clone(l.Pings)
	slices.Sort(s)
	return s[len(s)/2], true
}

func SlowPing(p time.Duration) bool { return p >= 150*time.Millisecond }

func LowDisk(free int64) bool { return free < 10<<30 }

const OverloadedFor = time.Minute

func Overloaded(loads []LoadAt, cores int) bool {
	if cores <= 0 || len(loads) == 0 {
		return false
	}
	newest := loads[len(loads)-1].At
	for i := len(loads) - 1; i >= 0; i-- {
		if loads[i].Load < float64(cores) {
			return false
		}
		if newest.Sub(loads[i].At) >= OverloadedFor {
			return true
		}
	}
	return false
}

func OverloadedSince(loads []LoadAt, cores int) time.Time {
	if !Overloaded(loads, cores) {
		return time.Time{}
	}
	since := loads[len(loads)-1].At
	for i := len(loads) - 1; i >= 0 && loads[i].Load >= float64(cores); i-- {
		since = loads[i].At
	}
	return since
}

func WithLoad(loads []LoadAt, load LoadAt) []LoadAt {
	cut := load.At.Add(-LoadWindow)
	out := make([]LoadAt, 0, len(loads)+1)
	for _, l := range loads {
		if !l.At.Before(cut) {
			out = append(out, l)
		}
	}
	return append(out, load)
}

type Chore struct {
	Who               string
	Since             time.Time
	Typical, Forecast time.Duration
	Done, Total       int64
	Rate              float64
	Moved             time.Time
	Line              string
	Began             time.Time
	Stops             bool
}

func OutputOf(err error) string {
	var ce *ConnectError
	var f *Failed
	switch {
	case errors.As(err, &ce):
		return ce.Output
	case errors.As(err, &f):
		return f.Output
	}
	return ""
}
