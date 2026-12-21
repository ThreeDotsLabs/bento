package filepick

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Tool struct {
	Name string
	Path string
}

func FindTool(look func(string) (string, error)) (Tool, bool) {
	for _, name := range []string{"zenity", "kdialog"} {
		if p, err := look(name); err == nil {
			return Tool{Name: name, Path: p}, true
		}
	}
	return Tool{}, false
}

func (t Tool) Args(r Request) []string {
	start := r.Start
	if start != "" && !strings.HasSuffix(start, "/") {
		start += "/"
	}
	if t.Name == "kdialog" {
		var a []string
		if r.Kind == Folder {
			a = []string{"--getexistingdirectory", start}
		} else {
			a = []string{"--getopenfilename", start}
		}
		if r.Title != "" {
			a = append(a, "--title", r.Title)
		}
		return a
	}
	a := []string{"--file-selection"}
	if r.Kind == Folder {
		a = append(a, "--directory")
	}
	if start != "" {
		a = append(a, "--filename="+start)
	}
	if r.Title != "" {
		a = append(a, "--title="+r.Title)
	}
	return a
}

type Linux struct {
	Look func(string) (string, error)
	Run  func(ctx context.Context, path string, args []string) (out string, code int, err error)
}

func (l Linux) tool() (Tool, bool) { return FindTool(l.Look) }

func (l Linux) Why() string {
	if _, ok := l.tool(); ok {
		return ""
	}
	return "No file chooser here: install zenity (or kdialog on KDE)"
}

func (l Linux) Pick(r Request, done func(string, error)) {
	t, ok := l.tool()
	if !ok {
		done("", errors.New(l.Why()))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if r.Stop != nil {
		crash.Go("stopping "+t.Name, func() {
			select {
			case <-r.Stop:
				cancel()
			case <-ctx.Done():
			}
		})
	}
	crash.Go("choosing with "+t.Name, func() {
		defer cancel()
		out, code, err := l.Run(ctx, t.Path, t.Args(r))
		switch {
		case code == 1 || ctx.Err() != nil:
			done("", nil)
		case err != nil:
			done("", errors.New(t.Name+": "+err.Error()))
		default:
			p := strings.TrimRight(out, "\n")
			if p != "" {
				p = filepath.Clean(p)
			}
			done(p, nil)
		}
	})
}
