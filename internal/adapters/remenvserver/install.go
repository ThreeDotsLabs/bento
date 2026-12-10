package remenvserver

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func Setup(home, program, from, sum string, now time.Time, out io.Writer) error {
	if !validFrom.MatchString(from) {
		return fmt.Errorf("%q is no name of a Mac", from)
	}
	rec, _ := json.Marshal(struct {
		From string    `json:"from"`
		At   time.Time `json:"at"`
	}{from, now.UTC()})
	if err := writeFileWhole(filepath.Join(filepath.Dir(program), remenv.ReceiptName), append(rec, '\n'), 0o600); err != nil {
		return err
	}
	if err := privateDir(StateDir(home)); err != nil {
		return err
	}
	handed, err := handTo(home, program, sum)
	switch {
	case errors.Is(err, errTookOverAndEnded):
		return err
	case errors.Is(err, errRefusedStarting):
		fmt.Fprintln(out, "BNTO:refused=starting")
		return fmt.Errorf("the server that runs kept serving and its agents work on: %w", err)
	case err != nil:
		if terms, ok := streamingTerms(err.Error()); ok {
			fmt.Fprintf(out, "BNTO:refused=streaming %s\n", strings.Join(terms, ","))
		}
		return fmt.Errorf("the server that runs kept serving and its agents work on: %w", err)
	}
	if handed != "" {
		fmt.Fprintf(out, "BNTO:handed=%s\n", handed)
	} else if ended := endOlderFn(home, program, sum); ended != "" {
		fmt.Fprintf(out, "BNTO:ended=%s\n", ended)
	}
	if !hasSystemd() {
		fmt.Fprintln(out, "BNTO:units=none")
		return nil
	}
	units := filepath.Join(home, remenv.UnitDir)
	if err := os.MkdirAll(units, 0o755); err != nil {
		return err
	}
	if err := writeFileWhole(filepath.Join(units, remenv.SocketUnit), []byte(remenv.SocketUnitText), 0o644); err != nil {
		return err
	}
	if err := writeFileWhole(filepath.Join(units, remenv.ServiceUnit), []byte(remenv.ServiceUnitText(program, home)), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", "--now", remenv.SocketUnit}} {
		if b, err := systemctlUser(args...); err != nil {
			return unitsFailed(context.Background(), args, string(b), err, nil)
		}
	}
	fmt.Fprintln(out, "BNTO:units=ok")
	if lingers() {
		fmt.Fprintln(out, "BNTO:linger=on")
		return nil
	}
	b, err := exec.Command("loginctl", "enable-linger").CombinedOutput()
	if err == nil && lingers() {
		_ = writePrivate(filepath.Join(StateDir(home), lingerMark), []byte("bento turned linger on\n"))
		fmt.Fprintln(out, "BNTO:linger=on")
		return nil
	}
	fmt.Fprintf(out, "BNTO:linger=refused %s\n", strings.ReplaceAll(strings.TrimSpace(string(b)), "\n", " "))
	return nil
}

const lingerMark = remenv.LingerMarkName

var validFrom = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,100}$`)

func hasSystemd() bool {
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	return exec.Command("systemctl", "--user", "show-environment").Run() == nil
}

func lingers() bool {
	u, err := user.Current()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join("/var/lib/systemd/linger", u.Username))
	return err == nil
}

var endOlderFn = endOlder

var systemctlUser = func(args ...string) ([]byte, error) {
	return exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
}

func unitsFailed(ctx context.Context, args []string, out string, err error, journal func(context.Context, string) (string, error)) error {
	sentence := "systemd didn't read bento's server's units."
	if len(args) > 0 && args[0] == "enable" {
		sentence = "systemd didn't start bento's server's socket."
	}
	f := remenv.FailedBy(sentence, "systemctl", out, err)
	if len(args) == 0 || args[0] != "enable" {
		return f
	}
	d := DockerPins{}
	if journal != nil {
		d.Journal = func(ctx context.Context, unit string, _ time.Time) (string, error) { return journal(ctx, unit) }
	}
	return d.journalSays(ctx, sentence, remenv.SocketUnit, time.Time{}, f)
}

func endOlder(home, program, sum string) string {
	b, err := os.ReadFile(filepath.Join(StateDir(home), remenv.RunningName))
	if err != nil {
		return ""
	}
	var r Running
	if json.Unmarshal(b, &r) != nil || r.PID <= 1 {
		return ""
	}
	self := revisionOf(program)
	sameBuild := r.Revision == self && (r.SHA256 == "" || r.SHA256 == sum)
	if sameBuild || syscall.Kill(r.PID, 0) != nil {
		return ""
	}
	if hasSystemd() && exec.Command("systemctl", "--user", "is-active", "--quiet", remenv.ServiceUnit).Run() == nil {
		_ = exec.Command("systemctl", "--user", "stop", remenv.ServiceUnit).Run()
	} else if ownBentoServer(procDir, r.PID) {
		_ = syscall.Kill(r.PID, syscall.SIGTERM)
	}
	return strconv.FormatUint(r.Revision, 10)
}

const procDir = "/proc"

func isBentoServer(proc string, pid int) bool {
	b, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "cmdline"))
	if err != nil {
		return false
	}
	args := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
	return len(args) >= 2 && filepath.Base(args[0]) == remenv.ProgramName && args[1] == "serve"
}

func ownBentoServer(proc string, pid int) bool {
	return isBentoServer(proc, pid) && procUID(proc, pid) == os.Getuid()
}

func procUID(proc string, pid int) int {
	b, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "status"))
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(line, "Uid:"); ok {
			if f := strings.Fields(rest); len(f) > 0 {
				if uid, err := strconv.Atoi(f[0]); err == nil {
					return uid
				}
			}
		}
	}
	return -1
}

func bentoServers(proc string) []int {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return nil
	}
	var out []int
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 1 {
			continue
		}
		if ownBentoServer(proc, pid) {
			out = append(out, pid)
		}
	}
	return out
}

func revisionOf(program string) uint64 {
	n, _ := strconv.ParseUint(strings.TrimPrefix(filepath.Base(filepath.Dir(program)), "r"), 10, 64)
	return n
}

func sessionServerDir() string {
	d := sessionServerRoot()
	if _, err := os.Lstat(d); err != nil {
		return ""
	}
	return d
}

var oldStateNames = remenv.OldStateNames

func Uninstall(ctx context.Context, home string, out io.Writer) error {
	var errs []error
	if unlock, err := lockFile(filepath.Join(StateDir(home), startLock)); err == nil {
		defer unlock()
	}
	if hasSystemd() {
		_ = exec.CommandContext(ctx, "systemctl", "--user", "disable", "--now", remenv.SocketUnit, remenv.ServiceUnit).Run()
	}
	for _, u := range []string{remenv.SocketUnit, remenv.ServiceUnit} {
		if err := os.Remove(filepath.Join(home, remenv.UnitDir, u)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if hasSystemd() {
		_ = exec.CommandContext(ctx, "systemctl", "--user", "daemon-reload").Run()
	}
	for _, pid := range bentoServers(procDir) {
		if pid != os.Getpid() {
			_ = syscall.Kill(pid, syscall.SIGTERM)
		}
	}
	if _, err := os.Stat(filepath.Join(StateDir(home), lingerMark)); err == nil {
		_ = exec.CommandContext(ctx, "loginctl", "disable-linger").Run()
	}
	s := &Server{Home: home}
	if b, err := os.ReadFile(filepath.Join(StateDir(home), remenv.InstallIDName)); err == nil {
		if id := strings.TrimSpace(string(b)); len(id) == 32 && isHexID(id) {
			s.installID = id
		}
	}
	agents := filepath.Join(home, remenv.AgentsRoot)
	if _, err := os.Stat(agents); err == nil {
		for _, which := range []string{"account", "machine"} {
			if list, err := s.dockerCmd(ctx, which, "image", "ls", "--format", "{{.Repository}}:{{.Tag}}", "bento-probe").Output(); err == nil {
				if imgs := strings.Fields(string(list)); len(imgs) > 0 {
					_ = s.handBack(ctx, which, imgs[0], agents)
				}
			}
		}
	}
	s.sweepNeverStarted(ctx)
	if s.installID == "" && s.bentosInDocker(ctx) {
		fmt.Fprintf(out, "%s%s \n", remenv.LeftKey, remenv.LeftDockerUnknownInstall)
	}
	for _, which := range []string{"account", "machine"} {
		if s.installID == "" {
			continue
		}
		mine := "label=" + s.installLabel()
		for _, kind := range []string{"label=bento.agent=1", "label=" + oneShotLabel} {
			if ids, err := s.dockerCmd(ctx, which, "ps", "-aq", "--filter", kind, "--filter", mine).Output(); err == nil {
				for _, id := range strings.Fields(string(ids)) {
					_ = s.dockerCmd(ctx, which, "rm", "-f", id).Run()
				}
			}
		}
		if vols, err := s.dockerCmd(ctx, which, "volume", "ls", "-q", "--filter", "label=bento.agent=1", "--filter", mine).Output(); err == nil {
			for _, v := range strings.Fields(string(vols)) {
				_ = s.dockerCmd(ctx, which, "volume", "rm", v).Run()
			}
		}
		if imgs, err := s.dockerCmd(ctx, which, "image", "ls", "--format", "{{.ID}} {{.Repository}}:{{.Tag}}", "--filter", "label=bento.remote-environment=1", "--filter", mine).Output(); err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(imgs)), "\n") {
				id, name, _ := strings.Cut(strings.TrimSpace(line), " ")
				if id == "" {
					continue
				}
				if users, err := s.dockerCmd(ctx, which, "ps", "-a", "--filter", "ancestor="+id, "--format", `c{{.Label "bento.install"}}`).Output(); err == nil {
					if kind := othersUse(string(users), s.installID); kind != "" {
						fmt.Fprintf(out, "%s%s %s\n", remenv.LeftKey, kind, remenv.Line(name, remenv.MaxDetail))
						continue
					}
				}
				_ = s.dockerCmd(ctx, which, "rmi", "-f", id).Run()
			}
		}
	}
	sweepAgentSockets(home)
	sweepOldAgentFolders()
	old := filepath.Join(home, remenv.OldStateDir)
	for _, n := range oldStateNames {
		_ = os.RemoveAll(filepath.Join(old, n))
	}
	dirs := []string{filepath.Join(home, remenv.ServerRoot), StateDir(home), filepath.Join(home, remenv.ClaudeRoot), filepath.Join(home, remenv.OpencodeRoot), filepath.Join(home, remenv.CodexRoot), filepath.Join(home, remenv.AgentsRoot)}
	if ses := sessionServerDir(); ses != "" {
		dirs = append(dirs, ses)
	}
	for _, d := range dirs {
		if err := os.RemoveAll(d); err != nil {
			errs = append(errs, err)
		}
	}
	_ = os.Remove(filepath.Join(home, ".local/share/bento"))
	_ = os.Remove(filepath.Join(home, ".local/state/bento"))
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	fmt.Fprintln(out, "BNTO:removed=yes")
	return nil
}

func (s *Server) bentosInDocker(ctx context.Context) bool {
	for _, which := range []string{"account", "machine"} {
		for _, args := range [][]string{
			{"ps", "-aq", "--filter", "label=bento.agent=1"},
			{"volume", "ls", "-q", "--filter", "label=bento.agent=1"},
			{"image", "ls", "-q", "--filter", "label=bento.remote-environment=1"},
		} {
			if out, err := s.dockerCmd(ctx, which, args...).Output(); err == nil && strings.TrimSpace(string(out)) != "" {
				return true
			}
		}
	}
	return false
}

func isHexID(id string) bool {
	_, err := hex.DecodeString(id)
	return err == nil
}

func sessionServerRoot() string {
	return filepath.Join("/run/user", strconv.Itoa(os.Getuid()), "bento", "server")
}

func othersUse(lines, install string) string {
	kind := ""
	for _, l := range strings.Split(lines, "\n") {
		switch l = strings.TrimSpace(l); {
		case l == "" || l == "c"+install:
		case l == "c":
			kind = cmpOr(kind, remenv.LeftImageOtherContainers)
		default:
			return remenv.LeftImageOtherBento
		}
	}
	return kind
}
