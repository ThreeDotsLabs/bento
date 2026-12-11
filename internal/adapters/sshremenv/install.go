package sshremenv

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/serverbin"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (s *SSH) Look(ctx context.Context, remEnv string, t remenv.Target, now time.Time) (remenv.Facts, error) {
	out, err := s.Run(ctx, remEnv, t, strings.NewReader(lookScript), "/bin/sh", "-s")
	if err != nil {
		var ce *ConnectError
		var ke *ChangedKeyError
		if errors.As(err, &ce) || errors.As(err, &ke) {
			return remenv.Facts{}, err
		}
		f := parseLook(string(out), now)
		f.Unread = append([]string{lookDidntRun(err)}, f.Unread...)
		s.markMacKeys(&f)
		return f, nil
	}
	f := parseLook(string(out), now)
	if f.JoinedSinceLogin("docker") {
		if again, _, _, _, err := s.run(ctx, remEnv, t, false, strings.NewReader(lookScript), "/bin/sh", "-s"); err == nil {
			f = parseLook(string(again), now)
		}
	}
	s.markMacKeys(&f)
	return f, nil
}

func lookDidntRun(err error) string {
	const sentence = "bento couldn't run its look there."
	var f *remenv.Failed
	if errors.As(err, &f) && f.Said() != "" {
		return sentence + " " + f.Said()
	}
	return sentence + " " + remenv.Capital(said.Of(err)) + "."
}

func (s *SSH) LookFolder(ctx context.Context, remEnv string, t remenv.Target, dir string) (remenv.FolderLook, error) {
	if why := remenv.SandboxDirProblem(dir); why != "" {
		return remenv.FolderLook{}, errors.New(why)
	}
	out, err := s.Run(ctx, remEnv, t, strings.NewReader(strings.Replace(folderScript, "__DIR__", shellQuote(dir), 1)), "/bin/sh", "-s")
	if err != nil {
		return remenv.FolderLook{}, err
	}
	l, ok := parseFolder(string(out))
	if !ok {
		return remenv.FolderLook{}, errors.New("the look at " + dir + " didn't finish there")
	}
	return l, nil
}

const userBusScript = `XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
export XDG_RUNTIME_DIR
systemctl --user daemon-reload >/dev/null 2>&1
systemctl --user start dbus.socket >/dev/null 2>&1
exit 0
`

func (s *SSH) StartUserBus(ctx context.Context, remEnv string, t remenv.Target) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	_, err := s.Run(ctx, remEnv, t, strings.NewReader(userBusScript), "/bin/sh", "-s")
	return err
}

func (s *SSH) markMacKeys(f *remenv.Facts) {
	if s.Files == nil {
		return
	}
	home, err := s.Files.UserHomeDir()
	if err != nil {
		return
	}
	pubs, _ := s.Files.Glob(filepath.Join(home, ".ssh", "*.pub"))
	mine := map[string]bool{}
	for _, p := range pubs {
		b, err := s.Files.ReadFile(p)
		if err != nil || len(b) > 16<<10 {
			continue
		}
		parts := strings.Fields(string(b))
		if len(parts) < 2 {
			continue
		}
		if k, ok := parseKey("- " + parts[0] + " " + parts[1]); ok {
			mine[k.Fingerprint] = true
		}
	}
	for i := range f.SSHKeys {
		f.SSHKeys[i].ThisMac = mine[f.SSHKeys[i].Fingerprint]
	}
}

var (
	hexSum  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	hexPart = regexp.MustCompile(`^[0-9a-f]{16}$`)
	macName = regexp.MustCompile(`^[A-Za-z0-9._@-]{1,100}$`)
)

func uploadScript(rev uint64, sum, part string) (string, error) {
	return uploadScriptUnder(rev, sum, part, "")
}

func uploadScriptUnder(rev uint64, sum, part, under string) (string, error) {
	if !hexSum.MatchString(sum) || !hexPart.MatchString(part) {
		return "", errors.New("a sum or a name bento won't put in a line")
	}
	if under != "" && !remenv.ValidSession(under) {
		return "", fmt.Errorf("%q is no session folder bento puts its server in", under)
	}
	d := "$HOME/" + remenv.RevisionDir(rev)
	r := d
	if under != "" {
		r = under + "/bento/server/r" + strconv.FormatUint(rev, 10)
	}
	put := `chmod 700 "$t" && mv -f "$t" "$r/` + remenv.ProgramName + `" || exit 1`
	if under != "" {
		put = `chmod 700 "$t" && mv -f "$t" "$r/` + remenv.ProgramName + `" && ln -sfn "$r/` + remenv.ProgramName + `" "$d/` + remenv.ProgramName + `" || exit 1`
	}
	return strings.Join([]string{
		"umask 077",
		`d="` + d + `"`,
		`r="` + r + `"`,
		`mkdir -p "$d" "$r" || exit 1`,
		`find "$r" -maxdepth 1 -name ".bento-server.part.*" -mmin +60 -exec rm -f {} + 2>/dev/null`,
		`t="$r/.bento-server.part.` + part + `"`,
		`cat > "$t" || { rm -f "$t"; exit 1; }`,
		`s=$( (sha256sum "$t" 2>/dev/null || shasum -a 256 "$t" 2>/dev/null) | cut -d" " -f1)`,
		`[ "$s" = "` + sum + `" ] || { rm -f "$t"; echo "BNTO:badsum=$s"; exit 3; }`,
		put,
		`echo BNTO:installed=yes`,
	}, "; "), nil
}

var claudeVersion = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,6}$`)

func claudeUploadScript(version, sum string, size, from int64) (string, error) {
	return programUploadScript(remenv.ClaudeRoot, "claude", version, sum, size, from)
}

func programFolder(root, name, version, sum string) (dir, part string, err error) {
	if !claudeVersion.MatchString(version) || !hexSum.MatchString(sum) {
		return "", "", errors.New("a version, a sum or a name bento won't put in a line")
	}
	dir = "$HOME/" + root + "/" + version
	return dir, dir + "/." + name + ".part." + sum[:16], nil
}

func programHaveScript(root, name, version, sum string) (string, error) {
	_, t, err := programFolder(root, name, version, sum)
	if err != nil {
		return "", err
	}
	return `t="` + t + `"; if [ -f "$t" ]; then echo "BNTO:have=$(wc -c < "$t" | tr -d " ")"; else echo BNTO:have=0; fi`, nil
}

func programUploadScript(root, name, version, sum string, size, from int64) (string, error) {
	d, t, err := programFolder(root, name, version, sum)
	if err != nil {
		return "", err
	}
	if size <= 0 || from < 0 || from > size {
		return "", errors.New("a size bento won't put in a line")
	}
	f, n := strconv.FormatInt(from, 10), strconv.FormatInt(size, 10)
	return strings.Join([]string{
		"umask 077",
		`d="` + d + `"`,
		`mkdir -p "$d" || exit 1`,
		`find "$d" -maxdepth 1 -name ".` + name + `.part.*" -mmin +60 -exec rm -f {} + 2>/dev/null`,
		`t="` + t + `"`,
		`if [ ` + f + ` -eq 0 ]; then : > "$t" || exit 1; fi`,
		`h=$(wc -c < "$t" 2>/dev/null | tr -d " ")`,
		`[ "${h:-0}" = "` + f + `" ] || { rm -f "$t"; echo "BNTO:moved=${h:-0}"; exit 5; }`,
		`cat >> "$t" || exit 1`,
		`h=$(wc -c < "$t" | tr -d " ")`,
		`[ "$h" -lt ` + n + ` ] && { echo "BNTO:short=$h"; exit 4; }`,
		`s=$( (sha256sum "$t" 2>/dev/null || shasum -a 256 "$t" 2>/dev/null) | cut -d" " -f1)`,
		`[ "$s" = "` + sum + `" ] || { rm -f "$t"; echo "BNTO:badsum=$s"; exit 3; }`,
		`chmod 700 "$t" && mv -f "$t" "$d/` + name + `" || exit 1`,
		`echo BNTO:installed=yes`,
	}, "; "), nil
}

func (s *SSH) PutClaude(ctx context.Context, remEnv string, t remenv.Target, version string, program []byte, sum string, progress func(Progress)) error {
	return s.putProgram(ctx, remEnv, t, remenv.ClaudeRoot, "claude", "Claude Code", version, bytes.NewReader(program), int64(len(program)), sum, progress)
}

func (s *SSH) PutCodex(ctx context.Context, remEnv string, t remenv.Target, version string, program []byte, sum string, helper []byte, helperSum string, progress func(Progress)) error {
	if err := s.putProgram(ctx, remEnv, t, remenv.CodexRoot, "codex", "Codex", version, bytes.NewReader(program), int64(len(program)), sum, progress); err != nil {
		return err
	}
	if len(helper) == 0 {
		return nil
	}
	return s.putProgram(ctx, remEnv, t, remenv.CodexRoot, remenv.CodexHelperName, "Codex's code-mode helper", version, bytes.NewReader(helper), int64(len(helper)), helperSum, progress)
}

func (s *SSH) PutOpencode(ctx context.Context, remEnv string, t remenv.Target, version string, program io.Reader, size int64, sum string, progress func(Progress)) error {
	return s.putProgram(ctx, remEnv, t, remenv.OpencodeRoot, "opencode", "OpenCode", version, program, size, sum, progress)
}

func (s *SSH) putProgram(ctx context.Context, remEnv string, t remenv.Target, root, name, words, version string, program io.Reader, size int64, sum string, progress func(Progress)) error {
	seeker, resumes := program.(io.Seeker)
	for range 3 {
		from := int64(0)
		if resumes {
			from = s.programHave(ctx, remEnv, t, root, name, version, sum)
			if from >= size {
				from = 0
			}
			if _, err := seeker.Seek(from, io.SeekStart); err != nil {
				return err
			}
		}
		script, err := programUploadScript(root, name, version, sum, size, from)
		if err != nil {
			return err
		}
		word, err := quoteScript(script)
		if err != nil {
			return err
		}
		r := &countReader{r: program, n: from, base: from, step: func(n int64) {
			progress(Progress{Sent: n, Total: size, Checking: n == size})
		}}
		out, err := s.Run(ctx, remEnv, t, r, "/bin/sh", "-c", word)
		if bad := valueOf(string(out), "badsum"); bad != "" {
			return fmt.Errorf("what arrived on %s has another sum (%s, not %s): nothing was put in place", remEnv, short(bad), short(sum))
		}
		if valueOf(string(out), "moved") != "" && resumes {
			continue
		}
		if err != nil {
			return err
		}
		if have := valueOf(string(out), "short"); have != "" {
			return fmt.Errorf("%s arrived on %s only in part (%s of %d bytes): the next send goes on from there", words, remEnv, have, size)
		}
		if valueOf(string(out), "installed") != "yes" {
			return fmt.Errorf("%s didn't arrive on %s whole", words, remEnv)
		}
		return nil
	}
	return fmt.Errorf("%s changed on %s while it was sent: another send of it runs there", words, remEnv)
}

func (s *SSH) programHave(ctx context.Context, remEnv string, t remenv.Target, root, name, version, sum string) int64 {
	script, err := programHaveScript(root, name, version, sum)
	if err != nil {
		return 0
	}
	word, err := quoteScript(script)
	if err != nil {
		return 0
	}
	out, err := s.Run(ctx, remEnv, t, nil, "/bin/sh", "-c", word)
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(valueOf(string(out), "have"), 10, 64)
	return max(n, 0)
}

func quoteScript(script string) (string, error) {
	if strings.ContainsAny(script, "'!") {
		return "", errors.New("a line bento builds has a quote in it: refused")
	}
	if strings.ContainsAny(script, "\n\r") {
		return "", errors.New("a line bento builds has a line break in it, which csh refuses: refused")
	}
	return "'" + script + "'", nil
}

type Progress struct {
	Sent, Total         int64
	Checking, SettingUp bool
}

type SetupResult struct {
	Units             bool
	Linger, LingerWhy string
	Ended, Handed     string
}

func (s *SSH) Install(ctx context.Context, remEnv string, t remenv.Target, b serverbin.Build, from string, progress func(Progress)) (SetupResult, error) {
	return s.InstallUnder(ctx, remEnv, t, b, "", from, progress)
}

func (s *SSH) InstallUnder(ctx context.Context, remEnv string, t remenv.Target, b serverbin.Build, under, from string, progress func(Progress)) (SetupResult, error) {
	if !macName.MatchString(from) {
		return SetupResult{}, fmt.Errorf("%q is no name bento puts in a remote environment", from)
	}
	script, err := uploadScriptUnder(b.Revision, b.SHA256, randomHex(8), under)
	if err != nil {
		return SetupResult{}, err
	}
	word, err := quoteScript(script)
	if err != nil {
		return SetupResult{}, err
	}
	total := int64(len(b.Program))
	r := &countReader{r: strings.NewReader(string(b.Program)), step: func(n int64) {
		progress(Progress{Sent: n, Total: total, Checking: n == total})
	}}
	out, err := s.Run(ctx, remEnv, t, r, "/bin/sh", "-c", word)
	if bad := valueOf(string(out), "badsum"); bad != "" {
		return SetupResult{}, fmt.Errorf("what arrived on %s has another sum (%s, not %s): nothing was started, and the next try starts over", remEnv, short(bad), short(b.SHA256))
	}
	if err != nil {
		return SetupResult{}, err
	}
	if valueOf(string(out), "installed") != "yes" {
		return SetupResult{}, fmt.Errorf("the server didn't arrive on %s whole: nothing was started", remEnv)
	}
	prog := "~/" + remenv.ProgramPath(b.Revision)
	progress(Progress{Sent: total, Total: total, Checking: true, SettingUp: true})
	out, err = s.Run(ctx, remEnv, t, nil, prog, "setup", from, b.SHA256)
	if err != nil {
		return SetupResult{}, setupRefused(remEnv, string(out), err)
	}
	res := SetupResult{Units: valueOf(string(out), "units") == "ok", Ended: valueOf(string(out), "ended"), Handed: valueOf(string(out), "handed")}
	res.Linger, res.LingerWhy, _ = strings.Cut(valueOf(string(out), "linger"), " ")
	return res, nil
}

func setupRefused(remEnv, out string, err error) error {
	refused := valueOf(out, "refused")
	if refused == "starting" {
		return fmt.Errorf("setting up bento's server on %s: %w", remEnv, remenv.ErrUpdateRefusedStarting)
	}
	if terms, ok := strings.CutPrefix(refused, "streaming "); ok {
		return fmt.Errorf("setting up bento's server on %s: %w", remEnv, &remenv.RefusedStreaming{Terms: strings.Split(terms, ","), Said: err.Error()})
	}
	return fmt.Errorf("setting up bento's server on %s: %w", remEnv, err)
}

func (s *SSH) Uninstall(ctx context.Context, remEnv string, t remenv.Target, rev uint64) ([]remenv.Left, error) {
	out, err := s.Run(ctx, remEnv, t, nil, "~/"+remenv.ProgramPath(rev), "uninstall")
	if err != nil {
		return nil, err
	}
	if valueOf(string(out), "removed") != "yes" {
		return nil, fmt.Errorf("bento's server on %s didn't say it was removed", remEnv)
	}
	return remenv.ParseLeft(string(out)), nil
}

func valueOf(out, key string) string {
	v := ""
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "BNTO:"+key+"="); ok {
			v = strings.TrimSpace(rest)
		}
	}
	return v
}

func short(sum string) string {
	if len(sum) > 12 {
		return sum[:4] + "…" + sum[len(sum)-4:]
	}
	return sum
}

type countReader struct {
	r    io.Reader
	n    int64
	base int64
	step func(int64)
	last time.Time
}

func (c *countReader) Seek(offset int64, whence int) (int64, error) {
	s, ok := c.r.(io.Seeker)
	if !ok {
		return 0, errors.New("the upload can't start over")
	}
	if whence == io.SeekStart {
		offset += c.base
	}
	n, err := s.Seek(offset, whence)
	c.n = n
	return n - c.base, err
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.step != nil && (time.Since(c.last) > 100*time.Millisecond || err == io.EOF) {
		c.last = time.Now()
		c.step(c.n)
	}
	return n, err
}

func RevisionWord(rev uint64) string { return "r" + strconv.FormatUint(rev, 10) }
