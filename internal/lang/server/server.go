package server

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
)

type Env struct {
	Files     files.FS
	PATH      string
	DataDir   string
	Home      string
	GoVersion string
	Lookup    func(name string) (string, error)
	Environ   []string
}

func (e Env) LookPath(name string) (string, error) {
	if e.Lookup != nil {
		return e.Lookup(name)
	}
	for _, dir := range filepath.SplitList(e.PATH) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if st, err := e.Files.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

func (e Env) CommandEnv() []string {
	if e.Environ != nil {
		return e.Environ
	}
	out := make([]string, 0, len(e.Files.Environ())+1)
	for _, kv := range e.Files.Environ() {
		if !strings.HasPrefix(kv, "PATH=") {
			out = append(out, kv)
		}
	}
	if e.PATH != "" {
		out = append(out, "PATH="+e.PATH)
	} else if p, ok := e.Files.LookupEnv("PATH"); ok {
		out = append(out, "PATH="+p)
	}
	return out
}

type Binary struct {
	Path     string
	Version  string
	BuildGo  string
	Managed  bool
	Outdated bool
	Reason   string
	Env      []string
	Where    string
	Runtime  string
	Data     string
	Newer    string
}

var ErrNotFound = errors.New("language server not found")

type Missing struct {
	Note    string
	Version string
}

func (m *Missing) Error() string        { return ErrNotFound.Error() }
func (m *Missing) Is(target error) bool { return target == ErrNotFound }

type Needs struct {
	How     string
	What    string
	Short   string
	Found   string
	Command string
	Button  string
}

func (n *Needs) Error() string { return "needs " + n.What + ": " + n.Found }

type DownloadError struct{ Err error }

func (e *DownloadError) Error() string { return e.Err.Error() }
func (e *DownloadError) Unwrap() error { return e.Err }

var ErrHashMismatch = errors.New("the download isn't the file bento pinned (its SHA-256 differs); nothing was installed")

type Capabilities struct {
	ImplementationUpwards bool
	TypeHierarchy         bool
	SemanticTokens        bool
}

type Adapter interface {
	Name() string
	Locate(ctx context.Context, env Env) (Binary, error)
	Install(ctx context.Context, env Env, progress func(string)) (Binary, error)
	Command(bin Binary, rootDir string) *exec.Cmd
	InitializationOptions() any
	Settings() any
	Capabilities() Capabilities
	WatchGlobs() []string
}

type RuntimeKind string

const (
	Java   RuntimeKind = "java"
	DotNet RuntimeKind = "dotnet"
)

type Runtime struct {
	Kind    RuntimeKind
	Version string
}

func (r Runtime) Title() string {
	if r.Kind == DotNet {
		return ".NET SDK " + r.Version
	}
	return "Java " + r.Version
}

type Fitted struct {
	Adapter Adapter
	Need    *Runtime
	Why     string
	Release *Release
}

type Release struct {
	Version, For, Note string
}

type Fitter interface {
	Fit(ctx context.Context, env Env, rootDir string) Fitted
}

type Starter interface {
	StartFiles() []string
}

type Setup struct {
	Dir           string
	Missing       string
	Name, Command string
}

type Preparer interface {
	Setup(fsys files.FS, root, file string) *Setup
}

type (
	Pinner         interface{ Pinned() string }
	Titler         interface{ Title() string }
	Formatter      interface{ Formatter() string }
	FormatterNoter interface{ FormatterNote() string }
	DocsReader     interface{ ReadDocs(md string) docs.Docs }
	InstallNoter   interface{ InstallNote() string }
	Hinter         interface {
		NothingFoundHint(fsys files.FS, root, where string) string
	}
)
