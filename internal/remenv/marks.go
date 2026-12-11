package remenv

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type LineState int

const (
	LineOpen LineState = iota
	LineDone
	LineFailed
	LineUnseen
)

type LineMark struct {
	State LineState `json:"state"`
	Found string    `json:"found,omitempty"`
}

func Marks(l RootLines, f Facts, failedAt int) []LineMark {
	marks := make([]LineMark, len(l.Lines))
	for i, line := range l.Lines {
		done, seen, yes, no := lineThere(line.Kind, f)
		switch {
		case !seen:
			marks[i] = LineMark{State: LineUnseen, Found: no}
		case done:
			marks[i] = LineMark{State: LineDone, Found: yes}
		default:
			marks[i] = LineMark{State: LineOpen, Found: no}
		}
	}
	for i := range marks {
		if l.Lines[i].Kind == LineRepo && laterDone(marks, i) {
			marks[i] = LineMark{State: LineDone, Found: "its package came from it"}
		}
	}
	for i := range marks {
		switch {
		case failedAt == i+1 && marks[i].State != LineDone:
			marks[i].State = LineFailed
			if marks[i].Found == "" || l.Lines[i].Kind == LineRepo || l.Lines[i].Kind == LineRestart {
				marks[i].Found = "the block stopped at line " + fmt.Sprint(i+1)
			}
		case marks[i].State == LineOpen && laterDone(marks, i):
			marks[i].State = LineFailed
		}
	}
	return marks
}

func laterDone(marks []LineMark, i int) bool {
	return slices.ContainsFunc(marks[i+1:], func(m LineMark) bool { return m.State == LineDone })
}

func lineThere(kind LineKind, f Facts) (done, seen bool, yes, no string) {
	m := f.Docker.Machine
	switch kind {
	case LineUIDMap:
		return f.NewUIDMap, true, "newuidmap is there", "newuidmap missing"
	case LineIPTables:
		return f.IPTables, f.IPTablesRead, "iptables is there", "iptables missing"
	case LineSetFACL:
		return f.SetFACL, f.SetFACLRead, "setfacl is there", "setfacl missing"
	case LineUserBus:
		return f.UserBus, f.UserBusRead, "the account's D-Bus is there", "the account's D-Bus missing"
	case LineGit:
		return f.Git != "", f.GitRead, "git is there", "git missing"
	case LineSubUID:
		return f.SubUID.Enough(), true, "spare user ids are there", "no spare user ids yet"
	case LineSubGID:
		return f.SubGID.Enough(), true, "spare group ids are there", "no spare group ids yet"
	case LineProfile:
		return f.RootlessProfile, true, "the profile is there", "no profile for rootlesskit yet"
	case LineUniverse:
		return f.Universe, true, "universe is on", "universe still off"
	case LinePackage:
		return m.Path != "", true, "docker is there", "no docker program yet"
	case LineStart:
		return m.Running, true, "Docker runs", "Docker isn't running"
	case LineGroup:
		return !JoinsDockerGroup(f), true, f.Account + " is in docker", f.Account + " isn't in docker yet"
	case LineRepo:
		return false, false, "", "seen when Docker's package lands"
	case LineRestart:
		return false, false, "", "the next step tells"
	}
	return false, false, "", "bento can't see this one"
}

func (r RootLines) Left(marks []LineMark) RootLines {
	if len(marks) != len(r.Lines) {
		return r
	}
	out := r
	out.Lines = nil
	for i, l := range r.Lines {
		if marks[i].State != LineDone {
			out.Lines = append(out.Lines, l)
		}
	}
	return out
}

func AllDone(marks []LineMark) bool {
	return !slices.ContainsFunc(marks, func(m LineMark) bool { return m.State == LineOpen || m.State == LineFailed })
}

func CheckedWords(at time.Time, marks []LineMark) string {
	var missing []string
	failed := 0
	for i, m := range marks {
		if m.State == LineOpen || m.State == LineFailed {
			missing = append(missing, m.Found)
		}
		if m.State == LineFailed && failed == 0 {
			failed = i + 1
		}
	}
	w := "Checked " + at.Format("15:04") + ": "
	if len(missing) == 0 {
		return w + "everything bento can see is there."
	}
	w += strings.Join(missing, ", ") + "."
	if failed > 0 {
		w += fmt.Sprintf(" Line %d didn't run or failed: run the block again, which leaves out what landed.", failed)
	}
	return w
}

func FailedLine(output string) int {
	i := strings.LastIndex(output, "bento: line ")
	if i < 0 {
		return 0
	}
	var n, of int
	if _, err := fmt.Sscanf(output[i:], "bento: line %d of %d failed", &n, &of); err != nil {
		return 0
	}
	return n
}

func HostRead(f Facts, answer DockerAnswer) string {
	parts := []string{firstNonEmpty(f.OS, "a system bento couldn't name")}
	if f.NeedsGit() {
		parts = append(parts, "git missing")
	}
	if f.SudoMissing() {
		parts = append(parts, "sudo missing")
	}
	if answer == AnswerMachine {
		parts = append(parts, machineRead(f)...)
		if f.NeedsSetFACL() {
			parts = append(parts, "setfacl missing")
		}
		return "bento read: " + strings.Join(parts, " · ")
	}
	if f.AppArmorUserns {
		w := "AppArmor limits user namespaces"
		if f.RootlessProfile {
			w += ", rootlesskit's profile there"
		}
		parts = append(parts, w)
	}
	if f.IPTablesRead {
		if f.IPTables {
			parts = append(parts, "iptables there")
		} else {
			parts = append(parts, "iptables missing")
		}
	}
	if f.SetFACLRead {
		if f.SetFACL {
			parts = append(parts, "setfacl there")
		} else {
			parts = append(parts, "setfacl missing")
		}
	}
	if f.NeedsUserBus() {
		parts = append(parts, "the account's D-Bus missing")
	}
	if f.NewUIDMap {
		parts = append(parts, "newuidmap there")
	} else {
		parts = append(parts, "newuidmap missing")
	}
	if f.SubUID.Enough() {
		parts = append(parts, fmt.Sprintf("%s has ids %d–%d", firstNonEmpty(f.Account, "the account"), f.SubUID.Start, f.SubUID.End()-1))
	} else {
		parts = append(parts, "no spare ids for "+firstNonEmpty(f.Account, "the account"))
	}
	return "bento read: " + strings.Join(parts, " · ")
}

func machineRead(f Facts) []string {
	m := f.Docker.Machine
	switch {
	case m.Path == "" && System(f) == "ubuntu" && !f.Universe:
		return []string{"universe off", "no Docker there"}
	case m.Path == "":
		return []string{"no Docker there"}
	case !m.Running:
		return []string{dockerThere(m.Version) + ", not running"}
	case m.Denied:
		return []string{firstNonEmpty(f.Account, "the account") + " isn't in its " + firstNonEmpty(m.SocketGroup, "docker") + " group"}
	}
	return []string{dockerThere(firstNonEmpty(m.Server, m.Version))}
}

func dockerThere(v string) string {
	if v == "" {
		return "Docker there"
	}
	return "Docker " + shortVersion(v) + " there"
}
