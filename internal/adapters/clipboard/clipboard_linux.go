package clipboard

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

type System struct{}

type clipboard interface {
	types(ctx context.Context) []string
	read(ctx context.Context, typ string) []byte
	writeText(ctx context.Context, text string) error
	write(ctx context.Context, typ string, data string) error
}

type wayland struct{}

func (wayland) types(ctx context.Context) []string {
	return lines(run(ctx, nil, "wl-paste", "--list-types"))
}
func (wayland) read(ctx context.Context, typ string) []byte {
	return run(ctx, nil, "wl-paste", "--no-newline", "--type", typ)
}
func (wayland) writeText(ctx context.Context, text string) error {
	return copyWith(ctx, text, "wl-copy")
}
func (wayland) write(ctx context.Context, typ, data string) error {
	return copyWith(ctx, data, "wl-copy", "--type", typ)
}

type x11 struct{}

func (x11) types(ctx context.Context) []string {
	return lines(run(ctx, nil, "xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"))
}
func (x11) read(ctx context.Context, typ string) []byte {
	return run(ctx, nil, "xclip", "-selection", "clipboard", "-t", typ, "-o")
}
func (x11) writeText(ctx context.Context, text string) error {
	return copyWith(ctx, text, "xclip", "-selection", "clipboard", "-i")
}
func (x11) write(ctx context.Context, typ, data string) error {
	return copyWith(ctx, data, "xclip", "-selection", "clipboard", "-t", typ, "-i")
}

func session() clipboard {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("wl-paste"); err == nil {
			return wayland{}
		}
	}
	if os.Getenv("DISPLAY") != "" {
		if _, err := exec.LookPath("xclip"); err == nil {
			return x11{}
		}
	}
	return nil
}

func (System) Missing() string {
	if session() != nil {
		return ""
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return "Nothing was copied: bento runs in no desktop session (no WAYLAND_DISPLAY or DISPLAY)."
	}
	return "Nothing was copied: install wl-clipboard or xclip."
}

const wait = 2 * time.Second

func (System) Images() [][]byte {
	c := session()
	if c == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	for _, t := range c.types(ctx) {
		if t == "image/png" {
			if b := c.read(ctx, t); len(b) > 0 {
				return [][]byte{b}
			}
		}
	}
	return nil
}

func (System) Files() []string {
	c := session()
	if c == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	has := false
	for _, t := range c.types(ctx) {
		has = has || t == "text/uri-list"
	}
	if !has {
		return nil
	}
	var out []string
	for _, l := range lines(c.read(ctx, "text/uri-list")) {
		if strings.HasPrefix(l, "#") {
			continue
		}
		u, err := url.Parse(l)
		if err != nil || u.Scheme != "file" || u.Path == "" {
			continue
		}
		out = append(out, u.Path)
	}
	return out
}

var writes atomic.Int64

func (System) SetFiles(paths []string, _ string) int {
	if c := session(); c != nil {
		var b strings.Builder
		for _, p := range paths {
			b.WriteString((&url.URL{Scheme: "file", Path: p}).String() + "\r\n")
		}
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		keepFailure(c.write(ctx, "text/uri-list", b.String()))
	}
	return int(writes.Add(1))
}

func (System) ChangeCount() int { return int(writes.Load()) }

func (System) SetText(text string) {
	writes.Add(1)
	if c := session(); c != nil {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		keepFailure(c.writeText(ctx, text))
	}
}

var failed atomic.Value

func keepFailure(err error) {
	why := ""
	if err != nil {
		why = err.Error()
	}
	failed.Store(why)
}

func (System) CopyFailed() string {
	why, _ := failed.Load().(string)
	return why
}

func copyWith(ctx context.Context, data, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if why := said.Why(stderr.String()); why != "" {
		return errors.New("Couldn't copy. " + name + " said: " + why)
	}
	how := said.Of(err)
	if rest, ok := strings.CutPrefix(how, "it "); ok {
		return errors.New("Couldn't copy. " + name + " " + rest + " and said nothing.")
	}
	return errors.New("Couldn't copy: " + how + ".")
}

func run(ctx context.Context, stdin *strings.Reader, name string, args ...string) []byte {
	cmd := exec.CommandContext(ctx, name, args...)
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil
	}
	return out.Bytes()
}

func lines(b []byte) []string {
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
