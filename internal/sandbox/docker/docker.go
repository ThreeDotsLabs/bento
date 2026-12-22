package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/buildkit/session"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/build"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type Client struct {
	c        *client.Client
	endpoint string
	selinux  selinuxCache
}

var _ sandbox.Engine = (*Client)(nil)

func Dial(endpoint string) (*Client, error) {
	c, err := client.New(client.WithHost(endpoint))
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", endpoint, err)
	}
	return &Client{c: c, endpoint: endpoint}, nil
}

func (d *Client) Close() error { return d.c.Close() }

func (d *Client) Endpoint() string { return d.endpoint }

func Spec(p sandbox.Plan, size sandbox.TermSize) (*container.Config, *container.HostConfig, *network.NetworkingConfig) {
	cfg := &container.Config{
		Image:        p.Image,
		User:         p.User,
		WorkingDir:   p.WorkDir,
		Entrypoint:   p.Entrypoint,
		Cmd:          p.Cmd,
		Env:          p.Env,
		Labels:       p.Labels,
		Tty:          true,
		OpenStdin:    true,
		AttachStdin:  true,
		AttachStdout: true,
		AttachStderr: true,
	}
	init := true
	pids := p.PidsLimit
	hc := &container.HostConfig{
		Mounts:      Mounts(p.Mounts),
		ExtraHosts:  p.ExtraHosts,
		GroupAdd:    p.GroupAdd,
		CapDrop:     []string{"ALL"},
		SecurityOpt: []string{"no-new-privileges"},
		Init:        &init,
		Resources: container.Resources{
			Memory:    p.Memory,
			NanoCPUs:  p.NanoCPUs,
			PidsLimit: &pids,
		},
	}
	if p.Root {
		hc.CapAdd, hc.SecurityOpt = append([]string(nil), sandbox.RootCaps...), nil
	}
	if p.GPU.NVIDIA {
		hc.DeviceRequests = []container.DeviceRequest{{Count: -1, Capabilities: [][]string{{"gpu"}}}}
		if !slices.ContainsFunc(cfg.Env, func(e string) bool { return strings.HasPrefix(e, "NVIDIA_DRIVER_CAPABILITIES=") }) {
			cfg.Env = append(slices.Clone(cfg.Env), "NVIDIA_DRIVER_CAPABILITIES=all")
		}
	}
	for _, d := range p.GPU.Devices {
		hc.Devices = append(hc.Devices, container.DeviceMapping{PathOnHost: d.Path, PathInContainer: d.Path, CgroupPermissions: "rw"})
		if gid := strconv.FormatUint(uint64(d.GID), 10); !slices.Contains(hc.GroupAdd, gid) {
			hc.GroupAdd = append(slices.Clone(hc.GroupAdd), gid)
		}
	}
	if size.Cols > 0 && size.Rows > 0 {
		hc.ConsoleSize = [2]uint{uint(size.Rows), uint(size.Cols)}
	}
	switch p.Network {
	case "host":
		hc.NetworkMode = "host"
	default:
		hc.NetworkMode = "bridge"
	}
	return cfg, hc, &network.NetworkingConfig{}
}

const WritableTmpfsBytes = 256 << 20

func Mounts(ms []sandbox.Mount) []mount.Mount {
	out := make([]mount.Mount, 0, len(ms))
	for _, m := range ms {
		switch m.Kind {
		case sandbox.Bind:
			out = append(out, mount.Mount{Type: mount.TypeBind, Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly})
		case sandbox.Volume:
			out = append(out, mount.Mount{Type: mount.TypeVolume, Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly})
		case sandbox.Tmpfs:
			opts := &mount.TmpfsOptions{SizeBytes: 1 << 20}
			if !m.ReadOnly {
				opts = &mount.TmpfsOptions{SizeBytes: WritableTmpfsBytes, Mode: os.ModeSticky | 0o777}
			}
			out = append(out, mount.Mount{Type: mount.TypeTmpfs, Target: m.Target, ReadOnly: m.ReadOnly, TmpfsOptions: opts})
		}
	}
	return out
}

func (d *Client) ImageExists(ctx context.Context, ref string) (bool, error) {
	_, err := d.c.ImageInspect(ctx, ref)
	if err == nil {
		return true, nil
	}
	if isNotFound(err) {
		return false, nil
	}
	return false, err
}

func (d *Client) ImageConfig(ctx context.Context, ref string) (sandbox.ImageConfig, error) {
	res, err := d.c.ImageInspect(ctx, ref)
	if err != nil {
		return sandbox.ImageConfig{}, err
	}
	out := sandbox.ImageConfig{ID: res.ID, OS: res.Os, Arch: res.Architecture}
	if c := res.Config; c != nil {
		out.User, out.WorkingDir, out.Env, out.Labels = c.User, c.WorkingDir, c.Env, c.Labels
	}
	return out, nil
}

func (d *Client) Build(ctx context.Context, b sandbox.BuildRequest, progress func(string)) error {
	args := map[string]*string{}
	for k, v := range b.Args {
		args[k] = &v
	}
	sess, sessErr, err := d.buildSession(ctx, b.Tag)
	if err != nil {
		return err
	}
	defer sess.Close()
	res, err := d.c.ImageBuild(ctx, b.Context, client.ImageBuildOptions{
		Tags: []string{b.Tag}, Dockerfile: b.Dockerfile, BuildArgs: args, Labels: b.Labels,
		Remove: true, ForceRemove: true, NoCache: b.NoCache, Version: build.BuilderBuildKit,
		SessionID: sess.ID(),
	})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if err := readStream(res.Body, progress); err != nil {
		select {
		case serr := <-sessErr:
			return fmt.Errorf("%w (the BuildKit session ended: %v)", err, serr)
		default:
			return err
		}
	}
	return nil
}

func (d *Client) buildSession(ctx context.Context, tag string) (*session.Session, <-chan error, error) {
	sess, err := session.NewSession(ctx, tag)
	if err != nil {
		return nil, nil, fmt.Errorf("opening a BuildKit session: %w", err)
	}
	dial := func(ctx context.Context, proto string, meta map[string][]string) (net.Conn, error) {
		return d.c.DialHijack(ctx, "/session", proto, meta)
	}
	ended := make(chan error, 1)
	crash.Go("running a BuildKit session", func() {
		if err := sess.Run(ctx, dial); err != nil {
			ended <- err
		}
	})
	return sess, ended, nil
}

func (d *Client) Pull(ctx context.Context, ref, platform string, progress func(string)) error {
	var opts client.ImagePullOptions
	if p := platformOf(platform); p != nil {
		opts.Platforms = []ocispec.Platform{*p}
	}
	res, err := d.c.ImagePull(ctx, ref, opts)
	if err != nil {
		return err
	}
	defer res.Close()
	return readStream(res, progress)
}

func (d *Client) Tag(ctx context.Context, source, target string) error {
	if _, err := d.c.ImageTag(ctx, client.ImageTagOptions{Source: source, Target: target}); err != nil {
		return fmt.Errorf("tagging %s as %s: %w", source, target, err)
	}
	return nil
}

func readStream(r io.Reader, progress func(string)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	bk := newBuildkitLog()
	for sc.Scan() {
		var m struct {
			Stream   string          `json:"stream"`
			Status   string          `json:"status"`
			Progress string          `json:"progress"`
			ID       string          `json:"id"`
			Error    string          `json:"error"`
			Aux      json.RawMessage `json:"aux"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		if m.Error != "" {
			return engineSaid{text: bk.explain(strings.TrimSpace(m.Error))}
		}
		if m.ID == buildkitTrace {
			var raw []byte
			if json.Unmarshal(m.Aux, &raw) == nil {
				for _, line := range bk.read(raw) {
					if progress != nil {
						progress(line)
					}
				}
			}
			continue
		}
		line := strings.TrimRight(m.Stream, "\n")
		if line == "" && m.Status != "" {
			line = strings.TrimSpace(m.ID + " " + m.Status + " " + m.Progress)
		}
		if line != "" && progress != nil {
			progress(line)
		}
	}
	return sc.Err()
}

func (d *Client) EnsureVolume(ctx context.Context, name string, labels map[string]string) (bool, error) {
	if _, err := d.c.VolumeInspect(ctx, name, client.VolumeInspectOptions{}); err == nil {
		return false, nil
	} else if !isNotFound(err) {
		return false, err
	}
	if _, err := d.c.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Labels: labels}); err != nil {
		return false, fmt.Errorf("creating volume %s: %w", name, err)
	}
	return true, nil
}

func (d *Client) HasVolume(ctx context.Context, name string) (bool, error) {
	if _, err := d.c.VolumeInspect(ctx, name, client.VolumeInspectOptions{}); err == nil {
		return true, nil
	} else if isNotFound(err) {
		return false, nil
	} else {
		return false, err
	}
}

func (d *Client) holder(ctx context.Context, volume, image string, readOnly bool) (string, error) {
	created, err := d.create(ctx, client.ContainerCreateOptions{
		Config: &container.Config{Image: image, User: "0:0", Entrypoint: []string{"/bin/true"}, Labels: map[string]string{sandbox.LabelManaged: "true"}},
		HostConfig: &container.HostConfig{Mounts: Mounts([]sandbox.Mount{
			{Kind: sandbox.Volume, Source: volume, Target: "/" + sandbox.VolumeArchiveDir, ReadOnly: readOnly},
		}), NetworkMode: "none"},
	})
	if err != nil {
		return "", err
	}
	return created.ID, nil
}

func (d *Client) ReadVolume(ctx context.Context, volume, image string) (io.ReadCloser, error) {
	id, err := d.holder(ctx, volume, image, true)
	if err != nil {
		return nil, err
	}
	res, err := d.c.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: "/" + sandbox.VolumeArchiveDir})
	if err != nil {
		_ = d.Remove(context.WithoutCancel(ctx), id)
		return nil, err
	}
	stream, _ := renamed(res.Content, underArchiveDir)
	return &removeOnClose{ReadCloser: stream, remove: func() {
		_ = res.Content.Close()
		_ = d.Remove(context.WithoutCancel(ctx), id)
	}}, nil
}

func (d *Client) WriteVolume(ctx context.Context, volume, image string, archive io.Reader) error {
	id, err := d.holder(ctx, volume, image, false)
	if err != nil {
		return err
	}
	defer func() { _ = d.Remove(context.WithoutCancel(ctx), id) }()
	files, done, sent := insideVolume(archive)
	_, err = d.c.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: "/" + sandbox.VolumeArchiveDir, Content: files})
	_ = files.Close()
	if err != nil {
		select {
		case tarErr := <-done:
			if tarErr != nil && !errors.Is(tarErr, io.ErrClosedPipe) {
				return tarErr
			}
		default:
		}
		return err
	}
	if tarErr := <-done; tarErr != nil {
		return tarErr
	}
	if err := d.landed(ctx, id, sent.file); err != nil {
		return err
	}
	if sent.folder == nil {
		return nil
	}
	own, err := folderOnly(sent.folder)
	if err != nil {
		return err
	}
	_, err = d.c.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: "/", Content: bytes.NewReader(own)})
	return err
}

func (d *Client) landed(ctx context.Context, id, file string) error {
	if file == "" {
		return nil
	}
	_, err := d.c.ContainerStatPath(ctx, id, client.ContainerStatPathOptions{Path: path.Join("/", sandbox.VolumeArchiveDir, file)})
	if cerrdefs.IsNotFound(err) {
		return volumeMissed{file: file}
	}
	return err
}

type volumeMissed struct{ file string }

func (e volumeMissed) Error() string {
	return "the engine took the volume's files, but " + e.file + " isn't in the volume after the copy"
}

func (e volumeMissed) Said() string {
	return "Docker took the files, but they aren't in the volume after the copy."
}

type removeOnClose struct {
	io.ReadCloser
	remove func()
}

func (r *removeOnClose) Close() error {
	err := r.ReadCloser.Close()
	r.remove()
	return err
}

func platformOf(s string) *ocispec.Platform {
	osName, arch, ok := strings.Cut(s, "/")
	if !ok {
		return nil
	}
	return &ocispec.Platform{OS: osName, Architecture: arch}
}

func (d *Client) RunDetached(ctx context.Context, r sandbox.OneShot) (string, error) {
	init := true
	hc := &container.HostConfig{Mounts: Mounts(r.Mounts), CapAdd: r.CapAdd, Init: &init}
	if r.Network != "" {
		hc.NetworkMode = container.NetworkMode(r.Network)
	}
	created, err := d.create(ctx, client.ContainerCreateOptions{
		Config:     &container.Config{Image: r.Image, User: r.User, Entrypoint: r.Entrypoint, Cmd: r.Cmd, Env: r.Env, Labels: r.Labels},
		HostConfig: hc, Platform: platformOf(r.Platform),
	})
	if err != nil {
		return "", err
	}
	if _, err := d.c.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		_, _ = d.c.ContainerRemove(context.WithoutCancel(ctx), created.ID, client.ContainerRemoveOptions{Force: true})
		return "", err
	}
	return created.ID, nil
}

func (d *Client) RunOnce(ctx context.Context, r sandbox.OneShot) (int, string, error) {
	init := true
	hc := &container.HostConfig{Mounts: Mounts(r.Mounts), CapAdd: r.CapAdd, Init: &init}
	if r.Network != "" {
		hc.NetworkMode = container.NetworkMode(r.Network)
	}
	endCreate := sandbox.Step(ctx, "create")
	created, err := d.create(ctx, client.ContainerCreateOptions{
		Config:     &container.Config{Image: r.Image, User: r.User, Entrypoint: r.Entrypoint, Cmd: r.Cmd, Env: r.Env, Labels: r.Labels, Tty: true},
		HostConfig: hc, Platform: platformOf(r.Platform),
	})
	endCreate(err)
	if err != nil {
		return 0, "", err
	}
	id := created.ID
	defer func() {
		endRemove := sandbox.Step(ctx, "remove")
		rm, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		_, err := d.c.ContainerRemove(rm, id, client.ContainerRemoveOptions{Force: true})
		endRemove(err)
	}()
	endStart := sandbox.Step(ctx, "start")
	_, err = d.c.ContainerStart(ctx, id, client.ContainerStartOptions{})
	endStart(err)
	if err != nil {
		return 0, "", err
	}
	defer sandbox.Step(ctx, "run")(nil)
	code, err := d.Wait(ctx, id)
	if err != nil {
		return 0, "", err
	}
	logs, err := d.c.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		return code, "", err
	}
	defer logs.Close()
	out, _ := io.ReadAll(io.LimitReader(logs, 1<<20))
	return code, strings.ReplaceAll(string(out), "\r\n", "\n"), nil
}

func (d *Client) Memory(ctx context.Context, id string) (int64, error) {
	res, err := d.c.ContainerStats(ctx, id, client.ContainerStatsOptions{})
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	var st container.StatsResponse
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		return 0, fmt.Errorf("reading the stats of %s: %w", id, err)
	}
	return OwnMemory(st.MemoryStats.Usage, st.MemoryStats.Stats), nil
}

func OwnMemory(usage uint64, stats map[string]uint64) int64 {
	for _, k := range []string{"anon", "total_rss", "rss"} {
		if v, ok := stats[k]; ok {
			return int64(v)
		}
	}
	for _, k := range []string{"inactive_file", "total_inactive_file"} {
		if v, ok := stats[k]; ok && v < usage {
			return int64(usage - v)
		}
	}
	return int64(usage)
}

func (d *Client) Create(ctx context.Context, name string, p sandbox.Plan, size sandbox.TermSize) (string, error) {
	cfg, hc, nc := Spec(p, size)
	res, err := d.create(ctx, client.ContainerCreateOptions{Name: name, Config: cfg, HostConfig: hc, NetworkingConfig: nc})
	if err != nil {
		return "", err
	}
	return res.ID, nil
}

func (d *Client) Start(ctx context.Context, id string) error {
	st, err := d.c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return err
	}
	var mounts []mount.Mount
	if st.Container.HostConfig != nil {
		mounts = st.Container.HostConfig.Mounts
	}
	return d.startHeld(ctx, id, mounts)
}

type errBindsMoved struct{ err error }

func (e errBindsMoved) Error() string {
	return "the sandbox's container was stopped as it started: " + e.err.Error()
}
func (e errBindsMoved) Unwrap() error { return e.err }

func (d *Client) startHeld(ctx context.Context, id string, mounts []mount.Mount) error {
	if err := HeldBinds(mounts); err != nil {
		return err
	}
	if _, err := d.c.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
		return err
	}
	if err := HeldBinds(mounts); err != nil {
		secs := 0
		_, _ = d.c.ContainerStop(context.WithoutCancel(ctx), id, client.ContainerStopOptions{Timeout: &secs})
		return errBindsMoved{err}
	}
	return nil
}

func (d *Client) Inspect(ctx context.Context, id string) (sandbox.ContainerState, error) {
	res, err := d.c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if isNotFound(err) {
		return sandbox.ContainerState{}, fmt.Errorf("%w: %w", sandbox.ErrNoContainer, err)
	}
	if err != nil {
		return sandbox.ContainerState{}, err
	}
	c := res.Container
	out := sandbox.ContainerState{ID: c.ID, Ports: map[int]int{}}
	if c.State != nil {
		out.Running, out.ExitCode = c.State.Running, c.State.ExitCode
	}
	if c.Config != nil {
		out.Labels = c.Config.Labels
	}
	if c.NetworkSettings != nil {
		for port, binds := range c.NetworkSettings.Ports {
			for _, b := range binds {
				if n, err := strconv.Atoi(b.HostPort); err == nil {
					out.Ports[int(port.Num())] = n
				}
			}
		}
	}
	return out, nil
}

func (d *Client) Mounts(ctx context.Context, id string) ([]sandbox.Mount, error) {
	res, err := d.c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, err
	}
	var out []sandbox.Mount
	for _, m := range res.Container.Mounts {
		kind := sandbox.Volume
		switch m.Type {
		case mount.TypeBind:
			kind = sandbox.Bind
		case mount.TypeTmpfs:
			kind = sandbox.Tmpfs
		}
		src := m.Source
		if kind == sandbox.Volume {
			src = m.Name
		}
		out = append(out, sandbox.Mount{Kind: kind, Source: src, Target: m.Destination, ReadOnly: !m.RW})
	}
	return out, nil
}

func (d *Client) Stop(ctx context.Context, id string, timeout time.Duration) error {
	secs := int(timeout.Seconds())
	_, err := d.c.ContainerStop(ctx, id, client.ContainerStopOptions{Timeout: &secs})
	if isNotFound(err) {
		return nil
	}
	return err
}

func (d *Client) Remove(ctx context.Context, id string) error {
	_, err := d.c.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true})
	if isNotFound(err) {
		return nil
	}
	return err
}

func (d *Client) List(ctx context.Context, labels map[string]string) ([]sandbox.Container, error) {
	f := client.Filters{}
	for k, v := range labels {
		if v == "" {
			f.Add("label", k)
		} else {
			f.Add("label", k+"="+v)
		}
	}
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return nil, err
	}
	var out []sandbox.Container
	for _, c := range res.Items {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, sandbox.Container{ID: c.ID, Name: name, Image: c.Image, Running: c.State == container.StateRunning, Labels: c.Labels})
	}
	return out, nil
}

func (d *Client) Exec(ctx context.Context, id, user string, cmd []string) (int, string, error) {
	ex, err := d.c.ExecCreate(ctx, id, client.ExecCreateOptions{User: user, Cmd: cmd, AttachStdout: true, AttachStderr: true, TTY: true})
	if err != nil {
		return 0, "", err
	}
	at, err := d.c.ExecAttach(ctx, ex.ID, client.ExecAttachOptions{TTY: true})
	if err != nil {
		return 0, "", err
	}
	out, _ := io.ReadAll(io.LimitReader(at.Reader, 4<<20))
	at.Close()
	res, err := d.c.ExecInspect(ctx, ex.ID, client.ExecInspectOptions{})
	if err != nil {
		return 0, string(out), err
	}
	return res.ExitCode, strings.ReplaceAll(string(out), "\r\n", "\n"), nil
}

func (d *Client) ExecStream(ctx context.Context, id, user string, cmd []string, in io.Reader, out io.Writer) (int, error) {
	ex, err := d.c.ExecCreate(ctx, id, client.ExecCreateOptions{User: user, Cmd: cmd, AttachStdin: true, AttachStdout: true, AttachStderr: true, TTY: true})
	if err != nil {
		return 0, err
	}
	at, err := d.c.ExecAttach(ctx, ex.ID, client.ExecAttachOptions{TTY: true})
	if err != nil {
		return 0, err
	}
	defer at.Close()
	if in != nil {
		crash.Go("attaching to the sandbox", func() { _, _ = io.Copy(at.Conn, in) })
	}
	_, _ = io.Copy(out, at.Reader)
	res, err := d.c.ExecInspect(ctx, ex.ID, client.ExecInspectOptions{})
	if err != nil {
		return 0, err
	}
	return res.ExitCode, nil
}

func (d *Client) ExecPipe(ctx context.Context, id, user string, cmd []string) (io.ReadWriteCloser, error) {
	ex, err := d.c.ExecCreate(ctx, id, client.ExecCreateOptions{User: user, Cmd: cmd, AttachStdin: true, AttachStdout: true})
	if err != nil {
		return nil, err
	}
	at, err := d.c.ExecAttach(context.WithoutCancel(ctx), ex.ID, client.ExecAttachOptions{})
	if err != nil {
		return nil, err
	}
	pr, pw := io.Pipe()
	crash.Go("a forward's tunnel into the sandbox", func() {
		_, err := stdcopy.StdCopy(pw, io.Discard, at.Reader)
		_ = pw.CloseWithError(err)
	})
	return &execPipe{conn: at.Conn, closeWrite: at.CloseWrite, out: pr}, nil
}

type execPipe struct {
	conn       net.Conn
	closeWrite func() error
	out        *io.PipeReader
}

func (p *execPipe) Read(b []byte) (int, error)  { return p.out.Read(b) }
func (p *execPipe) Write(b []byte) (int, error) { return p.conn.Write(b) }

func (p *execPipe) CloseWrite() error { return p.closeWrite() }

func (p *execPipe) Close() error {
	_ = p.out.Close()
	return p.conn.Close()
}

func Bridge(ctx context.Context, endpoint, id string, in io.Reader, out io.Writer, sizes <-chan sandbox.TermSize, note func(format string, args ...any)) (int, error) {
	d, err := Dial(endpoint)
	if err != nil {
		return 1, err
	}
	defer d.Close()
	at, err := d.c.ContainerAttach(ctx, id, client.ContainerAttachOptions{Stream: true, Stdin: true, Stdout: true, Stderr: true})
	if err != nil {
		return 1, fmt.Errorf("attaching to the sandbox: %w", err)
	}
	defer at.Close()
	st, err := d.c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return 1, err
	}
	if st.Container.State == nil || !st.Container.State.Running {
		var mounts []mount.Mount
		if st.Container.HostConfig != nil {
			mounts = st.Container.HostConfig.Mounts
		}
		if err := d.startHeld(ctx, id, mounts); err != nil {
			var held heldBindsErr
			var moved errBindsMoved
			switch {
			case errors.As(err, &moved):
				return 1, startFailed{text: "The sandbox's container was stopped as it started: " + moved.err.Error(), err: err}
			case errors.As(err, &held):
				return 1, startFailed{text: "The sandbox's container wasn't started again: " + err.Error(), err: err}
			}
			return 1, startFailed{text: "The sandbox's container didn't start." + Hint(err) + " " + Said(err), err: err}
		}
	}
	crash.Go("attaching to the sandbox", func() {
		followSizes(sizes, func(s sandbox.TermSize) {
			_, _ = d.c.ContainerResize(ctx, id, client.ContainerResizeOptions{Height: uint(s.Rows), Width: uint(s.Cols)})
		})
	})
	w := &stallWatch{slow: bridgeSlow, note: note}
	crash.Go("attaching to the sandbox", func() { w.copyKeys(at.Conn, in) })
	copied := make(chan struct{})
	crash.Go("attaching to the sandbox", func() {
		w.copyOutput(out, at.Reader)
		close(copied)
	})
	wait := d.c.ContainerWait(ctx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case res := <-wait.Result:
		select {
		case <-copied:
		case <-time.After(500 * time.Millisecond):
		}
		return int(res.StatusCode), nil
	case err := <-wait.Error:
		return 1, err
	case <-ctx.Done():
		return 1, ctx.Err()
	}
}

func (d *Client) Wait(ctx context.Context, id string) (int, error) {
	w := d.c.ContainerWait(ctx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case res := <-w.Result:
		return int(res.StatusCode), nil
	case err := <-w.Error:
		return 1, err
	case <-ctx.Done():
		return 1, ctx.Err()
	}
}

func (d *Client) Logs(ctx context.Context, id string) (string, error) {
	logs, err := d.c.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		return "", err
	}
	defer logs.Close()
	out, _ := io.ReadAll(io.LimitReader(logs, 4<<20))
	return logText(out), nil
}

func logText(b []byte) string {
	if len(b) >= 8 && b[0] <= 2 && b[1] == 0 && b[2] == 0 && b[3] == 0 {
		var text bytes.Buffer
		_, _ = stdcopy.StdCopy(&text, &text, bytes.NewReader(b))
		b = text.Bytes()
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func (d *Client) Environment(ctx context.Context, id string) ([]string, error) {
	res, err := d.c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, err
	}
	if res.Container.Config == nil {
		return nil, nil
	}
	return res.Container.Config.Env, nil
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	type notFound interface{ NotFound() }
	var nf notFound
	if errors.As(err, &nf) {
		return true
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "no such") || strings.Contains(s, "not found")
}

func (d *Client) RemoveVolumes(ctx context.Context, labels map[string]string) (int, error) {
	f := client.Filters{}
	for k, v := range labels {
		f.Add("label", k+"="+v)
	}
	res, err := d.c.VolumeList(ctx, client.VolumeListOptions{Filters: f})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, v := range res.Items {
		if _, err := d.c.VolumeRemove(ctx, v.Name, client.VolumeRemoveOptions{Force: true}); err == nil {
			n++
		}
	}
	return n, nil
}

func (d *Client) DiskUsage(ctx context.Context) (sandbox.Disk, error) {
	res, err := d.c.DiskUsage(ctx, client.DiskUsageOptions{Images: true, Volumes: true, Containers: true, Verbose: true})
	if err != nil {
		return sandbox.Disk{}, err
	}
	var out sandbox.Disk
	for _, im := range res.Images.Items {
		out.Images = append(out.Images, sandbox.DiskImage{ID: im.ID, Tags: im.RepoTags, Labels: im.Labels, Size: im.Size, Created: time.Unix(im.Created, 0)})
	}
	for _, v := range res.Volumes.Items {
		size := int64(-1)
		if v.UsageData != nil {
			size = v.UsageData.Size
		}
		out.Volumes = append(out.Volumes, sandbox.DiskVolume{Name: v.Name, Labels: v.Labels, Size: size})
	}
	for _, c := range res.Containers.Items {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out.Containers = append(out.Containers, sandbox.Container{ID: c.ID, Name: name, Image: c.Image, Running: c.State == container.StateRunning, Labels: c.Labels})
	}
	return out, nil
}

func (d *Client) DiskSummary(ctx context.Context) (sandbox.DiskSummary, error) {
	res, err := d.c.DiskUsage(ctx, client.DiskUsageOptions{Images: true, Volumes: true, Containers: true, BuildCache: true})
	if err != nil {
		return sandbox.DiskSummary{}, err
	}
	return sandbox.DiskSummary{
		Images:     sandbox.DiskPart{Count: res.Images.TotalCount, Active: res.Images.ActiveCount, Size: res.Images.TotalSize, Reclaimable: res.Images.Reclaimable},
		Volumes:    sandbox.DiskPart{Count: res.Volumes.TotalCount, Active: res.Volumes.ActiveCount, Size: res.Volumes.TotalSize, Reclaimable: res.Volumes.Reclaimable},
		Containers: sandbox.DiskPart{Count: res.Containers.TotalCount, Active: res.Containers.ActiveCount, Size: res.Containers.TotalSize, Reclaimable: res.Containers.Reclaimable},
		BuildCache: sandbox.DiskPart{Count: res.BuildCache.TotalCount, Active: res.BuildCache.ActiveCount, Size: res.BuildCache.TotalSize, Reclaimable: res.BuildCache.Reclaimable},
	}, nil
}

func (d *Client) Prune(ctx context.Context) (int64, error) {
	var freed int64
	c, err := d.c.ContainerPrune(ctx, client.ContainerPruneOptions{})
	if err != nil {
		return freed, fmt.Errorf("removing stopped containers: %w", err)
	}
	freed += int64(c.Report.SpaceReclaimed)
	im, err := d.c.ImagePrune(ctx, client.ImagePruneOptions{Filters: client.Filters{}.Add("dangling", "false")})
	if err != nil {
		return freed, fmt.Errorf("removing unused images: %w", err)
	}
	freed += int64(im.Report.SpaceReclaimed)
	v, err := d.c.VolumePrune(ctx, client.VolumePruneOptions{All: true})
	if err != nil {
		return freed, fmt.Errorf("removing unused volumes: %w", err)
	}
	freed += int64(v.Report.SpaceReclaimed)
	b, err := d.c.BuildCachePrune(ctx, client.BuildCachePruneOptions{All: true})
	if err != nil {
		return freed, fmt.Errorf("removing the build cache: %w", err)
	}
	freed += int64(b.Report.SpaceReclaimed)
	return freed, nil
}

func (d *Client) RemoveImage(ctx context.Context, ref string) error {
	_, err := d.c.ImageRemove(ctx, ref, client.ImageRemoveOptions{PruneChildren: true})
	if isNotFound(err) {
		return nil
	}
	return err
}

func (d *Client) RemoveVolume(ctx context.Context, name string) error {
	_, err := d.c.VolumeRemove(ctx, name, client.VolumeRemoveOptions{})
	if isNotFound(err) {
		return nil
	}
	return err
}

func followSizes(sizes <-chan sandbox.TermSize, resize func(sandbox.TermSize)) {
	for s := range sizes {
		for newer := true; newer; {
			select {
			case n, ok := <-sizes:
				if !ok {
					resize(s)
					return
				}
				s = n
			default:
				newer = false
			}
		}
		resize(s)
	}
}

func Hint(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "error while creating mount source path '/host_mnt/"):
		return " Docker Desktop doesn't share that folder: add it in Docker Desktop › Settings › Resources › File sharing, then Try Again."
	case strings.Contains(msg, "bind source path does not exist: "):
		return " A folder the sandbox mounts isn't on this Mac any more."
	}
	return ""
}

type heldBindsErr struct{ error }

func (e heldBindsErr) Unwrap() error { return e.error }

func HeldBinds(mounts []mount.Mount) error {
	for _, m := range mounts {
		if m.Type != mount.TypeBind || !filepath.IsAbs(m.Source) {
			continue
		}
		cur := "/"
		for _, part := range strings.Split(strings.TrimPrefix(filepath.Clean(m.Source), "/"), "/") {
			if part == "" {
				continue
			}
			next := filepath.Join(cur, part)
			fi, err := os.Lstat(next)
			if errors.Is(err, fs.ErrNotExist) {
				break
			}
			if err != nil {
				return heldBindsErr{fmt.Errorf("%s couldn't be looked at (%v), so Bento can't say no link was put on its way. Start the tab again, and Bento holds it again", next, err)}
			}
			if fi.Mode()&os.ModeSymlink != 0 && cur != "/" {
				return heldBindsErr{fmt.Errorf("%s goes through the link %s now, put there since the sandbox started, which may be an agent's. Start the tab again, and Bento holds it again", m.Source, next)}
			}
			cur = next
		}
	}
	return nil
}
