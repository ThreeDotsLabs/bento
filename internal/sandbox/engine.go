package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

type Engine interface {
	Endpoint() string
	ImageExists(ctx context.Context, ref string) (bool, error)
	ImageConfig(ctx context.Context, ref string) (ImageConfig, error)
	Build(ctx context.Context, b BuildRequest, progress func(string)) error
	Pull(ctx context.Context, ref, platform string, progress func(string)) error
	Tag(ctx context.Context, source, target string) error
	EnsureVolume(ctx context.Context, name string, labels map[string]string) (created bool, err error)
	HasVolume(ctx context.Context, name string) (bool, error)
	ReadVolume(ctx context.Context, volume, image string) (io.ReadCloser, error)
	WriteVolume(ctx context.Context, volume, image string, archive io.Reader) error
	RunOnce(ctx context.Context, r OneShot) (exit int, output string, err error)
	RunDetached(ctx context.Context, r OneShot) (id string, err error)
	Create(ctx context.Context, name string, p Plan, size TermSize) (id string, err error)
	Start(ctx context.Context, id string) error
	Inspect(ctx context.Context, id string) (ContainerState, error)
	Stop(ctx context.Context, id string, timeout time.Duration) error
	Remove(ctx context.Context, id string) error
	List(ctx context.Context, labels map[string]string) ([]Container, error)
	Exec(ctx context.Context, id, user string, cmd []string) (exit int, output string, err error)
	ExecPipe(ctx context.Context, id, user string, cmd []string) (io.ReadWriteCloser, error)
	DiskUsage(ctx context.Context) (Disk, error)
	RemoveImage(ctx context.Context, ref string) error
	RemoveVolume(ctx context.Context, name string) error
	DiskSummary(ctx context.Context) (DiskSummary, error)
	Prune(ctx context.Context) (freed int64, err error)
	Memory(ctx context.Context, id string) (int64, error)
	Wait(ctx context.Context, id string) (int, error)
	Logs(ctx context.Context, id string) (string, error)
}

var ErrNoContainer = errors.New("no such container")

const VolumeArchiveDir = "bento-volume"

type DiskSummary struct {
	Images, Volumes, Containers, BuildCache DiskPart
}

type DiskPart struct {
	Count, Active     int64
	Size, Reclaimable int64
}

func (d DiskSummary) Reclaimable() int64 {
	return d.Images.Reclaimable + d.Volumes.Reclaimable + d.Containers.Reclaimable + d.BuildCache.Reclaimable
}

type Disk struct {
	Images     []DiskImage
	Volumes    []DiskVolume
	Containers []Container
}

type DiskImage struct {
	ID      string
	Tags    []string
	Labels  map[string]string
	Size    int64
	Created time.Time
}

type DiskVolume struct {
	Name   string
	Labels map[string]string
	Size   int64
}

type TermSize struct{ Cols, Rows int }

type ImageConfig struct {
	ID         string
	User       string
	WorkingDir string
	Env        []string
	OS, Arch   string
	Labels     map[string]string
}

type BuildRequest struct {
	Tag        string
	Context    io.Reader
	Dockerfile string
	Args       map[string]string
	Labels     map[string]string
	NoCache    bool
}

type OneShot struct {
	Image      string
	User       string
	Entrypoint []string
	Cmd        []string
	Mounts     []Mount
	Env        []string
	Labels     map[string]string
	Network    string
	CapAdd     []string
	Platform   string
}

func (o OneShot) Described() string {
	var b strings.Builder
	line := func(what, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%-9s%s\n", what+":", v)
		}
	}
	line("image", o.Image)
	line("user", o.User)
	line("command", strings.Join(append(slices.Clone(o.Entrypoint), o.Cmd...), " "))
	for _, m := range o.Mounts {
		v := string(m.Kind) + " " + m.Source + " at " + m.Target
		if m.ReadOnly {
			v += ", read-only"
		}
		if m.Why != "" {
			v += " (" + m.Why + ")"
		}
		line("mount", v)
	}
	line("network", o.Network)
	line("platform", o.Platform)
	return b.String()
}

type ContainerState struct {
	ID       string
	Running  bool
	ExitCode int
	Ports    map[int]int
	Labels   map[string]string
}

type Container struct {
	ID      string
	Name    string
	Image   string
	Running bool
	Labels  map[string]string
}

type Boot struct {
	Kind             string            `json:"kind"`
	Env              map[string]string `json:"env,omitempty"`
	Files            []BootFile        `json:"files,omitempty"`
	Home             BootHome          `json:"home"`
	Agent            BootAgent         `json:"agent"`
	Setup            []string          `json:"setup,omitempty"`
	Shell            []string          `json:"shell,omitempty"`
	ShellIntegration bool              `json:"shellIntegration,omitempty"`
	Verify           *probe.Request    `json:"verify,omitempty"`
	OwnClaude        bool              `json:"ownClaude,omitempty"`
	Root             bool              `json:"root,omitempty"`
}

type BootFile struct {
	Path    string `json:"path"`
	Mode    uint32 `json:"mode"`
	Content string `json:"content"`
}

type BootHome struct {
	Mode       string `json:"mode"`
	Settings   string `json:"settings,omitempty"`
	ClaudeJSON string `json:"claudeJson,omitempty"`
	StripHooks string `json:"stripHooks,omitempty"`
}

const CommandAgent = "command"

type BootAgent struct {
	Kind           string   `json:"kind,omitempty"`
	Controlled     bool     `json:"controlled,omitempty"`
	KeepControl    bool     `json:"keepControl,omitempty"`
	Mode           string   `json:"mode,omitempty"`
	MCPConfig      string   `json:"mcpConfig,omitempty"`
	ToolsURL       string   `json:"toolsUrl,omitempty"`
	AskMCP         []string `json:"askMcp,omitempty"`
	DenyMCP        []string `json:"denyMcp,omitempty"`
	Argv           []string `json:"argv"`
	Flags          []string `json:"flags,omitempty"`
	SessionID      string   `json:"sessionId"`
	Resume         bool     `json:"resume,omitempty"`
	MustResume     bool     `json:"mustResume,omitempty"`
	ForkFrom       string   `json:"forkFrom,omitempty"`
	FormerProjects string   `json:"formerProjects,omitempty"`
}

type Whoami struct {
	User string `json:"user"`
	UID  int    `json:"uid"`
	GID  int    `json:"gid"`
	Home string `json:"home"`
	Musl bool   `json:"musl"`
	Arch string `json:"arch"`
}

type ServiceStatus struct {
	Name    string
	Started time.Time
	Running bool
	Up      bool
	Code    int
	NoCode  bool
	Log     string
}
