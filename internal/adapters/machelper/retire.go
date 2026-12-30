package machelper

import (
	"fmt"
	"log"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
)

var (
	retireAnswerWait = 2 * time.Hour
	retireRestWait   = 10 * time.Second
)

var retiredExit = os.Exit

var reapExec = func(program string, argv []string) error {
	return syscall.Exec(program, argv, os.Environ())
}

func ReapArgs(exits string, children map[int]string) []string {
	args := []string{"--reap", exits}
	for _, pid := range slices.Sorted(maps.Keys(children)) {
		args = append(args, strconv.Itoa(pid)+"="+children[pid])
	}
	return args
}

func ParseReap(args []string) (map[int]string, error) {
	out := map[int]string{}
	for _, a := range args {
		pidText, term, ok := strings.Cut(a, "=")
		pid, err := strconv.Atoi(pidText)
		if !ok || err != nil || pid <= 0 || term == "" {
			return nil, fmt.Errorf("%q is no pid=terminal", a)
		}
		out[pid] = term
	}
	return out, nil
}

func (r *relay) letGoHanded() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for len(r.held) > 0 {
		r.dropHeld(len(r.held) - 1)
	}
}

func (o Options) retired(rl *relay) func(children map[int]string, exits string) {
	return func(children map[int]string, exits string) {
		rl.letGoHanded()
		rl.lid.retire()
		if rl.desk != nil {
			rl.desk.retire()
		}
		start := time.Now()
		ended, streaming := rl.answersEnded(retireAnswerWait)
		if o.Log != nil {
			if ended {
				o.Log.Printf("bento's helper %d, retired: the model's answers it streamed ended in %s", os.Getpid(), time.Since(start).Round(time.Millisecond))
			} else {
				o.Log.Printf("bento's helper %d, retired: model answers still streaming after %s, terminals %s: becoming the reaper cuts them", os.Getpid(), retireAnswerWait, strings.Join(streaming, ", "))
			}
		}
		if !rl.waitIdle(retireRestWait) && o.Log != nil {
			o.Log.Printf("bento's helper %d, retired: %d connections that are no model answer (tunnels, deliveries) still open: becoming the reaper ends them", os.Getpid(), rl.passingNow())
		}
		if len(children) == 0 {
			if o.Log != nil {
				o.Log.Printf("bento's helper %d, retired: no program of its own left, ending", os.Getpid())
			}
			retiredExit(0)
			return
		}
		if o.Log != nil {
			o.Log.Printf("bento's helper %d, retired: reaping the %d programs it started", os.Getpid(), len(children))
		}
		argv := slices.Concat([]string{o.Program}, o.Args, ReapArgs(exits, children))
		if err := reapExec(o.Program, argv); err != nil && o.Log != nil {
			o.Log.Printf("bento's helper %d, retired: the reaper didn't start (%v): ending", os.Getpid(), err)
		}
		retiredExit(0)
	}
}

func ReapCommand(exits string, args []string, lg *log.Logger) int {
	children, err := ParseReap(args)
	if err != nil {
		lg.Printf("bento's helper's reaper: %v", err)
		return 2
	}
	lg.Printf("bento's helper's reaper %d: waiting for %d programs", os.Getpid(), len(children))
	remenvserver.Reap(exits, children, lg)
	lg.Printf("bento's helper's reaper %d: every program it waited for ended", os.Getpid())
	return 0
}
