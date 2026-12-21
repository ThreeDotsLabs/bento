package secrets

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type Value struct{ v string }

func NewValue(s string) Value { return Value{s} }

const mask = "••••"

func (v Value) String() string               { return mask }
func (v Value) GoString() string             { return mask }
func (v Value) MarshalJSON() ([]byte, error) { return []byte(`"` + mask + `"`), nil }
func (v Value) MarshalText() ([]byte, error) { return []byte(mask), nil }
func (v Value) Format(f fmt.State, _ rune)   { _, _ = f.Write([]byte(mask)) }

func (v Value) Empty() bool { return v.v == "" }

func (v Value) Reveal() string { return v.v }

type Sources interface {
	Command(ctx context.Context, dir, command string) (string, error)
	Env(ctx context.Context, name string) (string, error)
	Keychain(item string) (string, error)
	File(path string, keepOut []string) (string, error)
}

type WrittenError struct {
	File, Folder, Space string
}

func (e *WrittenError) Error() string {
	who := "the space's agents"
	if e.Space != "" {
		who = "agents in " + e.Space
	}
	return "Bento doesn't read " + e.File + ": " + who + " can write " + e.Folder + ", so the file could be anything they put there"
}

func Inside(folders []string, home, p string, real func(string) (string, error)) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if home == "" {
			return ""
		}
		p = home + "/" + rest
	}
	p = path.Clean(p)
	at := []string{p}
	if real != nil {
		if d, err := real(path.Dir(p)); err == nil {
			at = append(at, path.Join(d, path.Base(p)))
		}
	}
	for _, c := range folders {
		if c == "" {
			continue
		}
		dirs := []string{c}
		if real != nil {
			if d, err := real(c); err == nil {
				dirs = append(dirs, d)
			}
		}
		for _, d := range dirs {
			for _, f := range at {
				if core.PathWithin(d, f) {
					return c
				}
			}
		}
	}
	return ""
}

var ErrNotApproved = errors.New("not approved on this Mac: approve its exact text in Space Settings")

type May struct {
	Run    func(command string) bool
	Read   func(s core.Secret) error
	Agents Agents
}

type Agents struct {
	Space   string
	Sandbox core.Sandbox
}

var errNoRead = errors.New("nothing says it may be read")

type Resolver struct {
	Sources Sources
	Home    string
	Writes  func(space core.ID, dir string, sb core.Sandbox) []string
	Real    func(string) (string, error)
	Timeout time.Duration
	Now     func() time.Time

	mu    sync.Mutex
	cache map[string]entry
}

type entry struct {
	key    string
	value  Value
	status sandbox.SecretStatus
}

func (r *Resolver) Status(space core.ID, name string) sandbox.SecretStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cache[string(space)+"\x00"+name].status
}

func (r *Resolver) Known(space core.ID) map[string]Value {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]Value{}
	prefix := string(space) + "\x00"
	for k, e := range r.cache {
		if name, ok := strings.CutPrefix(k, prefix); ok && !e.value.Empty() {
			out[name] = e.value
		}
	}
	return out
}

func (r *Resolver) Testing(space core.ID, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := string(space) + "\x00" + name
	e := r.cache[k]
	e.status.Testing = true
	r.set(k, e)
}

func (r *Resolver) set(k string, e entry) {
	if r.cache == nil {
		r.cache = map[string]entry{}
	}
	r.cache[k] = e
}

func sourcesKey(s core.Secret) string {
	var b strings.Builder
	for _, src := range s.Sources {
		b.WriteString(string(src.Kind) + "\x00" + src.Value + "\x01")
	}
	return b.String()
}

func (r *Resolver) Resolve(ctx context.Context, space core.ID, dir string, s core.Secret, may May, fresh bool) (Value, sandbox.SecretStatus) {
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	read := errNoRead
	if may.Read != nil {
		read = may.Read(s)
	}
	if read != nil {
		return Value{}, sandbox.SecretStatus{At: now(), Err: fullStop(upperFirst(said.Of(read)))}
	}
	approved := may.Run
	k := string(space) + "\x00" + s.Name
	key := sourcesKey(s)
	r.mu.Lock()
	if e, ok := r.cache[k]; ok && !fresh && e.key == key && e.status.Resolved {
		r.mu.Unlock()
		return e.value, e.status
	}
	r.mu.Unlock()

	timeout := r.Timeout
	if timeout == 0 {
		timeout = time.Minute
	}
	var errs []string
	for _, src := range s.Sources {
		v, err := r.one(ctx, space, dir, may.Agents, src, approved, timeout)
		if err == nil && strings.TrimSpace(v) != "" {
			st := sandbox.SecretStatus{Resolved: true, At: now(), From: describe(src)}
			value := Value{strings.TrimRight(v, "\r\n")}
			r.mu.Lock()
			r.set(k, entry{key: key, value: value, status: st})
			r.mu.Unlock()
			return value, st
		}
		errs = append(errs, reason(src, err))
	}
	if len(errs) == 0 {
		errs = append(errs, "It has no source.")
	}
	st := sandbox.SecretStatus{At: now(), Err: strings.Join(errs, " ")}
	r.mu.Lock()
	r.set(k, entry{key: key, status: st})
	r.mu.Unlock()
	return Value{}, st
}

func (r *Resolver) writes(space core.ID, dir string, sb core.Sandbox) []string {
	out := []string{dir}
	if r.Writes != nil && dir != "" {
		out = append(out, r.Writes(space, dir, sb)...)
	}
	return out
}

func Written(home, space, p, folder string, real func(string) (string, error)) error {
	homes := []string{home}
	if real != nil && home != "" {
		if r, err := real(home); err == nil && r != home {
			homes = append(homes, r)
		}
	}
	for _, h := range homes {
		if h == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(folder, strings.TrimSuffix(h, "/")+"/"); ok {
			folder = "~/" + rest
			break
		}
	}
	return &WrittenError{File: p, Folder: folder, Space: space}
}

func (r *Resolver) one(ctx context.Context, space core.ID, dir string, agents Agents, src core.SecretSource, approved func(string) bool, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch src.Kind {
	case core.SourceCommand:
		if approved == nil || !approved(src.Value) {
			return "", ErrNotApproved
		}
		v, err := r.Sources.Command(ctx, dir, src.Value)
		if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", waitedOut{limit: timeout}
		}
		return v, err
	case core.SourceEnv:
		return r.Sources.Env(ctx, src.Value)
	case core.SourceKeychain:
		return r.Sources.Keychain(src.Value)
	case core.SourceFile:
		writes := r.writes(space, dir, agents.Sandbox)
		if in := Inside(writes, r.Home, src.Value, r.Real); in != "" {
			return "", Written(r.Home, agents.Space, src.Value, in, r.Real)
		}
		v, err := r.Sources.File(src.Value, writes)
		var in *files.InsideError
		if errors.As(err, &in) {
			return "", Written(r.Home, agents.Space, src.Value, in.Folder, r.Real)
		}
		return v, err
	}
	return "", fmt.Errorf("unknown source %q", src.Kind)
}

func describe(src core.SecretSource) string {
	switch src.Kind {
	case core.SourceCommand:
		fields := strings.Fields(src.Value)
		if len(fields) > 4 {
			fields = append(fields[:4], "…")
		}
		return strings.Join(fields, " ")
	case core.SourceEnv:
		return "$" + src.Value
	case core.SourceKeychain:
		return "Keychain " + src.Value
	}
	return src.Value
}

func reason(src core.SecretSource, err error) string {
	var waited waitedOut
	var written *WrittenError
	switch {
	case errors.As(err, &written):
		return fullStop(written.Error())
	case errors.Is(err, ErrNotApproved):
		return describe(src) + " is " + ErrNotApproved.Error() + "."
	case errors.As(err, &waited):
		return program(src) + " didn't finish in " + limitWords(waited.limit) + ". It may be waiting for you (Touch ID, a sign-in)."
	case err == nil && src.Kind == core.SourceCommand:
		return program(src) + " printed nothing."
	case err == nil && src.Kind == core.SourceEnv:
		return describe(src) + " is empty in your login shell. A variable without export isn't read: export it in ~/.zprofile."
	case err == nil:
		return describe(src) + " is empty."
	}
	switch src.Kind {
	case core.SourceCommand:
		return programWords(program(src), err)
	case core.SourceEnv:
		return programWords(shellOf(err), err)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return describe(src) + " couldn't be read (" + said.Of(pe.Err) + ")."
	}
	return fullStop(upperFirst(said.Of(err)))
}

func programWords(name string, err error) string {
	out := err.Error()
	var k interface{ KeptOutput() string }
	if errors.As(err, &k) {
		out = k.KeptOutput()
	}
	if why := said.Why(out); why != "" {
		return name + " said: " + cut(why)
	}
	return said.Nothing(name, err)
}

func program(src core.SecretSource) string {
	fields := strings.Fields(src.Value)
	if len(fields) == 0 {
		return "the command"
	}
	return strings.ToLower(path.Base(fields[0]))
}

func shellOf(err error) string {
	var p interface{ Program() string }
	if errors.As(err, &p) && p.Program() != "" {
		return p.Program()
	}
	return "the login shell"
}

type waitedOut struct{ limit time.Duration }

func (e waitedOut) Error() string { return "it didn't finish in " + limitWords(e.limit) }

const maxLine = 200

func cut(l string) string {
	if len(l) <= maxLine {
		return l
	}
	n := maxLine
	for n > 0 && !utf8.RuneStart(l[n]) {
		n--
	}
	return l[:n] + "…"
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

func fullStop(s string) string {
	if s == "" || strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

func limitWords(d time.Duration) string {
	switch {
	case d == time.Minute:
		return "a minute"
	case d >= time.Minute && d%time.Minute == 0:
		return fmt.Sprintf("%d minutes", d/time.Minute)
	case d >= time.Second:
		return fmt.Sprintf("%d seconds", d/time.Second)
	}
	return fmt.Sprintf("%d milliseconds", d/time.Millisecond)
}
