package remenvserver

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type DockerPins struct {
	Pins      map[string]remenv.DockerPin
	Fetch     func(ctx context.Context, url string) (io.ReadCloser, int64, error)
	Systemctl func(ctx context.Context, args ...string) error
	Ready     func(ctx context.Context) error
	Journal   func(ctx context.Context, unit string, since time.Time) (string, error)
}

func (d DockerPins) pin(arch string) (remenv.DockerPin, bool) {
	pins := d.Pins
	if pins == nil {
		pins = remenv.DockerPins
	}
	p, ok := pins[arch]
	return p, ok
}

func (d DockerPins) fetch(ctx context.Context, url string) (io.ReadCloser, int64, error) {
	if d.Fetch != nil {
		return d.Fetch(ctx, url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Do(req)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, 0, fmt.Errorf("it answered %s", resp.Status)
	}
	return resp.Body, resp.ContentLength, nil
}

func (d DockerPins) systemctl(ctx context.Context, args ...string) error {
	if d.Systemctl != nil {
		return d.Systemctl(ctx, args...)
	}
	asked := time.Now()
	out, err := exec.CommandContext(ctx, "systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return d.systemdFailed(ctx, args, asked, string(out), err)
	}
	return nil
}

func (d DockerPins) systemdFailed(ctx context.Context, args []string, asked time.Time, out string, err error) error {
	sentence := "systemd didn't do what bento asked of it."
	unit := ""
	if n := len(args); n > 0 && strings.HasSuffix(args[n-1], ".service") {
		unit = args[n-1]
	}
	switch {
	case unit == "docker.service" && (args[0] == "enable" || args[0] == "start" || args[0] == "restart"):
		sentence = "Docker in this account didn't start."
	case unit == "docker.service" && (args[0] == "disable" || args[0] == "stop"):
		sentence = "Docker in this account didn't stop."
	case args[0] == "daemon-reload":
		sentence = "systemd didn't read its units again."
	}
	f := remenv.FailedBy(sentence, "systemctl", out, err)
	if unit == "" || !strings.Contains(sentence, "didn't start") {
		return f
	}
	return d.journalSays(ctx, sentence, unit, asked, f)
}

func (d DockerPins) journalSays(ctx context.Context, sentence, unit string, since time.Time, fallback *remenv.Failed) error {
	j, err := d.journal(ctx, unit, since)
	if err != nil {
		return fmt.Errorf("%s (bento couldn't read its journal: %s)", fallback.Error(), said.Of(err))
	}
	w := said.Why(j)
	if w == "" {
		return fallback
	}
	return fmt.Errorf("%s Its journal says: %s\n\n%s", sentence, remenv.Line(w, remenv.MaxDetail), said.Tail(j, 20))
}

func (d DockerPins) journal(ctx context.Context, unit string, since time.Time) (string, error) {
	if d.Journal != nil {
		return d.Journal(ctx, unit, since)
	}
	args := []string{"--user", "-q", "-u", unit}
	if !since.IsZero() {
		args = append(args, "--since", "@"+strconv.FormatInt(since.Unix(), 10))
	}
	out, err := exec.CommandContext(ctx, "journalctl", append(args, "-n", "20", "--no-pager")...).CombinedOutput()
	if err != nil {
		return "", errors.New(said.WhyOr(string(out), err))
	}
	return string(out), nil
}

type progressSender interface {
	Send(*remenvv1.Progress) error
	Context() context.Context
}

func (s *Server) installDocker(version string, out progressSender) error {
	ctx := out.Context()
	pin, ok := s.Docker.pin(runtime.GOARCH)
	if !ok {
		return fmt.Errorf("bento pins no Docker for %s", runtime.GOARCH)
	}
	if version != pin.Version {
		return fmt.Errorf("bento's server pins Docker %s, not %q", pin.Version, version)
	}
	dl := filepath.Join(StateDir(s.Home), "download")
	if err := privateDir(dl); err != nil {
		return err
	}
	defer os.RemoveAll(dl)

	var files []string
	total := uint64(pin.Download())
	var done uint64
	for _, a := range pin.Archives {
		p := filepath.Join(dl, a.Name)
		if err := s.fetchChecked(ctx, pin.URL(a), a, p, func(n uint64) {
			_ = out.Send(&remenvv1.Progress{Step: "download", Text: "downloading Docker " + pin.Version, Done: done + n, Total: total})
		}); err != nil {
			return err
		}
		done += uint64(a.Size)
		files = append(files, p)
	}
	bin := filepath.Join(s.Home, remenv.DockerBin)
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	_ = out.Send(&remenvv1.Progress{Step: "unpack", Text: "unpacking into ~/bin"})
	put, err := s.dockerPut()
	if err != nil {
		return err
	}
	for _, p := range pin.Programs() {
		if err := put.mayWrite(bin, p); err != nil {
			return err
		}
	}
	for i, a := range pin.Archives {
		if err := unpackPrograms(files[i], bin, a.Programs); err != nil {
			return fmt.Errorf("unpacking %s: %w", a.Name, err)
		}
	}
	for _, p := range pin.Programs() {
		if err := put.record(bin, p); err != nil {
			return err
		}
	}
	if err := s.keepDockerPut(put); err != nil {
		return err
	}
	_ = out.Send(&remenvv1.Progress{Step: "start", Text: "starting this account's docker.service"})
	unit := filepath.Join(s.Home, remenv.DockerUnit)
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		return err
	}
	if err := writeFileWhole(unit, []byte(remenv.DockerUnitText), 0o644); err != nil {
		return err
	}
	if err := s.Docker.systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	_ = s.Docker.systemctl(ctx, "reset-failed", "docker.service")
	asked := time.Now()
	if err := s.Docker.systemctl(ctx, "enable", "--now", "docker.service"); err != nil {
		return err
	}
	if s.Docker.Ready != nil {
		return s.Docker.Ready(ctx)
	}
	return s.waitForDocker(ctx, asked)
}

func (s *Server) waitForDocker(ctx context.Context, asked time.Time) error {
	var last string
	for range 60 {
		out, err := s.dockerCmd(ctx, "account", "version", "--format", "{{.Server.Version}}").CombinedOutput()
		if err == nil {
			return nil
		}
		last = strings.TrimSpace(string(out))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return s.Docker.journalSays(ctx, "Docker in this account didn't answer.", "docker.service", asked,
		remenv.FailedBy("Docker in this account didn't answer.", "docker", last, errors.New("it didn't answer")))
}

func notDownloaded(name, rawURL string, err error) error {
	host := rawURL
	if u, perr := neturl.Parse(rawURL); perr == nil && u.Host != "" {
		host = u.Host
	}
	var dns *net.DNSError
	var op *net.OpError
	switch {
	case errors.As(err, &dns):
		return fmt.Errorf("%s didn't download: this remote environment can't reach %s (its name didn't resolve: %s).", name, host, dns.Err)
	case errors.As(err, &op):
		return fmt.Errorf("%s didn't download: this remote environment can't reach %s (%s).", name, host, op.Err)
	}
	var ue *neturl.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return fmt.Errorf("%s didn't download from %s: %w", name, host, err)
}

func (s *Server) fetchChecked(ctx context.Context, url string, a remenv.DockerArchive, p string, step func(uint64)) error {
	body, _, err := s.Docker.fetch(ctx, url)
	if err != nil {
		return notDownloaded(a.Name, url, err)
	}
	defer body.Close()
	f, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	var count uint64
	n, err := io.Copy(io.MultiWriter(f, h, stepWriter{step: step, n: &count}), io.LimitReader(body, a.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(p)
		return notDownloaded(a.Name, url, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); n != a.Size || got != a.SHA256 {
		_ = os.Remove(p)
		return fmt.Errorf("%s is not the archive bento pins (%d bytes, sum %s; bento pins %d bytes, sum %s): nothing was unpacked", a.Name, n, got, a.Size, a.SHA256)
	}
	return nil
}

type stepWriter struct {
	step func(uint64)
	n    *uint64
}

func (w stepWriter) Write(p []byte) (int, error) {
	if w.n == nil {
		return len(p), nil
	}
	*w.n += uint64(len(p))
	w.step(*w.n)
	return len(p), nil
}

func unpackPrograms(archive, bin string, programs []string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	got := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		name := path.Base(h.Name)
		if h.Typeflag != tar.TypeReg || strings.Count(path.Clean(h.Name), "/") != 1 || !slices.Contains(programs, name) {
			return fmt.Errorf("unexpected %q in the archive", h.Name)
		}
		dst := filepath.Join(bin, name)
		tmp := dst + ".bento-tmp"
		w, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(w, io.LimitReader(tr, h.Size)); err != nil {
			_ = w.Close()
			_ = os.Remove(tmp)
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
		got++
	}
	if got != len(programs) {
		return fmt.Errorf("the archive had %d of its %d programs", got, len(programs))
	}
	return nil
}

func writeFileWhole(p string, b []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".bento-tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, mode)
	}
	if err == nil {
		err = os.Rename(tmp, p)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

func (s *Server) removeDocker(out progressSender) error {
	ctx := out.Context()
	pin, ok := s.Docker.pin(runtime.GOARCH)
	if !ok {
		return fmt.Errorf("bento pins no Docker for %s", runtime.GOARCH)
	}
	_ = out.Send(&remenvv1.Progress{Step: "stop", Text: "stopping this account's docker.service"})
	unit := filepath.Join(s.Home, remenv.DockerUnit)
	if _, err := os.Stat(unit); err == nil {
		if err := s.Docker.systemctl(ctx, "disable", "--now", "docker.service"); err != nil {
			return err
		}
	}
	data := filepath.Join(s.Home, remenv.DockerData)
	if _, err := os.Stat(data); err == nil {
		_ = out.Send(&remenvv1.Progress{Step: "data", Text: "removing " + remenv.Tilde(remenv.DockerData)})
		rk := filepath.Join(s.Home, remenv.DockerBin, "rootlesskit")
		if b, err := exec.CommandContext(ctx, rk, "rm", "-rf", data).CombinedOutput(); err != nil {
			return fmt.Errorf("removing %s: %s", remenv.Tilde(remenv.DockerData), strings.TrimSpace(string(b)))
		}
	}
	_ = out.Send(&remenvv1.Progress{Step: "programs", Text: "removing Docker's programs from ~/bin"})
	put, err := s.dockerPut()
	if err != nil {
		return err
	}
	bin := filepath.Join(s.Home, remenv.DockerBin)
	for _, p := range pin.Programs() {
		if !put.same(bin, p) {
			continue
		}
		if err := os.Remove(filepath.Join(bin, p)); err != nil && !isNotExist(err) {
			return err
		}
		delete(put, p)
	}
	if err := s.keepDockerPut(put); err != nil {
		return err
	}
	if err := os.Remove(unit); err != nil && !isNotExist(err) {
		return err
	}
	_ = os.Remove(filepath.Join(s.Home, remenv.DockerBin))
	return s.Docker.systemctl(ctx, "daemon-reload")
}

type dockerPutList map[string]string

func (s *Server) dockerPut() (dockerPutList, error) {
	out := dockerPutList{}
	b, err := os.ReadFile(filepath.Join(s.Home, remenv.DockerPut))
	if isNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("%s doesn't read: %w", remenv.Tilde(remenv.DockerPut), err)
	}
	return out, nil
}

func (s *Server) keepDockerPut(put dockerPutList) error {
	p := filepath.Join(s.Home, remenv.DockerPut)
	if len(put) == 0 {
		if err := os.Remove(p); err != nil && !isNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(put)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return writeFileWhole(p, b, 0o600)
}

func fileSum(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (put dockerPutList) mayWrite(bin, name string) error {
	if _, err := os.Lstat(filepath.Join(bin, name)); isNotExist(err) {
		return nil
	}
	if put.same(bin, name) {
		return nil
	}
	return fmt.Errorf("~/bin/%s is there and isn't bento's: bento overwrites nothing it didn't put. Move it, or pick the machine's Docker", name)
}

func (put dockerPutList) same(bin, name string) bool {
	want, ok := put[name]
	return ok && want != "" && fileSum(filepath.Join(bin, name)) == want
}

func (put dockerPutList) record(bin, name string) error {
	sum := fileSum(filepath.Join(bin, name))
	if sum == "" {
		return fmt.Errorf("~/bin/%s didn't arrive", name)
	}
	put[name] = sum
	return nil
}

func (s *Server) dockerCmd(ctx context.Context, which string, args ...string) *exec.Cmd {
	if s.Helper {
		c := exec.CommandContext(ctx, "docker")
		c.Err = errHelperNoDocker
		return c
	}
	args = s.withSELinux(ctx, which, args)
	prog, env := s.dockerOf(which)
	c := exec.CommandContext(ctx, prog, args...)
	c.Env = env
	return c
}

func (s *Server) dockerOf(which string) (prog string, env []string) {
	prog = "docker"
	env = append(os.Environ(), "DOCKER_CONFIG="+filepath.Join(StateDir(s.Home), "docker-config"))
	if which == "account" {
		if p := filepath.Join(s.Home, remenv.DockerProgram()); fileExists(p) {
			prog = p
		}
		rt := os.Getenv("XDG_RUNTIME_DIR")
		if rt == "" {
			rt = "/run/user/" + strconv.Itoa(os.Getuid())
		}
		env = append(env, "DOCKER_HOST=unix://"+filepath.Join(rt, "docker.sock"), "PATH="+filepath.Join(s.Home, remenv.DockerBin)+":"+os.Getenv("PATH"))
	}
	return prog, env
}

type remEnvService struct {
	remenvv1.UnimplementedRemEnvServer
	s *Server
}

func (x remEnvService) InstallDocker(r *remenvv1.InstallDockerRequest, out remenvv1.RemEnv_InstallDockerServer) error {
	err := x.s.installDocker(r.GetVersion(), out)
	return finish(out, err)
}

func (x remEnvService) RemoveDocker(_ *remenvv1.RemoveDockerRequest, out remenvv1.RemEnv_RemoveDockerServer) error {
	return finish(out, x.s.removeDocker(out))
}

func finish(out progressSender, err error) error {
	p := &remenvv1.Progress{Finished: true}
	if err != nil {
		p.Failed = err.Error()
	}
	return out.Send(p)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
