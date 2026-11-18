package core

import (
	"path"
	"slices"
	"strings"
)

type Reach struct {
	Know bool `json:"know,omitempty"`
	See  bool `json:"see,omitempty"`
	Read bool `json:"read,omitempty"`
}

func (r Reach) Implied() Reach {
	r.Know = r.Know || r.See || r.Read
	return r
}

func (r Reach) Hidden() bool { return !r.Implied().Know }

func (r Reach) Words() []string {
	r = r.Implied()
	var out []string
	if r.Know {
		out = append(out, ReachKnow)
	}
	if r.See {
		out = append(out, ReachSee)
	}
	if r.Read {
		out = append(out, ReachRead)
	}
	return out
}

func (r Reach) Looser(was Reach) bool {
	r, was = r.Implied(), was.Implied()
	return r.Know && !was.Know || r.See && !was.See || r.Read && !was.Read
}

const (
	ReachKnow        = "know"
	ReachSee         = "see"
	ReachRead        = "read"
	OtherSpacesEvery = "every"
)

func ReachOf(words []string) (Reach, bool) {
	var r Reach
	for _, w := range words {
		switch strings.TrimSpace(w) {
		case ReachKnow:
			r.Know = true
		case ReachSee:
			r.See = true
		case ReachRead:
			r.Read = true
		default:
			return Reach{}, false
		}
	}
	return r.Implied(), true
}

type OtherSpaces struct {
	Every  Reach            `json:"every,omitzero"`
	Spaces map[string]Reach `json:"spaces,omitempty"`
}

func (o OtherSpaces) IsZero() bool { return o.Every == (Reach{}) && len(o.Spaces) == 0 }

func (o OtherSpaces) Equal(p OtherSpaces) bool {
	if o.Every != p.Every || len(o.Spaces) != len(p.Spaces) {
		return false
	}
	for k, v := range o.Spaces {
		if w, ok := p.Spaces[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func (o OtherSpaces) Own(folder string) bool { return o.OwnIn(folder, "") }

func (o OtherSpaces) OwnIn(folder, home string) bool {
	_, ok := o.Spaces[o.keyIn(folder, home)]
	return ok
}

func (o OtherSpaces) keyIn(folder, home string) string {
	want := NormFolder(folder, home)
	for k := range o.Spaces {
		if NormFolder(k, home) == want {
			return k
		}
	}
	return otherKey(folder)
}

func (o OtherSpaces) With(folder string, r Reach) OtherSpaces { return o.WithIn(folder, "", r) }

func (o OtherSpaces) WithIn(folder, home string, r Reach) OtherSpaces {
	out := OtherSpaces{Every: o.Every}
	if len(o.Spaces) > 0 {
		out.Spaces = make(map[string]Reach, len(o.Spaces)+1)
		for k, v := range o.Spaces {
			out.Spaces[k] = v
		}
	}
	if folder == "" {
		out.Every = r.Implied()
		return out
	}
	if out.Spaces == nil {
		out.Spaces = map[string]Reach{}
	}
	out.Spaces[o.keyIn(folder, home)] = r.Implied()
	return out
}

func (o OtherSpaces) Reset(folder string) OtherSpaces { return o.ResetIn(folder, "") }

func (o OtherSpaces) ResetIn(folder, home string) OtherSpaces {
	out := o.WithIn(folder, home, Reach{})
	delete(out.Spaces, o.keyIn(folder, home))
	if len(out.Spaces) == 0 {
		out.Spaces = nil
	}
	return out
}

func (o OtherSpaces) Folders() []string {
	var out []string
	for k := range o.Spaces {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func otherKey(folder string) string { return strings.TrimRight(strings.TrimSpace(folder), "/") }

func (sb Sandbox) EveryOther() Reach {
	r := sb.OtherSpaces.Every
	if sb.Tools == ToolsAll {
		r.Know, r.See = true, true
	}
	return r.Implied()
}

func (sb Sandbox) ReachOf(folder string) Reach { return sb.ReachIn(folder, "") }

func (sb Sandbox) ReachIn(folder, home string) Reach {
	want := NormFolder(folder, home)
	for k, r := range sb.OtherSpaces.Spaces {
		if NormFolder(k, home) == want {
			return r.Implied()
		}
	}
	return sb.EveryOther()
}

func NormFolder(folder, home string) string {
	f := strings.TrimSpace(folder)
	if home != "" && (f == "~" || strings.HasPrefix(f, "~/")) {
		f = strings.TrimRight(home, "/") + strings.TrimPrefix(f, "~")
	}
	if f == "" {
		return ""
	}
	return strings.TrimRight(path.Clean(f), "/")
}

func (s *State) ReachSandbox(sp Space) Sandbox {
	sb := sp.Sandbox
	if sb.Tools == ToolsAll && !s.Sandboxing.Granted(GrantToolsAll, sp.ID, sp.Repo(), "all") {
		sb.Tools = ToolsSpace
	}
	return sb
}

func (s *State) ReachFrom(home, other Space) Reach {
	return s.ReachSandbox(home).ReachIn(other.Path, s.MacHome)
}

func (sb Sandbox) Contains() bool {
	switch sb.Type {
	case SandboxDocker:
		return sb.Docker != DockerSocket
	case SandboxVM:
		return true
	}
	return false
}

func (s *State) ReachBetween(from, to ID) Reach {
	if from == to {
		return Reach{Know: true, See: true, Read: true}
	}
	sp, ok := s.Space(from)
	if !ok {
		return Reach{}
	}
	if !sp.Sandbox.Contains() {
		return Reach{Know: true, See: true}
	}
	other, ok := s.Space(to)
	if !ok {
		return Reach{}
	}
	return s.ReachFrom(sp, other)
}

type SeenBy struct {
	Space  ID
	Reach  Reach
	Always bool
}

func (s *State) WhoSees(id ID) []SeenBy {
	target, ok := s.Space(id)
	if !ok {
		return nil
	}
	var out []SeenBy
	for _, sp := range s.Spaces {
		if sp.ID == id {
			continue
		}
		if !sp.Sandbox.Contains() {
			out = append(out, SeenBy{Space: sp.ID, Reach: Reach{Know: true, See: true}, Always: true})
			continue
		}
		if r := s.ReachFrom(sp, target); !r.Hidden() {
			out = append(out, SeenBy{Space: sp.ID, Reach: r})
		}
	}
	return out
}

func (sb Sandbox) WithOther(folder, home string, r Reach) Sandbox {
	if sb.Tools == ToolsAll {
		sb.OtherSpaces = sb.OtherSpaces.With("", sb.EveryOther())
		sb.Tools = ToolsSpace
	}
	sb.OtherSpaces = sb.OtherSpaces.WithIn(folder, home, r)
	return sb
}

func RunsIn(sb Sandbox) string {
	if sb.Type == SandboxNone {
		return "On your Mac"
	}
	return sb.Type.Name()
}

func RunsWords(sb Sandbox) string {
	switch sb.Type {
	case SandboxMac:
		return "in the Mac sandbox"
	case SandboxDocker:
		if sb.Docker == DockerSocket {
			return "in Docker with your engine's socket"
		}
		return "in Docker"
	case SandboxVM:
		return "in a Private VM"
	}
	return "on your Mac with no sandbox"
}

func (s *State) NewSpaceSeenBy(name string) string {
	var parts []string
	for _, sp := range s.Spaces {
		r := s.ReachSandbox(sp).EveryOther()
		if !sp.Sandbox.Contains() || r.Hidden() {
			continue
		}
		what := "know " + name + " exists"
		switch {
		case r.Read:
			what = "know " + name + " exists, see what is in progress in it and read its files"
		case r.See:
			what = "know " + name + " exists and see what is in progress in it"
		}
		who := sp.Name + "'s"
		if strings.HasSuffix(sp.Name, "s") {
			who = sp.Name + "'"
		}
		parts = append(parts, who+" agents will "+what)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + ". Change it in each space's Settings › Sandbox › Your other spaces."
}
