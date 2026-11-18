package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
	File(path string) (string, error)
}

var ErrNotApproved = errors.New("not approved on this Mac: approve its exact text in Space Settings")

type Resolver struct {
	Sources Sources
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

func (r *Resolver) Resolve(ctx context.Context, space core.ID, dir string, s core.Secret, approved func(string) bool, fresh bool) (Value, sandbox.SecretStatus) {
	k := string(space) + "\x00" + s.Name
	key := sourcesKey(s)
	r.mu.Lock()
	if e, ok := r.cache[k]; ok && !fresh && e.key == key && e.status.Resolved {
		r.mu.Unlock()
		return e.value, e.status
	}
	r.mu.Unlock()

	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	timeout := r.Timeout
	if timeout == 0 {
		timeout = time.Minute
	}
	var errs []string
	for _, src := range s.Sources {
		v, err := r.one(ctx, dir, src, approved, timeout)
		if err == nil && strings.TrimSpace(v) != "" {
			st := sandbox.SecretStatus{Resolved: true, At: now(), From: describe(src)}
			value := Value{strings.TrimRight(v, "\r\n")}
			r.mu.Lock()
			r.set(k, entry{key: key, value: value, status: st})
			r.mu.Unlock()
			return value, st
		}
		if err == nil {
			err = errors.New("empty")
		}
		errs = append(errs, describe(src)+": "+firstLine(err.Error()))
	}
	if len(errs) == 0 {
		errs = append(errs, "no source")
	}
	st := sandbox.SecretStatus{At: now(), Err: strings.Join(errs, "; ")}
	r.mu.Lock()
	r.set(k, entry{key: key, status: st})
	r.mu.Unlock()
	return Value{}, st
}

func (r *Resolver) one(ctx context.Context, dir string, src core.SecretSource, approved func(string) bool, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch src.Kind {
	case core.SourceCommand:
		if approved == nil || !approved(src.Value) {
			return "", ErrNotApproved
		}
		return r.Sources.Command(ctx, dir, src.Value)
	case core.SourceEnv:
		return r.Sources.Env(ctx, src.Value)
	case core.SourceKeychain:
		return r.Sources.Keychain(src.Value)
	case core.SourceFile:
		return r.Sources.File(src.Value)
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

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}
