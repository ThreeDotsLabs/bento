package remenvserver

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const ExitsDirName = "exits"

var exitPoll = 300 * time.Millisecond

var exitGrace = 3 * time.Second

func writeExit(dir, term string, code int) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".exit-")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(strconv.Itoa(code))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(dir, term))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

func readExit(dir, term string) (int, bool) {
	p := filepath.Join(dir, term)
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, false
	}
	code, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0, false
	}
	_ = os.Remove(p)
	return code, true
}

func processGone(pid int) bool {
	return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

func (t *terminal) waitElsewhere() int {
	var goneAt time.Time
	for {
		if code, ok := readExit(t.exitsDir, t.id); ok {
			return code
		}
		if processGone(t.proc.Pid) {
			if goneAt.IsZero() {
				goneAt = time.Now()
			} else if time.Since(goneAt) >= exitGrace {
				return -1
			}
		}
		time.Sleep(exitPoll)
	}
}

func Reap(dir string, terms map[int]string, lg *log.Logger) {
	var wg sync.WaitGroup
	for pid, term := range terms {
		wg.Go(func() {
			code, err := waitChild(pid)
			if err != nil {
				if lg != nil {
					lg.Printf("bento's helper's reaper: terminal %s (process %d): %v", term, pid, err)
				}
				return
			}
			if err := writeExit(dir, term, code); err != nil && lg != nil {
				lg.Printf("bento's helper's reaper: terminal %s's exit code %d: %v", term, code, err)
			}
		})
	}
	wg.Wait()
}

func waitChild(pid int) (int, error) {
	for {
		var ws unix.WaitStatus
		_, err := unix.Wait4(pid, &ws, 0, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if ws.Exited() {
			return ws.ExitStatus(), nil
		}
		return -1, nil
	}
}
