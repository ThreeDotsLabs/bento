package main

import (
	"bytes"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/hookevent"
	"github.com/ThreeDotsLabs/bento/internal/ptymode"
)

const PasswordWatchCommand = "password-watch"

const passwordEvery = 200 * time.Millisecond

type passwordWatch struct {
	read  func() (on, known bool)
	tell  func(on bool) error
	alive func() bool
	sleep func(time.Duration)
}

func (w passwordWatch) run() {
	told := false
	for w.alive() {
		on, known := w.read()
		on = on && known
		if on != told && w.tell(on) == nil {
			told = on
		}
		if !known {
			break
		}
		w.sleep(passwordEvery)
	}
	if told {
		_ = w.tell(false)
	}
}

func watchPasswordCmd(args []string) error {
	pid, err := strconv.Atoi(firstOr(args, ""))
	if err != nil {
		return err
	}
	hook := os.Getenv("BENTO_HOOK_URL")
	client := &http.Client{Timeout: 2 * time.Second}
	passwordWatch{
		read: func() (bool, bool) { return ptymode.PasswordPrompt(os.Stdin) },
		tell: func(on bool) error {
			word := "off"
			if on {
				word = "on"
			}
			resp, err := client.Post(hook+"/"+hookevent.Password, "text/plain", bytes.NewReader([]byte(word)))
			if err != nil {
				return err
			}
			return resp.Body.Close()
		},
		alive: func() bool { return os.Getppid() == pid },
		sleep: time.Sleep,
	}.run()
	return nil
}

var startPasswordWatch = func(getenv func(string) string) {
	if getenv("BENTO_HOOK_URL") == "" {
		return
	}
	if _, known := ptymode.PasswordPrompt(os.Stdin); !known {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, PasswordWatchCommand, strconv.Itoa(os.Getpid()))
	cmd.Stdin = os.Stdin
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return
	}
	_ = cmd.Process.Release()
}

func firstOr(args []string, def string) string {
	if len(args) == 0 {
		return def
	}
	return args[0]
}
