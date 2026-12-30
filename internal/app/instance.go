package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/procargs"
)

func instanceFile(statePath string) string { return statePath + ".instance" }

type Holder struct {
	Addr  string
	PID   int
	Stamp int64
}

func ThisProcess(addr string) Holder {
	pid := os.Getpid()
	stamp, _ := procargs.Stamp(pid)
	return Holder{Addr: addr, PID: pid, Stamp: stamp}
}

func (h Holder) line() string {
	return h.Addr + " " + strconv.Itoa(h.PID) + " " + strconv.FormatInt(h.Stamp, 10) + "\n"
}

func (h Holder) Line() string { return h.line() }

func parseHolder(b []byte) Holder {
	fields := strings.Fields(string(b))
	var h Holder
	if len(fields) > 0 {
		h.Addr = fields[0]
	}
	if len(fields) > 2 {
		h.PID, _ = strconv.Atoi(fields[1])
		h.Stamp, _ = strconv.ParseInt(fields[2], 10, 64)
	}
	return h
}

type InstanceSilent struct{ PID int }

func (e InstanceSilent) Error() string {
	if e.PID <= 0 {
		return "bento already runs on this state and doesn't answer: quit it first"
	}
	return fmt.Sprintf("bento already runs on this state (pid %d) and doesn't answer: quit it first", e.PID)
}

func ClaimInstance(fsys files.FS, statePath string, me Holder, handover string) (running bool, release func(), err error) {
	return claimInstance(fsys, statePath, me, handover, holderAlive, activate)
}

func claimInstance(fsys files.FS, statePath string, me Holder, handover string, alive func(Holder) bool, answers func(addr string) pinged) (bool, func(), error) {
	path := instanceFile(statePath)
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, nil, fmt.Errorf("claiming instance: %w", err)
	}
	mine := me.line()
	release := func() {
		if b, err := fsys.ReadFile(path); err == nil && string(b) == mine {
			_ = fsys.Remove(path)
		}
	}
	c := claim{fsys: fsys, path: path, alive: alive, answers: answers}
	if handover != "" && c.takeHandover(handover, me, mine) {
		return false, release, nil
	}
	for try := 0; try < 3; try++ {
		err := c.create(path, mine)
		if err == nil {
			return false, release, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return false, nil, err
		}
		held, err := c.read(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, nil, fmt.Errorf("claiming instance: %w", err)
		}
		if !c.gone(held) {
			return c.held(parseHolder(held))
		}
		taking := path + ".taking"
		if err := c.create(taking, mine); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				return false, nil, err
			}
			b, rerr := c.read(taking)
			if errors.Is(rerr, fs.ErrNotExist) {
				continue
			}
			if rerr == nil && c.gone(b) {
				c.removeStill(taking, b)
				continue
			}
			return c.held(parseHolder(b))
		}
		took, err := c.takeOver(held, mine)
		_ = fsys.Remove(taking)
		if err != nil {
			return false, nil, err
		}
		if took {
			return false, release, nil
		}
	}
	b, _ := fsys.ReadFile(path)
	return c.held(parseHolder(b))
}

type claim struct {
	fsys    files.FS
	path    string
	alive   func(Holder) bool
	answers func(addr string) pinged
}

type pinged int

const (
	pingAnswered pinged = iota
	pingNobody
	pingSilent
)

func (c claim) held(h Holder) (bool, func(), error) {
	if h.Addr != "" && c.answers(h.Addr) == pingAnswered {
		return true, func() {}, nil
	}
	return false, nil, InstanceSilent{PID: h.PID}
}

func (c claim) gone(b []byte) bool {
	h := parseHolder(b)
	if h.PID <= 0 {
		return h.Addr == "" || c.answers(h.Addr) == pingNobody
	}
	return !c.alive(h)
}

func (c claim) takeHandover(handover string, me Holder, mine string) bool {
	left := parseHolder([]byte(handover))
	if left.PID != me.PID || left.Stamp != me.Stamp {
		return false
	}
	b, err := c.fsys.ReadFile(c.path)
	if err != nil || string(b) != handover {
		return false
	}
	return c.replace(mine) == nil
}

func (c claim) takeOver(found []byte, mine string) (bool, error) {
	b, err := c.fsys.ReadFile(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		return c.create(c.path, mine) == nil, nil
	}
	if err != nil || !bytes.Equal(b, found) {
		return false, nil
	}
	if err := c.replace(mine); err != nil {
		return false, fmt.Errorf("taking over the claim of a bento that ended: %w", err)
	}
	return true, nil
}

func (c claim) replace(mine string) error {
	tmp, err := c.whole(mine)
	if err != nil {
		return err
	}
	if err := c.fsys.Rename(tmp, c.path); err != nil {
		_ = c.fsys.Remove(tmp)
		return err
	}
	return nil
}

func (c claim) whole(line string) (string, error) {
	f, err := c.fsys.CreateTemp(filepath.Dir(c.path), filepath.Base(c.path)+".new-*")
	if err != nil {
		return "", err
	}
	_, err = f.Write([]byte(line))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = c.fsys.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (c claim) read(p string) ([]byte, error) {
	for wait := 0; ; wait++ {
		b, err := c.fsys.ReadFile(p)
		if err != nil || len(b) > 0 || wait == 50 {
			return b, err
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (c claim) removeStill(p string, held []byte) bool {
	b, err := c.fsys.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil || !bytes.Equal(b, held) {
		return false
	}
	err = c.fsys.Remove(p)
	return err == nil || errors.Is(err, fs.ErrNotExist)
}

func (c claim) create(p, line string) error {
	tmp, err := c.whole(line)
	if err == nil {
		err = c.fsys.Link(tmp, p)
		_ = c.fsys.Remove(tmp)
		if err == nil || errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	f, err := c.fsys.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return err
		}
		return fmt.Errorf("claiming instance: %w", err)
	}
	_, err = f.Write([]byte(line))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = c.fsys.Remove(p)
		return fmt.Errorf("claiming instance: %w", err)
	}
	return nil
}

func holderAlive(h Holder) bool {
	if errors.Is(syscall.Kill(h.PID, 0), syscall.ESRCH) {
		return false
	}
	if h.Stamp == 0 {
		return true
	}
	now, err := procargs.Stamp(h.PID)
	if err != nil {
		return !errors.Is(syscall.Kill(h.PID, 0), syscall.ESRCH)
	}
	return now == h.Stamp
}

func activate(addr string) pinged {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post("http://"+addr+"/activate", "text/plain", nil)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return pingNobody
		}
		return pingSilent
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return pingNobody
	}
	return pingAnswered
}

func AskRestart(fsys files.FS, statePath string) error {
	claim, h, err := runningBento(fsys, statePath)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post("http://"+h.Addr+"/restart", "text/plain", bytes.NewReader(claim))
	if err != nil {
		return fmt.Errorf("asking the running bento to restart: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return errors.New("the running bento is too old to be asked: restart it by hand this once")
	}
	return fmt.Errorf("the running bento refused to restart (%s)", resp.Status)
}

func runningBento(fsys files.FS, statePath string) ([]byte, Holder, error) {
	claim, err := fsys.ReadFile(instanceFile(statePath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Holder{}, fmt.Errorf("%w on %s", ErrNoBento, statePath)
	}
	if errors.Is(err, fs.ErrPermission) {
		return nil, Holder{}, UnreachableError{err}
	}
	if err != nil {
		return nil, Holder{}, fmt.Errorf("finding the running bento: %w", err)
	}
	h := parseHolder(claim)
	if h.Addr == "" || h.PID > 0 && !holderAlive(h) {
		return nil, Holder{}, fmt.Errorf("%w on %s", ErrNoBento, statePath)
	}
	return claim, h, nil
}

var ErrNoBento = errors.New("no bento runs")

var ErrBentoStarting = errors.New("bento is starting")

type UnreachableError struct{ Err error }

func (e UnreachableError) Error() string { return "the running bento didn't answer: " + e.Err.Error() }
func (e UnreachableError) Unwrap() error { return e.Err }

const openWait = 75 * time.Second

func AskOpen(fsys files.FS, statePath, folder string) (agent.OpenReply, error) {
	claim, h, err := runningBento(fsys, statePath)
	if err != nil {
		return agent.OpenReply{}, err
	}
	body, err := json.Marshal(agent.OpenAsk{Claim: string(claim), Folder: folder})
	if err != nil {
		return agent.OpenReply{}, err
	}
	client := &http.Client{Timeout: openWait}
	resp, err := client.Post("http://"+h.Addr+agent.OpenPath, "application/json", bytes.NewReader(body))
	if err != nil {
		return agent.OpenReply{}, UnreachableError{err}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusServiceUnavailable:
		return agent.OpenReply{}, ErrBentoStarting
	case http.StatusNotFound:
		return agent.OpenReply{}, errors.New("the running bento is too old to take a folder. Add it there with New Space…")
	default:
		return agent.OpenReply{}, fmt.Errorf("the running bento refused the folder (%s)", resp.Status)
	}
	var reply agent.OpenReply
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return agent.OpenReply{}, fmt.Errorf("reading the running bento's answer: %w", err)
	}
	return reply, nil
}
