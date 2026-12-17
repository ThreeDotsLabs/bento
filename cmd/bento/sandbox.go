package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/measure"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe/attempt"
)

func sandboxAttach(args []string) int {
	fs := flag.NewFlagSet("sandbox-attach", flag.ContinueOnError)
	endpoint := fs.String("endpoint", "", "the engine's endpoint")
	id := fs.String("container", "", "the container")
	endWith := fs.Bool("end-with-terminal", false, "remove the container when the terminal hangs up (an agent Bento's daemon keeps)")
	pane := fs.String("pane", "", "the pane whose sidecars go with it")
	if err := fs.Parse(args); err != nil || *endpoint == "" || *id == "" {
		fmt.Fprintln(os.Stderr, "usage: bento sandbox-attach --endpoint unix:///… --container ID [--end-with-terminal --pane ID]")
		return 2
	}
	raiseThreads(context.Background())
	if *endWith {
		endWithTerminal(*endpoint, *id, *pane)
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
	code, err := docker.Bridge(context.Background(), *endpoint, *id, os.Stdin, os.Stdout, sizes, bridgeNotes(*id, *pane))
	if err != nil {
		if restore != nil {
			restore()
		}
		fmt.Fprint(os.Stderr, launchnote.Note{Kind: launchnote.KindFailed, Cause: launchnote.CauseAttach, Line: "attaching to the sandbox: " + err.Error()}.String())
		fmt.Fprint(os.Stderr, "\r\nbento: this tab's connection to its sandbox ended.\r\n")
		if code == 0 {
			code = 1
		}
	}
	return code
}

func endWithTerminal(endpoint, id, pane string) {
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP, syscall.SIGTERM)
	crash.Go("ending the container with its terminal", func() {
		<-hup
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		if d, err := docker.Dial(endpoint); err == nil {
			_ = sandbox.EndWithItsTerminal(ctx, d, id, pane)
			_ = d.Close()
		}
		os.Exit(129)
	})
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

const bridgeLogMax = 4 << 20

func bridgeNotes(container, pane string) func(format string, args ...any) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	path := osdirs.Log(home, "sandbox-attach.log")
	var mu sync.Mutex
	return func(format string, args ...any) {
		mu.Lock()
		defer mu.Unlock()
		if st, err := os.Stat(path); err == nil && st.Size() > bridgeLogMax {
			return
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
		if err != nil {
			return
		}
		defer f.Close()
		short := container
		if len(short) > 12 {
			short = short[:12]
		}
		fmt.Fprintf(f, "%s container %s pane %s: %s\n", time.Now().Format("2006/01/02 15:04:05.000"), short, pane, fmt.Sprintf(format, args...))
	}
}
