package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe/attempt"
)

func sandboxAttach(args []string) int {
	fs := flag.NewFlagSet("sandbox-attach", flag.ContinueOnError)
	endpoint := fs.String("endpoint", "", "the engine's endpoint")
	id := fs.String("container", "", "the container")
	if err := fs.Parse(args); err != nil || *endpoint == "" || *id == "" {
		fmt.Fprintln(os.Stderr, "usage: bento sandbox-attach --endpoint unix:///… --container ID")
		return 2
	}
	restore, err := rawTerminal(int(os.Stdin.Fd()))
	if err == nil {
		defer restore()
	}
	sizes := make(chan sandbox.TermSize, 4)
	if s, ok := termSize(int(os.Stdin.Fd())); ok {
		sizes <- s
	}
	winch := make(chan os.Signal, 4)
	signal.Notify(winch, syscall.SIGWINCH)
	crash.Go("following the terminal size", func() {
		for range winch {
			if s, ok := termSize(int(os.Stdin.Fd())); ok {
				sizes <- s
			}
		}
	})
	code, err := docker.Bridge(context.Background(), *endpoint, *id, os.Stdin, os.Stdout, sizes)
	if err != nil {
		if restore != nil {
			restore()
		}
		fmt.Fprintf(os.Stderr, "\r\nbento: %v\r\n", err)
		if code == 0 {
			code = 1
		}
	}
	return code
}

func rawTerminal(fd int) (func(), error) {
	old, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return nil, err
	}
	raw := *old
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	raw.Oflag &^= unix.OPOST
	raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cflag &^= unix.CSIZE | unix.PARENB
	raw.Cflag |= unix.CS8
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(fd, setTermios, &raw); err != nil {
		return nil, err
	}
	return func() { _ = unix.IoctlSetTermios(fd, setTermios, old) }, nil
}

func termSize(fd int) (sandbox.TermSize, bool) {
	ws, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 || ws.Row == 0 {
		return sandbox.TermSize{}, false
	}
	return sandbox.TermSize{Cols: int(ws.Col), Rows: int(ws.Row)}, true
}

func sandboxImage() error {
	det := detect.Detect(context.Background(), detect.Options{Files: macFiles})
	e, ok := det.Engine("")
	if !ok {
		return errors.New(det.Problem())
	}
	d, err := docker.Dial(e.Endpoint)
	if err != nil {
		return err
	}
	defer d.Close()
	fmt.Printf("Building %s on %s (%s)\n", image.Tag(), e.Name, e.Endpoint)
	return d.Build(context.Background(), sandbox.BuildRequest{
		Tag: image.Tag(), Context: image.Context(), Dockerfile: "Dockerfile",
		Labels: map[string]string{sandbox.LabelManaged: "true"},
	}, func(line string) { fmt.Println(line) })
}

func measureStep(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: bento measure-step <args as JSON>")
		return 2
	}
	a, err := measure.DecodeArgs(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	fmt.Println(measure.ResultLine(measure.RunStep(context.Background(), a)))
	return 0
}

func verifyRun(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: bento verify-run <request as JSON>")
		return 2
	}
	var r probe.Request
	if err := json.Unmarshal([]byte(args[0]), &r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := attempt.Run(r, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
