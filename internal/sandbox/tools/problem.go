package tools

import (
	"errors"
	"strconv"
)

type ProblemKind int

const (
	OtherProblem ProblemKind = iota
	UnknownTool
	NeedsTool
	NoSuchVersion
)

type Problem struct {
	Kind   ProblemKind
	Text   string
	Newest string
	Need   *Needed
}

type Needed struct {
	Need
	Pick, Have, Use string
}

func (p Problem) Stops() bool { return p.Kind == NeedsTool }

type NoVersionError struct {
	Tool, Spec, Newest string
}

func (e NoVersionError) Error() string { return "no " + e.Tool + " matches " + e.Spec }

func problemOf(err error) Problem {
	var nv NoVersionError
	if errors.As(err, &nv) {
		return Problem{Kind: NoSuchVersion, Text: err.Error(), Newest: nv.Newest}
	}
	return Problem{Text: err.Error()}
}

type StopError struct {
	Name    string
	Problem Problem
}

func (e StopError) Error() string { return "tools." + e.Name + ": " + e.Problem.Text }

func StaticProblem(name string, wanted map[string]string, frozen func(name string) bool) (p Problem, ok bool) {
	if _, pick := Find(name); pick || IsNpm(name) || IsGo(name) || frozen(name) {
		return Problem{}, false
	}
	return Problem{Kind: UnknownTool, Text: strconv.Quote(name) + " isn't in bento's catalogue"}, true
}

func NeedsOf(lock Lock) map[string]Problem {
	out := map[string]Problem{}
	for name, e := range lock {
		var needs []Need
		switch {
		case e.Graph != nil:
			needs = e.Graph.Needs
		case e.GoMod != nil:
			needs = []Need{goNeed(name, e.GoMod)}
		}
		for _, n := range needs {
			pick, ok := PickFor(n.Command)
			if !ok {
				continue
			}
			have, has := lock[pick.Name]
			nd := &Needed{Need: n, Pick: pick.Name}
			switch {
			case !has:
				nd.Use = "lts"
				if pick.LTS == NoLTS {
					nd.Use = "latest"
				}
				out[name] = Problem{Kind: NeedsTool, Need: nd, Text: name + " needs " + pick.Title + " (its command " + n.For + " requires it, and this space doesn't have " + pick.Title + ")"}
			case n.Range != "":
				if in, known := Satisfies(have.Version, n.Range); known && !in {
					nd.Have, nd.Use = have.Version, LowestAbove(have.Version, n.Range)
					out[name] = Problem{Kind: NeedsTool, Need: nd, Text: name + " requires " + pick.Title + " " + n.Range + ", but this space has " + pick.Title + " " + have.Version}
				}
			}
			if _, bad := out[name]; bad {
				break
			}
		}
	}
	return out
}
