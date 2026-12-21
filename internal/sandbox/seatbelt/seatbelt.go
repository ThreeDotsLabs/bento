package seatbelt

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type Policy struct {
	Worktree       string
	Git            sandbox.GitFacts
	Level          core.GitLevel
	Worktrees      core.WorktreesMode
	Home           string
	Reads          []string
	Writes         []string
	Own            []string
	ReadFiles      []string
	WriteFiles     []string
	Deny           []string
	BentoReadFiles []string
	BentoWrites    []string
	ReadOnly       []string
	Network        core.NetworkMode
	BentoPort      int
	Ports          []int
	GPU            bool
	WebKit         bool
	Terminals      bool
	UserTemp       string
}

var systemReads = []string{
	"/System", "/usr", "/bin", "/sbin", "/Library", "/private/etc", "/private/var/db/timezone",
	"/private/var/db/dyld", "/opt/homebrew", "/usr/local", "/Applications/Xcode.app",
	"/Library/Developer/CommandLineTools", "/private/var/select",
}

var Secrets = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker", ".config/gcloud", ".config/gh", ".config/glab-cli", ".netrc", ".npmrc",
	".pypirc", ".password-store", ".cargo/credentials", ".cargo/credentials.toml", "Library/Keychains",
	".zsh_history", ".bash_history", ".claude/.credentials.json", ".codex/auth.json", ".config/bento",
	".local/share/opencode",
	".orbstack", ".colima", ".lima", ".rd", ".docker",
	"Library/Application Support/Google/Chrome", "Library/Application Support/Firefox", "Library/Safari",
	"Library/Cookies", "Library/Mail", "Library/Messages",
}

func Profile(p Policy) string {
	var b strings.Builder
	line := func(f string, args ...any) { fmt.Fprintf(&b, f+"\n", args...) }
	line("(version 1)")
	line("(deny default)")
	line("")
	line(";; Processes, and what every program asks the system.")
	line("(allow process-exec process-fork)")
	line("(allow process-info* (target same-sandbox))")
	line("(allow signal (target same-sandbox))")
	line("(allow sysctl-read)")
	line("(allow user-preference-read)")
	line("(allow ipc-posix-shm ipc-posix-sem)")
	line("(allow system-socket)")
	line("(allow file-read-metadata)")
	line("(allow file-map-executable)")
	services := []string{
		"com.apple.system.logger", "com.apple.system.notification_center", "com.apple.system.opendirectoryd.libinfo",
		"com.apple.system.opendirectoryd.membership", "com.apple.logd", "com.apple.bsd.dirhelper", "com.apple.cfprefsd.agent",
		"com.apple.cfprefsd.daemon", "com.apple.lsd.mapdb", "com.apple.coreservices.launchservicesd", "com.apple.FontObjectsServer",
		"com.apple.fonts", "com.apple.distributed_notifications@Uv3",
		"com.apple.SystemConfiguration.configd", "com.apple.trustd.agent", "com.apple.trustd", "com.apple.analyticsd",
		"com.apple.PowerManagement.control", "com.apple.diagnosticd", "com.apple.FSEvents",
	}
	parts, known := p.Network.Parts()
	dns := !known || parts.Internet != core.InternetListed
	if dns {
		services = append(services, "com.apple.dnssd.service")
	}
	b.WriteString("(allow mach-lookup")
	for _, s := range services {
		b.WriteString("\n  (global-name " + q(s) + ")")
	}
	line(")")
	classes := []string{"IOSurfaceRootUserClient", "RootDomainUserClient", "IOSurfaceSendRight"}
	if p.WebKit {
		line(`(allow mach-lookup (xpc-service-name-prefix "com.apple.WebKit") (global-name-prefix "com.apple.WebKit") (global-name "com.apple.nsurlsessiond"))`)
		if p.UserTemp != "" {
			line(`(allow file-read* file-write* (regex #"^%s/(ContentRuleList|SerializedNFA)[A-Za-z0-9]+$"))`, regexp.QuoteMeta(p.UserTemp))
		}
	}
	if p.GPU {
		classes = append(classes, "AGXDeviceUserClient", "AGXSharedUserClient", "IOAccelerator")
		line(`(allow mach-lookup (global-name "com.apple.MTLCompilerService") (xpc-service-name "com.apple.MTLCompilerService"))`)
	}
	b.WriteString("(allow iokit-open")
	for _, c := range classes {
		b.WriteString(" (iokit-user-client-class " + q(c) + ")")
	}
	line(")")
	line("")
	line(";; The terminal and the devices.")
	line(`(allow file-ioctl (regex #"^/dev/ttys[0-9]+$"))`)
	line(`(allow file-read* file-write* file-ioctl (literal "/dev/tty"))`)
	if p.Terminals {
		line("(allow pseudo-tty)")
		line(`(allow file-read* file-write* file-ioctl (literal "/dev/ptmx") (regex #"^/dev/ttys[0-9]+$"))`)
	}
	line(`(allow file-read* file-write* (literal "/dev/null") (literal "/dev/zero") (literal "/dev/dtracehelper") (literal "/dev/fd") (regex #"^/dev/fd/"))`)
	line(`(allow file-ioctl (literal "/dev/dtracehelper"))`)
	line(`(allow file-read* (literal "/dev/random") (literal "/dev/urandom") (literal "/dev/autofs_nowait"))`)
	line("")
	line(";; Reads: the system, the toolchains, what the agent needs.")
	reads := append(append([]string(nil), systemReads...), p.Reads...)
	var others []string
	for _, o := range p.Git.Others {
		others = append(others, o.Path)
	}
	if p.Worktrees == core.WorktreesRead {
		reads = append(reads, others...)
	}
	line("(allow file-read*%s)", paths("subpath", reads))
	line(`(allow file-read* (literal "/"))`)
	files := append(HomeFiles(p.Home), p.ReadFiles...)
	line("(allow file-read*%s)", paths("literal", files))
	line("(allow file-read*%s)", paths("subpath", []string{GitConfigDir(p.Home)}))
	line("")
	line(";; Writes: the worktree, the space's caches, temp.")
	writes := append([]string{p.Worktree}, p.Writes...)
	if p.Worktrees == core.WorktreesWrite {
		writes = append(writes, others...)
	}
	line("(allow file-read* file-write*%s)", paths("subpath", writes))
	if len(p.WriteFiles) > 0 {
		line("(allow file-read* file-write*%s)", paths("literal", p.WriteFiles))
	}
	line(`(allow file-read* file-write* (regex #"^%s/Library/Caches/font_index_v[0-9]+\.cache"))`, regexp.QuoteMeta(p.Home))
	line("")
	line(";; The network.")
	line(`(allow network-bind network-inbound (local ip "localhost:*"))`)
	macPorts := func() {
		line(`(deny network-outbound (remote tcp "localhost:*") (remote udp "localhost:*"))`)
		b.WriteString("(allow network-outbound")
		for _, port := range append([]int{p.BentoPort}, p.Ports...) {
			if port > 0 {
				b.WriteString(" (remote tcp " + q("localhost:"+strconv.Itoa(port)) + ")")
			}
		}
		line(")")
	}
	switch {
	case !known || parts.Open():
		line("(allow network*)")
	case parts.Internet == core.InternetListed:
		if parts.MacPorts {
			line(`(allow network-outbound (remote tcp "localhost:*") (remote udp "localhost:*"))`)
		} else {
			macPorts()
		}
	case parts.Internet == core.InternetHTTPS:
		line(`(allow network-outbound (remote tcp "*:443"))`)
		if parts.MacPorts {
			line(`(allow network-outbound (remote tcp "localhost:*") (remote udp "localhost:*"))`)
		} else {
			macPorts()
		}
	default:
		line("(allow network*)")
		macPorts()
	}
	line(`(deny network-outbound (remote unix-socket))`)
	b.WriteString(`(allow network-outbound (remote unix-socket (path-literal "/private/var/run/syslog"))`)
	if dns {
		b.WriteString(` (remote unix-socket (path-literal "/private/var/run/mDNSResponder"))`)
	}
	for _, w := range uniq(writes...) {
		b.WriteString(" (remote unix-socket (subpath " + q(w) + "))")
	}
	line(")")
	b.WriteString("(allow network-bind network-inbound")
	for _, w := range uniq(writes...) {
		b.WriteString(" (local unix-socket (subpath " + q(w) + "))")
	}
	line(")")
	line("")
	line(";; Git, by its level; hooks and config never.")
	b.WriteString(gitRules(p))
	line("")
	line(";; Denied whatever allows them: secrets, the Keychain, bento's state.")
	var deny []string
	for _, s := range Secrets {
		deny = append(deny, path.Join(p.Home, s))
	}
	deny = append(deny, p.Deny...)
	line("(deny file-read* file-write*%s)", paths("subpath", deny))
	bento := path.Join(p.Home, ".config", "bento")
	inBento := func(list []string) []string {
		var in []string
		for _, f := range list {
			if strings.HasPrefix(f, bento+"/") {
				in = append(in, f)
			}
		}
		return in
	}
	if files := inBento(p.BentoReadFiles); len(files) > 0 {
		line(";; bento's own, given to this start, whatever denies the rest of its folder.")
		line("(allow file-read*%s)", paths("literal", files))
	}
	if folders := inBento(p.BentoWrites); len(folders) > 0 {
		if len(inBento(p.BentoReadFiles)) == 0 {
			line(";; bento's own, given to this start, whatever denies the rest of its folder.")
		}
		line("(allow file-read* file-write*%s)", paths("subpath", folders))
	}
	if pins := pinned(writes, p.BentoWrites, p.Own); len(pins) > 0 {
		line("")
		line(";; What it writes in stays where it is: never removed, renamed or replaced.")
		line("(deny file-write-unlink%s)", paths("literal", pins))
	}
	return b.String()
}

func HomeFiles(home string) []string {
	return []string{path.Join(home, ".gitconfig"), path.Join(home, ".gitignore"), path.Join(home, ".gitignore_global"), path.Join(home, ".gitattributes"), path.Join(home, ".CFUserTextEncoding")}
}

func GitConfigDir(home string) string { return path.Join(home, ".config", "git") }

func pinned(writes, bento, own []string) []string {
	all := uniq(append(append([]string(nil), writes...), bento...)...)
	var out []string
	add := func(w string) {
		if w != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	for _, w := range all {
		if w == "" {
			continue
		}
		if !slices.Contains(own, w) {
			add(w)
		}
		for _, o := range all {
			if o == "" || !below(w, o) {
				continue
			}
			for d := path.Dir(w); below(d, o); d = path.Dir(d) {
				add(d)
			}
		}
	}
	return out
}

func below(p, dir string) bool { return Below(p, dir) }

func Below(p, dir string) bool {
	p, dir = norm.NFC.String(p), norm.NFC.String(dir)
	return len(p) > len(dir) && p[len(dir)] == '/' && strings.EqualFold(p[:len(dir)], dir)
}

var MainCheckoutNames = []string{
	"index", "HEAD", "ORIG_HEAD", "FETCH_HEAD", "MERGE_HEAD", "MERGE_MSG", "MERGE_MODE", "MERGE_RR",
	"AUTO_MERGE", "SQUASH_MSG", "COMMIT_EDITMSG", "packed-refs", "REBASE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD",
	"MERGE_AUTOSTASH", "shallow", "gc.pid", "gc.log",
}

var MainCheckoutPatterns = []string{`index\.stash\.[0-9]+`, `next-index-[0-9]+`, `BISECT_[A-Z_]+`}

var MainCheckoutFolders = []string{"objects", "refs", "logs", "rebase-merge", "rebase-apply", "sequencer", "rr-cache", "lfs"}

func mainCheckoutWrites(common string) string {
	var names, folders []string
	for _, n := range MainCheckoutNames {
		names = append(names, common+"/"+n, common+"/"+n+".lock")
	}
	for _, f := range MainCheckoutFolders {
		folders = append(folders, common+"/"+f)
	}
	var b strings.Builder
	b.WriteString("(allow file-read* file-write*")
	b.WriteString(paths("literal", names))
	b.WriteString(paths("subpath", folders))
	for _, re := range MainCheckoutPatterns {
		b.WriteString("\n  (regex #\"^" + regexp.QuoteMeta(common) + "/" + re + `(\.lock)?$")`)
	}
	b.WriteString(")\n")
	return b.String()
}

func gitRules(p Policy) string {
	var b strings.Builder
	g := p.Git
	level := p.Level
	protected := []string{g.DotGit}
	switch {
	case g.None():
		protected = nil
	case level == core.GitHidden:
		fmt.Fprintf(&b, "(deny file-read* file-write*%s)\n", paths("subpath", uniq(g.DotGit, g.Common)))
	case level == core.GitCommit && !g.Linked:
		fmt.Fprintf(&b, "(allow file-read*%s)\n", paths("subpath", []string{g.Common}))
		fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", uniq(g.DotGit, g.Common)))
		b.WriteString(mainCheckoutWrites(g.Common))
	case level == core.GitCommit:
		fmt.Fprintf(&b, "(allow file-read*%s)\n", paths("subpath", []string{g.Common}))
		if p.Worktrees == core.WorktreesWrite {
			fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", []string{g.Common}))
			b.WriteString(mainCheckoutWrites(g.Common))
		}
		fmt.Fprintf(&b, "(allow file-read* file-write*%s)\n", paths("subpath", []string{g.Common + "/objects", g.Common + "/refs", g.Common + "/logs", g.Admin}))
		pins := []string{g.DotGit, g.Admin + "/commondir", g.Admin + "/gitdir", g.Admin + "/config.worktree", g.Common + "/config", g.Common + "/hooks", g.Common + "/info", g.Common + "/worktrees"}
		fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("literal", pins))
		fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", []string{g.Common + "/hooks", g.Common + "/info"}))
	default:
		fmt.Fprintf(&b, "(allow file-read*%s)\n", paths("subpath", uniq(g.Common)))
		fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", uniq(g.DotGit, g.Common)))
	}
	if hp := g.HooksPath; hp != "" {
		fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", []string{hp}))
		protected = append(protected, hp)
	}
	if len(g.AgentReads) > 0 {
		fmt.Fprintf(&b, "(allow file-read*%s)\n", paths("literal", g.AgentReads))
		fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("literal", g.AgentReads))
		protected = append(protected, g.AgentReads...)
	}
	if len(p.ReadOnly) > 0 {
		fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", p.ReadOnly))
		protected = append(protected, p.ReadOnly...)
	}
	roots := []string{p.Worktree}
	switch p.Worktrees {
	case core.WorktreesRead:
		if len(g.Nested) > 0 {
			fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", g.Nested))
			protected = append(protected, g.Nested...)
		}
	case core.WorktreesWrite:
		var files, folders []string
		for _, o := range g.Others {
			roots = append(roots, o.Path)
			if !o.Main {
				files = append(files, o.DotGit())
			}
			if o.Hooks != "" {
				folders = append(folders, o.Hooks)
			}
		}
		if len(files) > 0 {
			fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("literal", files))
		}
		if len(folders) > 0 {
			fmt.Fprintf(&b, "(deny file-write*%s)\n", paths("subpath", folders))
		}
		protected = append(append(protected, files...), folders...)
	default:
		for _, n := range g.Nested {
			fmt.Fprintf(&b, "(deny file-read* file-write*%s)\n", paths("subpath", []string{n}))
		}
		protected = append(protected, g.Nested...)
	}
	inside := func(dir string) bool {
		for _, r := range roots {
			if dir == r || strings.HasPrefix(dir, r+"/") {
				return true
			}
		}
		return false
	}
	var pins []string
	for _, pp := range protected {
		for dir := pp; inside(dir); dir = path.Dir(dir) {
			pins = append(pins, dir)
		}
	}
	if len(pins) > 0 {
		fmt.Fprintf(&b, "(deny file-write-unlink%s)\n", paths("literal", uniq(pins...)))
	}
	return b.String()
}

func paths(kind string, ps []string) string {
	var b strings.Builder
	for _, p := range uniq(ps...) {
		if p == "" {
			continue
		}
		b.WriteString("\n  (" + kind + " " + q(p) + ")")
	}
	return b.String()
}

func uniq(ps ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range ps {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func q(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
