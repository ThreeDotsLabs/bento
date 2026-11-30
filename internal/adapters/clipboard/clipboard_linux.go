package clipboard

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"
)

type System struct{}

type clipboard interface {
	types(ctx context.Context) []string
	read(ctx context.Context, typ string) []byte
	writeText(ctx context.Context, text string)
}

type wayland struct{}

func (wayland) types(ctx context.Context) []string {
	return lines(run(ctx, nil, "wl-paste", "--list-types"))
}
func (wayland) read(ctx context.Context, typ string) []byte {
	return run(ctx, nil, "wl-paste", "--no-newline", "--type", typ)
}
func (wayland) writeText(ctx context.Context, text string) {
	run(ctx, strings.NewReader(text), "wl-copy")
}

type x11 struct{}

func (x11) types(ctx context.Context) []string {
	return lines(run(ctx, nil, "xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"))
}
func (x11) read(ctx context.Context, typ string) []byte {
	return run(ctx, nil, "xclip", "-selection", "clipboard", "-t", typ, "-o")
}
func (x11) writeText(ctx context.Context, text string) {
	run(ctx, strings.NewReader(text), "xclip", "-selection", "clipboard", "-i")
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

func (System) SetText(text string) {
	if c := session(); c != nil {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		c.writeText(ctx, text)
	}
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
