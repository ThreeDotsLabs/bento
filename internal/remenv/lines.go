package remenv

import (
	"cmp"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type RootLine struct {
	Title   string
	Note    string
	Command string
	Kind    LineKind
}

type LineKind string

const (
	LineUIDMap   LineKind = "uidmap"
	LineIPTables LineKind = "iptables"
	LineSetFACL  LineKind = "setfacl"
	LineUserBus  LineKind = "userbus"
	LineGit      LineKind = "git"
	LineSubUID   LineKind = "subuid"
	LineSubGID   LineKind = "subgid"
	LineProfile  LineKind = "profile"
	LineUniverse LineKind = "universe"
	LineRepo     LineKind = "repo"
	LinePackage  LineKind = "package"
	LineStart    LineKind = "start"
	LineGroup    LineKind = "group"
	LineRestart  LineKind = "restart"
)

type RootLines struct {
	Why      string
	Lines    []RootLine
	ForAdmin bool
}

func (r RootLines) Script() string {
	var b strings.Builder
	if !r.ForAdmin {
		b.WriteString("sudo ")
	}
	n := len(r.Lines)
	b.WriteString(`sh -c 'b=bento; stop() { echo "$b: line $1 of ` + strconv.Itoa(n) + ` failed, nothing after it ran"; exit 1; }`)
	for i, l := range r.Lines {
		fmt.Fprintf(&b, `; echo "$b %d/%d: %s"; %s || stop %d`, i+1, n, quoteForSh(echoable(l.Title)), quoteForSh(l.Command), i+1)
	}
	fmt.Fprintf(&b, `; echo "$b: %s ran"'`, allRan(n))
	return b.String()
}

func allRan(n int) string {
	if n == 1 {
		return "the line"
	}
	return fmt.Sprintf("all %d lines", n)
}

func quoteForSh(s string) string { return strings.ReplaceAll(s, "'", `'\''`) }

func echoable(s string) string {
	return strings.NewReplacer(`"`, "", "$", "", "`", "", `\`, "").Replace(s)
}

func (r RootLines) RunCommand() string {
	if r.ForAdmin || len(r.Lines) == 0 {
		return ""
	}
	return "\x15" + r.Script() + "\n"
}

func (r RootLines) WhyLabel() string {
	if len(r.Lines) == 1 {
		return "Why this line"
	}
	return "Why these " + r.Count()
}

func (r RootLines) Count() string {
	if len(r.Lines) == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", len(r.Lines))
}

func appendLine(line, file string) string {
	return fmt.Sprintf("echo %q >> %s", line, file)
}

var uidmapPackage = map[string]string{
	"apt":    aptInstall("uidmap"),
	"dnf":    "dnf install -y shadow-utils",
	"yum":    "yum install -y shadow-utils",
	"zypper": "zypper install -y shadow",
	"pacman": "pacman -S --noconfirm shadow",
}

var iptablesPackage = map[string]string{
	"apt":    aptInstall("iptables"),
	"dnf":    "dnf install -y iptables-nft",
	"yum":    "yum install -y iptables",
	"zypper": "zypper install -y iptables",
	"pacman": "pacman -S --noconfirm iptables",
}

var setfaclPackage = map[string]string{
	"apt":    aptInstall("acl"),
	"dnf":    "dnf install -y acl",
	"yum":    "yum install -y acl",
	"zypper": "zypper install -y acl",
	"pacman": "pacman -S --noconfirm acl",
}

func setfaclLine(f Facts) (l RootLine, ok bool, why string) {
	pkg, known := setfaclPackage[f.Packages]
	if !known {
		return RootLine{}, false, "bento has no line for this system's packages to bring setfacl"
	}
	return RootLine{Title: "What lets the sandbox's user into your folders", Note: "one small system package", Command: pkg, Kind: LineSetFACL}, true, ""
}

func setfaclSays(remEnv string) string {
	return "Bento lets the sandbox's user into your folders with setfacl, a system program, and " + remEnv + " has none yet."
}

func withSetFACL(lines RootLines, f Facts, remEnv string, pos int) (RootLines, bool, string) {
	if !f.NeedsSetFACL() {
		return lines, true, ""
	}
	l, ok, why := setfaclLine(f)
	if !ok {
		return RootLines{}, false, why
	}
	lines.Lines = slices.Insert(slices.Clone(lines.Lines), pos, l)
	lines.Why = strings.TrimSpace(lines.Why + " " + setfaclSays(remEnv))
	return lines, true, ""
}

var gitPackage = map[string]string{
	"apt":    aptInstall("git"),
	"dnf":    "dnf install -y git",
	"yum":    "yum install -y git",
	"zypper": "zypper install -y git",
	"pacman": "pacman -S --noconfirm git",
}

func gitLine(f Facts) (l RootLine, ok bool, why string) {
	pkg, known := gitPackage[f.Packages]
	if !known {
		return RootLine{}, false, "bento has no line for this system's packages to bring git"
	}
	return RootLine{Title: "git, which Bento keeps your clones and worktrees with", Note: "the system's own package", Command: pkg, Kind: LineGit}, true, ""
}

func gitSays(remEnv string) string {
	return "Bento keeps your clones and worktrees on " + remEnv + " with git, and " + remEnv + " has none yet."
}

func withLacking(lines RootLines, f Facts, remEnv string, aclPos int) (RootLines, bool, string) {
	var git RootLine
	if f.NeedsGit() {
		l, ok, why := gitLine(f)
		if !ok {
			return RootLines{}, false, why
		}
		git = l
	}
	lines, ok, why := withSetFACL(lines, f, remEnv, aclPos)
	if !ok {
		return RootLines{}, false, why
	}
	if f.NeedsGit() {
		lines.Lines = slices.Insert(slices.Clone(lines.Lines), 0, git)
		lines.Why = strings.TrimSpace(gitSays(remEnv) + " " + lines.Why)
	}
	return lines, true, ""
}

func LackingLines(f Facts, remEnv string) (RootLines, bool, string) {
	l, ok, why := withLacking(RootLines{ForAdmin: !f.CanSudo()}, f, remEnv, 0)
	if !ok || len(l.Lines) == 0 {
		return RootLines{}, ok, why
	}
	return l, true, ""
}

func AccountLackingLines(f Facts, remEnv string) (RootLines, bool, string) {
	l := RootLines{ForAdmin: !f.CanSudo()}
	if f.NeedsUserBus() {
		l.Lines, l.Why = []RootLine{userBusLine()}, userBusSays(remEnv)
	}
	l, ok, why := withLacking(l, f, remEnv, len(l.Lines))
	if !ok || len(l.Lines) == 0 {
		return RootLines{}, ok, why
	}
	return l, true, ""
}

func userBusLine() RootLine {
	return RootLine{Title: "What Docker starts a container through", Note: "one small system package", Command: aptInstall("dbus-user-session"), Kind: LineUserBus}
}

func userBusSays(remEnv string) string {
	return "Docker starts each container through the account's own D-Bus, which Debian keeps in a package of its own, and " + remEnv + " has none yet."
}

const aptLock = "-o DPkg::Lock::Timeout=300"

func aptInstall(pkgs string) string {
	return "apt-get " + aptLock + " update && DEBIAN_FRONTEND=noninteractive apt-get " + aptLock + " install -y " + pkgs
}

func freeRange(taken []IDRange) IDRange {
	sorted := slices.Clone(taken)
	slices.SortFunc(sorted, func(a, b IDRange) int { return cmp.Compare(a.Start, b.Start) })
	const count = 65536
	start := 100000
	for _, r := range sorted {
		if r.End() <= start {
			continue
		}
		if r.Start >= start+count {
			break
		}
		start = r.End()
	}
	return IDRange{Start: start, Count: count}
}

func AccountDockerLines(f Facts, remEnv string) (lines RootLines, ok bool, why string) {
	lines.ForAdmin = !f.CanSudo()
	name := Name(f.Account, remEnv)
	if !f.NewUIDMap {
		pkg, known := uidmapPackage[f.Packages]
		if !known {
			return RootLines{}, false, "bento has no line for this system's packages to bring newuidmap"
		}
		lines.Lines = append(lines.Lines, RootLine{Title: "The helper that sets up a container's users", Note: "one small system package", Command: pkg, Kind: LineUIDMap})
	}
	if f.NeedsIPTables() {
		pkg, known := iptablesPackage[f.Packages]
		if !known {
			return RootLines{}, false, "bento has no line for this system's packages to bring iptables"
		}
		lines.Lines = append(lines.Lines, RootLine{Title: "What Docker sets up a container's network with", Note: "one small system package", Command: pkg, Kind: LineIPTables})
	}
	if f.NeedsUserBus() {
		lines.Lines = append(lines.Lines, userBusLine())
	}
	aclPos := len(lines.Lines)
	if !f.SubUID.Enough() || !f.SubGID.Enough() {
		if !ValidAccount(f.Account) {
			return RootLines{}, false, fmt.Sprintf("bento writes no line for an account named %q", f.Account)
		}
		r := freeRange(f.SubTaken)
		entry := fmt.Sprintf("%s:%d:%d", f.Account, r.Start, r.Count)
		if !f.SubUID.Enough() {
			lines.Lines = append(lines.Lines, RootLine{Title: "A range of spare user ids for " + name, Note: "one line in a system file", Command: appendLine(entry, "/etc/subuid"), Kind: LineSubUID})
		}
		if !f.SubGID.Enough() {
			lines.Lines = append(lines.Lines, RootLine{Title: "The same range for its groups", Note: "nobody else's account changes", Command: appendLine(entry, "/etc/subgid"), Kind: LineSubGID})
		}
	}
	if NeedsProfile(f) {
		l, ok := profileLine(f)
		if !ok {
			return RootLines{}, false, fmt.Sprintf("bento writes no line for a home at %q", f.Home)
		}
		lines.Lines = append(lines.Lines, l)
	}
	var says []string
	if !f.NewUIDMap || !f.SubUID.Enough() || !f.SubGID.Enough() || NeedsProfile(f) {
		w := fmt.Sprintf("A container has several users inside (root, www-data, your image's own). Linux lets an ordinary account run one only with a helper and a range of spare ids, and %s has %s.", remEnv, missingWhy(f))
		if NeedsProfile(f) {
			w += " On Ubuntu 23.10 and newer, AppArmor also lets only a program it names make them: root names bento's rootlesskit, and nothing else."
		}
		says = append(says, w)
	}
	if f.NeedsIPTables() {
		says = append(says, "Docker sets up a container's network with iptables, a system program, and "+remEnv+" has none yet.")
	}
	if f.NeedsUserBus() {
		says = append(says, userBusSays(remEnv))
	}
	lines.Why = strings.Join(says, " ")
	lines, ok, why = withLacking(lines, f, remEnv, aclPos)
	if !ok || len(lines.Lines) == 0 {
		return RootLines{}, ok, why
	}
	return lines, true, ""
}

func (r RootLines) PlanHead(remEnv string) string {
	these := "these lines"
	if len(r.Lines) == 1 {
		these = "this line"
	}
	if r.ForAdmin {
		return "Set Up stops at step 2 with " + these + ", for an admin of " + remEnv + " to run as root."
	}
	return "Set Up stops at step 2 with " + these + " and a Run button. Nothing runs before you press it."
}

func missingWhy(f Facts) string {
	switch rng := !f.SubUID.Enough() || !f.SubGID.Enough(); {
	case !f.NewUIDMap && rng:
		return "neither yet"
	case !f.NewUIDMap:
		return "no helper yet"
	case rng:
		return "no range yet"
	}
	return "both"
}

func NeedsProfile(f Facts) bool { return f.AppArmorUserns && !f.RootlessProfile }

var homePath = regexp.MustCompile(`^(/[A-Za-z0-9_.-]+)+$`)

func ProfileFile(home string) string {
	p := strings.TrimPrefix(path.Join(home, DockerBin, "rootlesskit"), "/")
	return "/etc/apparmor.d/" + strings.ReplaceAll(p, "/", ".")
}

func profileLine(f Facts) (RootLine, bool) {
	if !homePath.MatchString(f.Home) || strings.Contains(f.Home, "/../") || strings.HasSuffix(f.Home, "/..") {
		return RootLine{}, false
	}
	prog := path.Join(f.Home, DockerBin, "rootlesskit")
	file := ProfileFile(f.Home)
	return RootLine{
		Title:   "An AppArmor profile for bento's rootlesskit",
		Note:    "only " + prog + " may make a container's users; as Docker's rootless guide does on Ubuntu 23.10 and newer",
		Command: `printf 'abi <abi/4.0>,\ninclude <tunables/global>\n"` + prog + `" flags=(unconfined) {\n  userns,\n}\n' > ` + file + " && apparmor_parser -r " + file,
		Kind:    LineProfile,
	}, true
}

func MachineDockerLines(f Facts, remEnv string) (lines RootLines, ok bool, why string) {
	if !ValidAccount(f.Account) {
		return RootLines{}, false, fmt.Sprintf("bento writes no line for an account named %q", f.Account)
	}
	lines.ForAdmin = !f.CanSudo()
	name := Name(f.Account, remEnv)
	install, ok := installLines(f)
	if !ok {
		return RootLines{}, false, "bento has no lines for " + firstNonEmpty(f.OS, "this system") + ": Docker's install guide has its own"
	}
	lines.Lines = append(lines.Lines, install...)
	aclPos := len(lines.Lines)
	lines.Lines = append(lines.Lines, startLine(f))
	if JoinsDockerGroup(f) {
		lines.Lines = append(lines.Lines, RootLine{Title: name + " into its docker group", Note: "which can act as root on " + remEnv, Command: "groupadd -f docker && usermod -aG docker " + f.Account, Kind: LineGroup})
		if l, ok := restartLine(f, lines.ForAdmin); ok {
			lines.Lines = append(lines.Lines, l)
		}
	}
	lines.Why = "The machine's Docker is installed for the whole machine by root. Whoever is in its docker group can start containers that act as root on " + remEnv + "."
	return withLacking(lines, f, remEnv, aclPos)
}

func System(f Facts) string {
	ids := append([]string{f.OSID}, f.OSLike...)
	for _, id := range ids {
		switch id {
		case "ubuntu", "debian", "fedora", "amzn":
			return id
		case "rhel", "rocky", "almalinux", "centos":
			return "rhel"
		}
	}
	switch f.Packages {
	case "apt":
		return "debian"
	case "dnf":
		return "fedora"
	}
	return ""
}

func installLines(f Facts) ([]RootLine, bool) {
	pkg := func(title, note, cmd string) RootLine {
		return RootLine{Title: title, Note: note, Command: cmd, Kind: LinePackage}
	}
	switch System(f) {
	case "ubuntu":
		var out []RootLine
		if !f.Universe {
			out = append(out, RootLine{Title: "Ubuntu's universe, where docker.io is", Note: "an archive of Ubuntu's own, off on this machine; software-properties-common first, which has add-apt-repository and isn't on a minimal Ubuntu", Command: aptInstall("software-properties-common") + " && add-apt-repository -y universe", Kind: LineUniverse})
		}
		return append(out, pkg("Docker from the system's own packages", "Ubuntu's docker.io, signed by Ubuntu; the package lists read first, as a fresh machine has none", aptInstall("docker.io"))), true
	case "debian":
		return []RootLine{pkg("Docker from the system's own packages", "Debian's docker.io, signed by Debian; the package lists read first, as a fresh machine has none", aptInstall("docker.io"))}, true
	case "fedora":
		return []RootLine{pkg("Docker from the system's own packages", "Fedora's moby-engine, signed by Fedora", "dnf install -y moby-engine")}, true
	case "amzn":
		return []RootLine{pkg("Docker from the system's own packages", "Amazon Linux's docker, signed by Amazon", "dnf install -y docker")}, true
	case "rhel":
		return []RootLine{
			{Title: "Docker's own package source", Note: "download.docker.com, signed by Docker", Command: "dnf install -y dnf-plugins-core && dnf config-manager --add-repo https://download.docker.com/linux/rhel/docker-ce.repo", Kind: LineRepo},
			pkg("Docker from it", "Docker's docker-ce and what it runs on", "dnf install -y docker-ce docker-ce-cli containerd.io"),
		}, true
	}
	return nil, false
}

func startLine(f Facts) RootLine {
	if !f.Systemd {
		return RootLine{Title: "Starts it", Note: "this machine has no systemd: it doesn't start at boot by itself", Command: "service docker start", Kind: LineStart}
	}
	return RootLine{Title: "Starts it, and at every boot", Note: "a service of the machine", Command: "systemctl enable --now docker", Kind: LineStart}
}

func DocsURL(f Facts, rootless bool) string {
	if rootless {
		return "https://docs.docker.com/engine/security/rootless/"
	}
	switch System(f) {
	case "ubuntu", "debian", "fedora", "rhel":
		return "https://docs.docker.com/engine/install/" + System(f) + "/"
	}
	return "https://docs.docker.com/engine/install/"
}

func JoinsDockerGroup(f Facts) bool {
	g := groupOf(f.Groups, "docker")
	return g == nil || !slices.Contains(g.Members, f.Account)
}

func StartedBeforeJoin(host, account string) string {
	return "Bento's server on " + host + " started before " + account + " joined docker"
}

func RestartWhy(host, account string) string {
	return StartedBeforeJoin(host, account) + ": it gets the group when what systemd runs for " + account + " starts again."
}

func RestartLines(f Facts) (RootLines, bool) {
	forAdmin := !f.CanSudo()
	l, ok := restartLine(f, forAdmin)
	if !ok {
		return RootLines{}, false
	}
	return RootLines{ForAdmin: forAdmin, Lines: []RootLine{l}}, true
}

func restartLine(f Facts, forAdmin bool) (RootLine, bool) {
	if !f.Systemd || f.UID <= 0 || !ValidAccount(f.Account) {
		return RootLine{}, false
	}
	note := "with everything systemd runs for " + f.Account
	if !forAdmin {
		note += "; this terminal ends with it"
	}
	return RootLine{
		Title:   "Bento's server starts again, in " + f.Account + "'s new groups",
		Note:    note,
		Command: "systemctl restart user@" + strconv.Itoa(f.UID) + ".service",
		Kind:    LineRestart,
	}, true
}

func (r RootLines) Restarts() bool {
	return slices.ContainsFunc(r.Lines, func(l RootLine) bool {
		return strings.HasPrefix(l.Command, "systemctl restart user@")
	})
}

func GroupLine(f Facts, remEnv string) (lines RootLines, ok bool, why string) {
	if !ValidAccount(f.Account) {
		return RootLines{}, false, fmt.Sprintf("bento writes no line for an account named %q", f.Account)
	}
	group := f.Docker.Machine.SocketGroup
	switch {
	case group == "root":
		return RootLines{}, false, "its socket is root's only: bento doesn't change who owns it"
	case group == "":
		group = "docker"
	}
	if g := groupOf(f.Groups, group); g != nil && g.Directory {
		return RootLines{}, false, "its " + group + " group comes from a directory: an admin of it adds " + f.Account + " there, then Check Again"
	}
	name := Name(f.Account, remEnv)
	lines.ForAdmin = !f.CanSudo()
	lines.Lines = []RootLine{{Title: name + " into its " + group + " group", Note: "which can act as root on " + remEnv, Command: "usermod -aG " + group + " " + f.Account, Kind: LineGroup}}
	if l, ok := restartLine(f, lines.ForAdmin); ok {
		lines.Lines = append(lines.Lines, l)
	}
	lines.Why = "Docker is on " + remEnv + " already, installed for the whole machine by root. Whoever is in its " + group + " group can start containers that act as root on " + remEnv + "."
	return withLacking(lines, f, remEnv, 0)
}

func LingerLine(f Facts) (RootLines, bool) {
	if !ValidAccount(f.Account) {
		return RootLines{}, false
	}
	return RootLines{
		ForAdmin: true,
		Lines: []RootLine{{
			Title:   "lets this account's services keep running after its last connection closes",
			Command: "loginctl enable-linger " + f.Account,
		}},
	}, true
}

func StartDockerLine(f Facts, remEnv string) (RootLines, bool, string) {
	return withLacking(RootLines{ForAdmin: !f.CanSudo(), Lines: []RootLine{{
		Title: "Starts the machine's Docker, and at every boot", Note: "a service of the machine",
		Command: "systemctl enable --now docker", Kind: LineStart,
	}}}, f, remEnv, 0)
}

func CPULimitHolds(f Facts, docker DockerAnswer) bool {
	return docker == AnswerMachine || !f.DelegatedRead || slices.Contains(f.Delegated, "cpu")
}

func DelegateLines(f Facts) (RootLines, bool) {
	if f.UID <= 0 {
		return RootLines{}, false
	}
	uid := strconv.Itoa(f.UID)
	var lines []RootLine
	if !f.DelegateFile {
		lines = append(lines,
			RootLine{Title: "Makes the folder for one setting", Note: "of systemd's services for accounts", Command: "mkdir -p /etc/systemd/system/user@.service.d"},
			RootLine{Title: "The setting itself", Note: "every account's services may limit CPU, memory and processes; bento writes this file only if it isn't there yet", Command: "printf '[Service]\\nDelegate=cpu cpuset io memory pids\\n' > " + delegateFile})
	}
	lines = append(lines,
		RootLine{Title: "Tells systemd to read it", Note: "nothing else restarts", Command: "systemctl daemon-reload"},
		RootLine{Title: "This account's services start again with it", Note: "its agents there and bento's server stop; the server comes back by itself", Command: "systemctl restart user@" + uid + ".service"})
	return RootLines{
		Why:      "Docker in this account limits what systemd lets this account's services limit. Root gives it the CPU's share with one file, the same for every account's services there.",
		ForAdmin: !f.CanSudo(),
		Lines:    lines,
	}, true
}

const delegateFile = "/etc/systemd/system/user@.service.d/bento-delegate.conf"
