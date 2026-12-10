package compose

import (
	"bytes"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"go.yaml.in/yaml/v3"
)

type File struct {
	Path     string
	Override string
	Profiles []string
}

func (f File) Dir() string {
	if d := path.Dir(f.Path); d != "." {
		return d
	}
	return ""
}

func (f File) Name() string { return path.Base(f.Path) }

var (
	fileName    = regexp.MustCompile(`^(docker-)?compose([.-][A-Za-z0-9_.-]+)?\.ya?ml$`)
	defaultName = regexp.MustCompile(`^(docker-)?compose\.ya?ml$`)
)

func IsFileName(base string) bool { return fileName.MatchString(base) }

func Candidates(paths []string) []string {
	var out []string
	for _, p := range paths {
		if IsFileName(path.Base(p)) {
			out = append(out, p)
		}
	}
	return out
}

func Find(fsys files.FS, root string, candidates []string) []File {
	var files []File
	have := map[string]bool{}
	for _, p := range candidates {
		p = filepath.ToSlash(p)
		if have[p] || !IsFileName(path.Base(p)) {
			continue
		}
		profiles, ok := read(fsys, filepath.Join(root, filepath.FromSlash(p)))
		if !ok {
			continue
		}
		have[p] = true
		files = append(files, File{Path: p, Profiles: profiles})
	}
	merged := map[string]bool{}
	for i, f := range files {
		base := f.Name()
		if !defaultName.MatchString(base) {
			continue
		}
		prefix := strings.TrimSuffix(strings.TrimSuffix(base, ".yaml"), ".yml")
		for _, ext := range []string{".yml", ".yaml"} {
			o := path.Join(f.Dir(), prefix+".override"+ext)
			profiles, ok := read(fsys, filepath.Join(root, filepath.FromSlash(o)))
			if !ok {
				continue
			}
			files[i].Override = o
			files[i].Profiles = union(f.Profiles, profiles)
			merged[o] = true
			break
		}
	}
	files = slices.DeleteFunc(files, func(f File) bool { return merged[f.Path] })
	slices.SortFunc(files, func(a, b File) int {
		if da, db := strings.Count(a.Path, "/"), strings.Count(b.Path, "/"); da != db {
			return da - db
		}
		return strings.Compare(a.Path, b.Path)
	})
	return files
}

const maxFileSize = 4 << 20

func read(fsys files.FS, file string) (profiles []string, ok bool) {
	st, err := fsys.Stat(file)
	if err != nil || st.IsDir() || st.Size() > maxFileSize {
		return nil, false
	}
	b, err := fsys.ReadFile(file)
	if err != nil {
		return nil, false
	}
	var doc struct {
		Services map[string]struct {
			Profiles []string `yaml:"profiles"`
		} `yaml:"services"`
		Include yaml.Node `yaml:"include"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		for l := range bytes.SplitSeq(b, []byte("\n")) {
			if bytes.HasPrefix(l, []byte("services:")) || bytes.HasPrefix(l, []byte("include:")) {
				return nil, true
			}
		}
		return nil, false
	}
	if doc.Services == nil && doc.Include.IsZero() {
		return nil, false
	}
	for _, s := range doc.Services {
		for _, p := range s.Profiles {
			if ValidProfile(p) {
				profiles = append(profiles, p)
			}
		}
	}
	return union(profiles, nil), true
}

func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) == 0 {
		return nil
	}
	return out
}

type State string

const (
	StateCreated    State = "created"
	StateRunning    State = "running"
	StatePaused     State = "paused"
	StateRestarting State = "restarting"
	StateExited     State = "exited"
	StateRemoving   State = "removing"
	StateDead       State = "dead"
)

type Health string

const (
	HealthStarting  Health = "starting"
	HealthHealthy   Health = "healthy"
	HealthUnhealthy Health = "unhealthy"
)

type Container struct {
	ID          string
	Name        string
	Service     string
	Project     string
	State       State
	Health      Health
	ExitCode    int
	Status      string
	Ports       string
	Image       string
	ConfigFiles []string
}

type Phase int

const (
	PhaseCreated Phase = iota
	PhaseStarting
	PhaseRunning
	PhaseHealthy
	PhaseUnhealthy
	PhaseRestarting
	PhasePaused
	PhaseExited
	PhaseFailed
	PhaseRemoving
)

func (c Container) Phase() Phase {
	switch c.State {
	case StateRunning:
		switch c.Health {
		case HealthStarting:
			return PhaseStarting
		case HealthHealthy:
			return PhaseHealthy
		case HealthUnhealthy:
			return PhaseUnhealthy
		}
		return PhaseRunning
	case StateRestarting:
		return PhaseRestarting
	case StatePaused:
		return PhasePaused
	case StateExited:
		if c.ExitCode != 0 {
			return PhaseFailed
		}
		return PhaseExited
	case StateDead:
		return PhaseFailed
	case StateRemoving:
		return PhaseRemoving
	}
	return PhaseCreated
}

func (c Container) Label() string {
	switch c.Phase() {
	case PhaseStarting:
		return "starting"
	case PhaseRunning:
		return "running"
	case PhaseHealthy:
		return "healthy"
	case PhaseUnhealthy:
		return "unhealthy"
	case PhaseRestarting:
		return "restarting"
	case PhasePaused:
		return "paused"
	case PhaseExited:
		return "exited"
	case PhaseFailed:
		if c.State == StateDead {
			return "dead"
		}
		return "exited " + strconv.Itoa(c.ExitCode)
	case PhaseRemoving:
		return "removing"
	}
	return "created"
}

func (c Container) Up() bool {
	return c.State == StateRunning || c.State == StateRestarting || c.State == StatePaused
}

type Op string

const (
	OpUp      Op = "up"
	OpStop    Op = "stop"
	OpKill    Op = "kill"
	OpDown    Op = "down"
	OpStart   Op = "start"
	OpRestart Op = "restart"
)

var Ops = []Op{OpUp, OpStop, OpKill, OpDown, OpStart, OpRestart}

func (o Op) Doing() string {
	switch o {
	case OpUp:
		return "Starting"
	case OpStop:
		return "Stopping"
	case OpKill:
		return "Killing"
	case OpDown:
		return "Removing"
	case OpStart:
		return "Starting"
	case OpRestart:
		return "Restarting"
	}
	return string(o)
}

type Stack struct {
	File            File
	Profiles        []string
	Containers      []Container
	Op              Op
	Progress        string
	OpSince         time.Time
	ServiceOps      map[string]Op
	ServiceOpsSince map[string]time.Time
}

func (s Stack) Up() bool {
	return slices.ContainsFunc(s.Containers, Container.Up)
}

func (s Stack) Created() bool { return len(s.Containers) > 0 }

type View struct {
	Loaded bool
	Listed bool
	Err    string
	Stacks []Stack
	Hidden int
}
