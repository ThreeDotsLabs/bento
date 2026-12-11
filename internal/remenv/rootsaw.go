package remenv

import (
	"errors"
	"fmt"
	"strings"
)

var rootErrors = []struct {
	words []string
	title string
	fix   string
}{
	{[]string{"are you root?", "must be root", "Permission denied", "need to be root", "This command has to be run with superuser privileges"},
		"it didn't run as root", "Run the block as root, or with sudo in front of it."},
	{[]string{"Could not get lock", "is held by process", "Unable to acquire the dpkg frontend lock"},
		"apt was busy", "Ubuntu's own updates hold it for a few minutes after a machine starts. Run the block again: it waits up to 5 minutes for them."},
	{[]string{"Unable to locate package", "has no installation candidate"},
		"apt doesn't know the package", "Its package lists weren't read, or the archive that has it is off. The block reads the lists first, and turns universe on where it is off: run the whole block, not a line of it."},
	{[]string{"Temporary failure resolving", "Could not resolve", "Network is unreachable", "Failed to download metadata", "Cannot download repomd.xml"},
		"the machine can't reach its package archive", "No DNS or no network there. Once it reaches the internet, run the block again."},
	{[]string{"group 'docker' does not exist"},
		"the docker group wasn't there yet", "Docker's package makes it, and the block makes it where one doesn't: run the whole block, not a line of it."},
	{[]string{"Invalid operation", "command not found", ": not found"},
		"a line wasn't the one bento wrote", "A command was typed with a slip, or this system lacks a program it uses. Copy the block with Copy and paste it whole."},
	{[]string{"apparmor_parser", "AppArmor parser error"},
		"AppArmor refused the profile", "This system's AppArmor may be older than the profile's format. Docker's rootless guide has the steps for it."},
}

type RootSaw struct {
	Known bool
	Title string
	Fix   string
	Line  int
}

func ReadRootSaw(text string) RootSaw {
	r := RootSaw{Line: FailedLine(text)}
	low := strings.ToLower(text)
	for _, e := range rootErrors {
		for _, w := range e.words {
			if strings.Contains(low, strings.ToLower(w)) {
				r.Known, r.Title, r.Fix = true, e.title, e.fix
				return r
			}
		}
	}
	return r
}

func RootStopped(remEnv, root, out string, err error) *Failed {
	var own []string
	for line := range strings.Lines(out) {
		if l := strings.TrimSpace(line); strings.HasPrefix(l, "bento: ") || bentoStep(l) {
			continue
		}
		own = append(own, line)
	}
	for in := errors.Unwrap(err); in != nil; in = errors.Unwrap(in) {
		err = in
	}
	f := FailedBy("Root's lines on "+remEnv+" stopped.", root, strings.Join(own, ""), err)
	f.Output = KeptOutput(out)
	return f
}

func bentoStep(line string) bool {
	var n, of int
	_, err := fmt.Sscanf(line, "bento %d/%d:", &n, &of)
	return err == nil
}

func (r RootSaw) Sentence() string {
	if !r.Known {
		return ""
	}
	t := strings.ToUpper(r.Title[:1]) + r.Title[1:]
	if r.Line > 0 {
		t = fmt.Sprintf("Line %d: %s", r.Line, r.Title)
	}
	return t + ". " + r.Fix
}

func AgentTask(remEnv string, f Facts, answer DockerAnswer, l *RootLines, marks []LineMark, saw string) string {
	var b strings.Builder
	what := "Docker in the account " + Name(f.Account, remEnv) + " (rootless, bento's own archives into ~/bin)"
	if answer == AnswerMachine {
		what = "the machine's Docker on " + remEnv + ", with " + f.Account + " in its docker group"
	}
	fmt.Fprintf(&b, "bento's setup of the remote environment %s waits at step 2 for root's lines that give %s, and they didn't work.\n\n", remEnv, what)
	b.WriteString("What bento read of the host:\n")
	for _, kv := range [][2]string{
		{"system", strings.TrimSpace(f.OS + " (ID " + f.OSID + ", ID_LIKE " + strings.Join(f.OSLike, " ") + ", " + f.Codename + ")")},
		{"processor", f.Arch},
		{"package manager", f.Packages},
		{"Ubuntu's universe on", yesNo(f.Universe)},
		{"AppArmor limits user namespaces", yesNo(f.AppArmorUserns)},
		{"the account may use sudo", sudoRead(f)},
		{"newuidmap", yesNo(f.NewUIDMap)},
		{"iptables on the PATH Docker in the account gets", readYesNo(f.IPTablesRead, f.IPTables)},
		{"setfacl on the PATH bento's server gets", readYesNo(f.SetFACLRead, f.SetFACL)},
		{"the account's own D-Bus (a dbus.socket user unit, or its socket in the session folder)", readYesNo(f.UserBusRead, f.UserBus)},
		{"git on the PATH bento's server gets", gitRead(f)},
	} {
		fmt.Fprintf(&b, "- %s: %s\n", kv[0], kv[1])
	}
	if l != nil && len(l.Lines) > 0 {
		b.WriteString("\nThe lines bento gave root, and what its last look found:\n")
		for i, line := range l.Lines {
			found := ""
			if i < len(marks) && marks[i].Found != "" {
				found = " (" + marks[i].Found + ")"
			}
			fmt.Fprintf(&b, "%d. %s%s\n   %s\n", i+1, line.Title, found, line.Command)
		}
	}
	if s := strings.TrimSpace(saw); s != "" {
		b.WriteString("\nWhat root saw:\n```\n" + s + "\n```\n")
	}
	b.WriteString("\nFind why, and write lines root can run there instead, each with what it does. Don't run anything on " + remEnv + ": the user gives the lines to root, and bento's Check Again looks when they ran.")
	return b.String()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func sudoRead(f Facts) string {
	if f.SudoMissing() {
		return "no, sudo missing (the account is in a sudo group)"
	}
	return yesNo(f.CanSudo())
}

func gitRead(f Facts) string {
	if f.GitRead && f.Git != "" {
		return "yes, " + f.Git
	}
	return readYesNo(f.GitRead, f.Git != "")
}

func readYesNo(read, b bool) string {
	if !read {
		return "not read"
	}
	return yesNo(b)
}
