package sshremenv

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

var lookScript = `
p() { printf 'BNTO:%s=%s\n' "$1" "$2"; }
p look ` + strconv.Itoa(remenv.LookVersion) + `
p account "$(id -un 2>/dev/null)"
p uid "$(id -u 2>/dev/null)"
p home "$HOME"
p hostname "$(uname -n 2>/dev/null)"
p system "$(uname -s 2>/dev/null)"
p machine "$(uname -m 2>/dev/null)"
p kernel "$(uname -r 2>/dev/null)"
if [ -r /etc/os-release ]; then
	p osname "$(sed -n 's/^NAME=//p' /etc/os-release | tr -d '"')"
	p osversion "$(sed -n 's/^VERSION_ID=//p' /etc/os-release | tr -d '"')"
	p osid "$(sed -n 's/^ID=//p' /etc/os-release | tr -d '"')"
	p oslike "$(sed -n 's/^ID_LIKE=//p' /etc/os-release | tr -d '"')"
	p oscodename "$(sed -n 's/^VERSION_CODENAME=//p' /etc/os-release | tr -d '"')"
fi
# Ubuntu's docker.io is in universe: whether apt's sources have it on.
grep -qsE '^[^#]*universe' /etc/apt/sources.list /etc/apt/sources.list.d/*.list /etc/apt/sources.list.d/*.sources && p universe yes
p glibc "$(getconf GNU_LIBC_VERSION 2>/dev/null)"
p cores "$(nproc 2>/dev/null || getconf _NPROCESSORS_ONLN 2>/dev/null)"
p memkb "$(sed -n 's/^MemTotal: *\([0-9]*\).*/\1/p' /proc/meminfo 2>/dev/null)"
p homefree "$(df -Pk "$HOME" 2>/dev/null | awk 'NR==2 {print $4}')"
p homeopts "$(findmnt -no OPTIONS -T "$HOME" 2>/dev/null)"
ses=${XDG_RUNTIME_DIR:-/run/user/$(id -u 2>/dev/null)}
if [ -d "$ses" ] && [ -w "$ses" ]; then
	p session "$ses"
	p sessionfree "$(df -Pk "$ses" 2>/dev/null | awk 'NR==2 {print $4}')"
	p sessionopts "$(findmnt -no OPTIONS -T "$ses" 2>/dev/null)"
fi
for m in apt-get dnf yum zypper pacman apk; do
	if command -v "$m" >/dev/null 2>&1; then p packages "$m"; break; fi
done
[ -d /run/systemd/system ] && p systemd yes
if [ -e "/var/lib/systemd/linger/$(id -un 2>/dev/null)" ]; then
	p linger yes
elif command -v pkcheck >/dev/null 2>&1; then
	# Whether this account may turn linger on itself, asked of polkit
	# without doing it: 0 yes, 1 or 2 (it would need a password) no.
	pkcheck --action-id org.freedesktop.login1.set-self-linger --process $$ >/dev/null 2>&1
	p lingerself "$?"
fi
gs=$(id -Gn 2>/dev/null)
p groups "$gs"
# sudo only for an account in a sudo group: asked of any other, sudo
# logs "user NOT in sudoers" and mails root (security N2).
case " $gs " in
*" sudo "* | *" wheel "* | *" admin "*)
	if sudo -n true >/dev/null 2>&1; then p sudo nopassword; fi ;;
esac
` + sudoLook + `command -v newuidmap >/dev/null 2>&1 && p newuidmap yes
` + iptablesLook + userBusLook + serverPathLook + setfaclLook + gitLook + `cg="/sys/fs/cgroup/user.slice/user-$(id -u 2>/dev/null).slice/user@$(id -u 2>/dev/null).service/cgroup.controllers"
[ -r "$cg" ] && p delegated "$(cat "$cg")"
[ -e /etc/systemd/system/user@.service.d/bento-delegate.conf ] && p delegatefile yes
while IFS= read -r l; do p subuid "$l"; done < /etc/subuid 2>/dev/null
while IFS= read -r l; do p subgid "$l"; done < /etc/subgid 2>/dev/null
# Real accounts' and groups' ids where spare ranges go, so the range
# bento writes is nobody's (security F11).
{ getent passwd; getent group; } 2>/dev/null | awk -F: '$3 >= 100000 && $3 < 4294967294 { print "BNTO:realid=" $3 }' | sort -un | head -n 2000
d=$(command -v docker 2>/dev/null)
if [ -n "$d" ]; then
	p dockerpath "$d"
	p dockerversion "$(DOCKER_CONFIG=/nonexistent/bento docker --version 2>/dev/null)"
	p dockerserver "$(DOCKER_CONFIG=/nonexistent/bento timeout 5 docker version --format '{{.Server.Version}}' 2>/dev/null)"
fi
if [ -S /var/run/docker.sock ]; then
	p dockersock yes
	p dockersockgroup "$(stat -c %G /var/run/docker.sock 2>/dev/null)"
	# What this login may do with it, as the kernel answers: no docker
	# group in it, or one joined after it started, says no.
	{ [ -r /var/run/docker.sock ] && [ -w /var/run/docker.sock ]; } || p dockerdenied yes
fi
r=/proc/sys/kernel/apparmor_restrict_unprivileged_userns
[ -r "$r" ] && [ "$(cat "$r" 2>/dev/null)" = 1 ] && p apparmoruserns yes
# The AppArmor profile root writes for Docker in this account: named by
# its program's path, as Docker's rootless guide names it.
[ -e "/etc/apparmor.d/$(printf '%s' "$HOME/bin/rootlesskit" | sed 's|^/||; s|/|.|g')" ] && p rootlessprofile yes
command -v podman >/dev/null 2>&1 && p podman yes
[ -x "$HOME/bin/dockerd-rootless.sh" ] && p accdocker yes
grep -q 'put here by bento' "$HOME/.config/systemd/user/docker.service" 2>/dev/null && p accdockerbento yes
rt=${XDG_RUNTIME_DIR:-/run/user/$(id -u 2>/dev/null)}
if [ -S "$rt/docker.sock" ]; then
	p accdockersock yes
	dk="$HOME/bin/docker"
	[ -x "$dk" ] || dk=$(command -v docker 2>/dev/null)
	[ -n "$dk" ] && p accdockerversion "$(DOCKER_CONFIG=/nonexistent/bento timeout 5 "$dk" -H "unix://$rt/docker.sock" version --format '{{.Server.Version}}' 2>/dev/null)"
fi
for g in docker sudo wheel admin lxd incus-admin libvirt disk; do
	l=$(getent group "$g" 2>/dev/null)
	if [ -n "$l" ]; then
		p group "$l"
		grep -q "^$g:" /etc/group 2>/dev/null || p groupdir "$g"
		gid=$(printf '%s' "$l" | cut -d: -f3)
		# Members by primary group: getent group lists only the others.
		getent passwd 2>/dev/null | awk -F: -v gid="$gid" -v g="$g" '$4 == gid { print "BNTO:primary=" g ":" $1 }' | head -n 200
	fi
done
keys=0
for kf in "$HOME/.ssh/authorized_keys" "$HOME/.ssh/authorized_keys2"; do
	if [ -r "$kf" ]; then
		keys=1
		awk '!/^[[:space:]]*#/ && NF { ca = ($0 ~ /cert-authority/) ? "ca" : "-"; for (i = 1; i <= NF; i++) if ($i ~ /^(ssh-|ecdsa-|sk-)/) { c = ""; for (j = i + 2; j <= NF; j++) c = c (c == "" ? "" : " ") $j; print "BNTO:key=" ca " " $i " " $(i+1) " " c; break } }' "$kf" | head -n 200
	elif [ -e "$kf" ]; then
		keys=2
	fi
done
[ "$keys" != 2 ] && p keysread yes
for r in "$HOME/.local/share/bento/server"/r*; do
	[ -x "$r/bento-server" ] || continue
	p serverrev "${r##*/r}"
	[ -r "$r/receipt.json" ] && p receipt "${r##*/r} $(tr -d '\n' < "$r/receipt.json")"
done
s="$HOME/.local/state/bento-server"
# Revision 1 kept its state where bento on Linux keeps its logs.
[ -r "$s/running.json" ] || [ -r "$s/install-id" ] || s="$HOME/.local/state/bento"
if [ -r "$s/running.json" ]; then
	p running "$(tr -d '\n' < "$s/running.json")"
	pid=$(sed -n 's/.*"pid":\([0-9]*\).*/\1/p' "$s/running.json")
	[ -n "$pid" ] && kill -0 "$pid" 2>/dev/null && p alive yes
fi
[ -r "$s/install-id" ] && p installid "$(cat "$s/install-id")"
[ -f "$HOME/.config/systemd/user/bento-server.socket" ] && p units yes
` + keptLook + `p done yes
`

const iptablesLook = `if (PATH=` + remenv.DockerdPath + `; command -v iptables) >/dev/null 2>&1; then p iptables yes; else p iptables no; fi
`

const userBusDirs = "/usr/lib/systemd/user /lib/systemd/user /usr/local/lib/systemd/user /etc/systemd/user"

var userBusLook = userBusLookIn(userBusDirs)

func userBusLookIn(dirs string) string {
	return `ub=no
for d in ` + dirs + `; do [ -e "$d/dbus.socket" ] && ub=yes; done
[ -S "${XDG_RUNTIME_DIR:-/run/user/$(id -u 2>/dev/null)}/bus" ] && ub=yes
p userbus "$ub"
`
}

const serverPathLook = `sp=$(systemctl --user show-environment 2>/dev/null | sed -n 's/^PATH=//p')
case "$sp" in \$\'*) sp= ;; esac
`

const setfaclLook = `if (PATH=${sp:-$PATH}; command -v setfacl) >/dev/null 2>&1; then p setfacl yes; else p setfacl no; fi
`

const gitLook = `gv=$(PATH=${sp:-$PATH}; git --version 2>/dev/null)
p git "$gv"
if [ -n "$gv" ]; then p gitthere yes; else p gitthere no; fi
`

const sudoLook = `if (PATH=$PATH:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin; command -v sudo) >/dev/null 2>&1; then p sudothere yes; else p sudothere no; fi
`

const keptLook = `[ -f "$HOME/.local/share/bento/docker.json" ] && p dockerrecord yes
for e in "$HOME/.local/share/bento"/* "$HOME/.local/share/bento"/.[!.]*; do
	[ -e "$e" ] || [ -L "$e" ] || continue
	case "${e##*/}" in server|claude|opencode|codex|agents|docker.json) ;; *) p sharekept yes; break ;; esac
done
for e in "$HOME/.local/state/bento"/* "$HOME/.local/state/bento"/.[!.]*; do
	[ -e "$e" ] || [ -L "$e" ] || continue
	case "${e##*/}" in install-id|running.json|server.sock|server.log|linger-by-bento|docker-config|download|probe) ;; *) p statekept yes; break ;; esac
done
`

type receipt struct {
	From string    `json:"from"`
	At   time.Time `json:"at"`
}

func parseLook(out string, now time.Time) remenv.Facts {
	f := remenv.Facts{Read: now}
	var osName, osVersion, dockerSock, accServer, units string
	var denied bool
	var running struct {
		PID      int       `json:"pid"`
		Revision uint64    `json:"revision"`
		Started  time.Time `json:"started"`
		Agents   int       `json:"agents"`
	}
	alive, done := false, false
	dirGroups := map[string]bool{}
	primary := map[string][]string{}
	receipts := map[uint64]receipt{}
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "BNTO:")
		if !ok {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		limit := remenv.MaxFact
		if k == "key" || k == "running" || k == "receipt" {
			limit = 4096
		}
		v = strings.TrimSpace(remenv.RemEnvWords(v, limit, 1))
		switch k {
		case "look":
			f.Look, _ = strconv.Atoi(v)
		case "account":
			f.Account = v
		case "uid":
			f.UID, _ = strconv.Atoi(v)
		case "home":
			f.Home = v
		case "hostname":
			f.Hostname = v
		case "system":
			f.System = v
		case "machine":
			f.Arch = goArch(v)
		case "kernel":
			f.Kernel = v
		case "osname":
			osName = v
		case "osversion":
			osVersion = v
		case "osid":
			f.OSID = v
		case "oslike":
			f.OSLike = strings.Fields(v)
		case "oscodename":
			f.Codename = v
		case "universe":
			f.Universe = true
		case "rootlessprofile":
			f.RootlessProfile = true
		case "glibc":
			f.Glibc = strings.TrimPrefix(v, "glibc ")
		case "cores":
			f.Cores, _ = strconv.Atoi(v)
		case "memkb":
			n, _ := strconv.ParseInt(v, 10, 64)
			f.Memory = n * 1024
		case "homefree":
			n, _ := strconv.ParseInt(v, 10, 64)
			f.HomeFree = n * 1024
		case "session":
			f.Session.Path = v
		case "sessionfree":
			n, _ := strconv.ParseInt(v, 10, 64)
			f.Session.Free = n * 1024
		case "sessionopts":
			f.Session.Exec = v != "" && !slices.Contains(strings.Split(v, ","), "noexec")
		case "homeopts":
			for _, o := range strings.Split(v, ",") {
				if o == "noexec" {
					f.HomeNoExec = true
				}
			}
		case "packages":
			f.Packages = strings.TrimSuffix(v, "-get")
		case "systemd":
			f.Systemd = true
		case "lingerself":
			switch v {
			case "0":
				f.LingerSelf = "yes"
			case "1", "2":
				f.LingerSelf = "no"
			}
		case "linger":
			f.Linger = true
		case "git":
			f.Git = strings.TrimPrefix(v, "git version ")
		case "gitthere":
			f.GitRead = true
		case "sudo":
			f.Sudo = remenv.SudoNoPassword
		case "sudothere":
			f.SudoThere, f.SudoRead = v == "yes", true
		case "groups":
			f.LoginGroups = strings.Fields(v)
			for _, g := range strings.Fields(v) {
				if (g == "sudo" || g == "wheel" || g == "admin") && f.Sudo == remenv.SudoNone {
					f.Sudo = remenv.SudoPassword
				}
			}
		case "newuidmap":
			f.NewUIDMap = true
		case "iptables":
			f.IPTables, f.IPTablesRead = v == "yes", true
		case "setfacl":
			f.SetFACL, f.SetFACLRead = v == "yes", true
		case "userbus":
			f.UserBus, f.UserBusRead = v == "yes", true
		case "delegated":
			f.Delegated, f.DelegatedRead = strings.Fields(v), true
		case "delegatefile":
			f.DelegateFile = v == "yes"
		case "realid":
			if id, err := strconv.Atoi(v); err == nil && id >= 0 && len(f.SubTaken) < 4000 {
				f.SubTaken = append(f.SubTaken, remenv.IDRange{Start: id, Count: 1})
			}
		case "subuid", "subgid":
			name, r, ok := parseSubID(v)
			if !ok {
				continue
			}
			f.SubTaken = append(f.SubTaken, r)
			if name == f.Account || name == strconv.Itoa(f.UID) {
				if k == "subuid" {
					f.SubUID = r
				} else {
					f.SubGID = r
				}
			}
		case "dockerpath":
			f.Docker.Machine.Path = v
			f.Docker.Machine.Snap = strings.HasPrefix(v, "/snap/")
		case "dockerversion":
			if strings.Contains(strings.ToLower(v), "podman") {
				f.Docker.Machine.IsPodman = true
			}
			f.Docker.Machine.Version = dockerVersion(v)
		case "dockerserver":
			f.Docker.Machine.Server = v
			f.Docker.Machine.Answers = v != ""
		case "dockersock":
			dockerSock = v
		case "dockersockgroup":
			f.Docker.Machine.SocketGroup = v
		case "dockerdenied":
			denied = true
		case "apparmoruserns":
			f.AppArmorUserns = true
		case "podman":
			f.Docker.Podman = true
		case "accdocker", "accdockersock":
			f.Docker.Account.Installed = true
		case "accdockerbento":
			f.Docker.Account.BentoPut = true
		case "accdockerversion":
			accServer = v
		case "group":
			if g, ok := parseGroup(v); ok {
				f.Groups = append(f.Groups, g)
			}
		case "groupdir":
			dirGroups[v] = true
		case "keysread":
			f.KeysRead = true
		case "key":
			if k, ok := parseKey(v); ok && len(f.SSHKeys) < maxKeys {
				f.SSHKeys = append(f.SSHKeys, k)
			}
		case "primary":
			g, user, ok := strings.Cut(v, ":")
			if ok && user != "" {
				primary[g] = append(primary[g], user)
			}
		case "serverrev":
			if n, err := strconv.ParseUint(v, 10, 64); err == nil {
				f.Server.Revisions = append(f.Server.Revisions, n)
			}
		case "receipt":
			rev, js, _ := strings.Cut(v, " ")
			n, err := strconv.ParseUint(rev, 10, 64)
			var r receipt
			if err == nil && json.Unmarshal([]byte(js), &r) == nil {
				receipts[n] = r
			}
		case "running":
			_ = json.Unmarshal([]byte(v), &running)
		case "alive":
			alive = true
		case "installid":
			f.Server.InstallID = v
		case "dockerrecord":
			f.Server.DockerRecord = true
		case "sharekept":
			f.Server.ShareKept = true
		case "statekept":
			f.Server.StateKept = true
		case "units":
			units = v
		case "done":
			done = true
		}
	}
	if osName != "" {
		f.OS = strings.TrimSpace(osName + " " + osVersion)
	}
	f.Docker.Machine.Running = dockerSock != "" || f.Docker.Machine.Answers
	f.Docker.Machine.Denied = denied && !f.Docker.Machine.Answers
	f.Docker.Account.Running = accServer != ""
	f.Docker.Account.Version = accServer
	for i := range f.Groups {
		f.Groups[i].Directory = dirGroups[f.Groups[i].Name]
		for _, m := range primary[f.Groups[i].Name] {
			if !slices.Contains(f.Groups[i].Members, m) && len(f.Groups[i].Members) < maxMembers {
				f.Groups[i].Members = append(f.Groups[i].Members, m)
			}
		}
	}
	if alive {
		f.Server.Running = running.Revision
		f.Server.Started = running.Started
		f.Server.Agents = running.Agents
	}
	if r, ok := receipts[f.Server.Newest()]; ok {
		f.Server.From, f.Server.At = r.From, r.At
	}
	f.Server.Units = units != ""
	f.Unread = unread(f, done)
	return f
}

func unread(f remenv.Facts, done bool) []string {
	var out []string
	if !done {
		out = append(out, "the look stopped before its end: a restricted shell, or a command that hung")
	}
	for _, x := range []struct {
		missing bool
		what    string
	}{
		{f.Account == "", "the account's name (id)"},
		{f.System == "" || f.Arch == "", "the system and processor (uname)"},
		{f.Cores == 0, "the number of cores (nproc)"},
		{f.Memory == 0, "the memory (/proc/meminfo)"},
		{f.HomeFree == 0, "the room in the home (df)"},
		{!f.KeysRead, "this account's ssh keys (~/.ssh/authorized_keys)"},
	} {
		if x.missing {
			out = append(out, x.what)
		}
	}
	return out
}

func goArch(m string) string {
	switch m {
	case "aarch64", "arm64":
		return "arm64"
	case "x86_64", "amd64":
		return "amd64"
	}
	return m
}

func dockerVersion(v string) string {
	v = strings.TrimPrefix(v, "Docker version ")
	v, _, _ = strings.Cut(v, ",")
	if f := strings.Fields(v); len(f) > 0 {
		return f[len(f)-1]
	}
	return v
}

func parseSubID(l string) (string, remenv.IDRange, bool) {
	p := strings.Split(l, ":")
	if len(p) != 3 {
		return "", remenv.IDRange{}, false
	}
	s, err1 := strconv.Atoi(p[1])
	c, err2 := strconv.Atoi(p[2])
	if err1 != nil || err2 != nil {
		return "", remenv.IDRange{}, false
	}
	return p[0], remenv.IDRange{Start: s, Count: c}, true
}

const (
	maxKeys    = 200
	maxMembers = 200
)

func parseKey(v string) (remenv.Key, bool) {
	f := strings.SplitN(v, " ", 4)
	if len(f) < 3 {
		return remenv.Key{}, false
	}
	blob, err := base64.StdEncoding.DecodeString(f[2])
	if err != nil || len(blob) == 0 {
		return remenv.Key{}, false
	}
	sum := sha256.Sum256(blob)
	k := remenv.Key{Type: f[1], Fingerprint: "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), CA: f[0] == "ca"}
	if len(f) == 4 {
		k.Comment = f[3]
	}
	return k, true
}

func parseGroup(l string) (remenv.Group, bool) {
	p := strings.Split(l, ":")
	if len(p) < 4 || p[0] == "" {
		return remenv.Group{}, false
	}
	g := remenv.Group{Name: p[0]}
	for _, m := range strings.Split(p[3], ",") {
		if m = strings.TrimSpace(m); m != "" {
			g.Members = append(g.Members, m)
		}
	}
	return g, true
}

const folderScript = `
p() { printf 'BNTO:%s=%s\n' "$1" "$2"; }
d=__DIR__
case "$d" in "~/"*) d="$HOME/${d#??}" ;; esac
p path "$d"
e="$d"
while [ ! -e "$e" ] && [ "$e" != "/" ] && [ -n "$e" ]; do e=$(dirname "$e"); done
p nearest "$e"
if [ -d "$e" ]; then
	[ -w "$e" ] && [ -x "$e" ] && p writable yes
	p free "$(df -Pk "$e" 2>/dev/null | awk 'NR==2 {print $4}')"
else
	p notdir yes
fi
p owner "$(stat -c %U "$e" 2>/dev/null)"
p done yes
`

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func parseFolder(out string) (remenv.FolderLook, bool) {
	var l remenv.FolderLook
	done := false
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "BNTO:")
		if !ok {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		v = strings.TrimSpace(remenv.RemEnvWords(v, remenv.MaxFact, 1))
		switch k {
		case "path":
			l.Path = v
		case "nearest":
			l.Nearest = v
		case "writable":
			l.Writable = true
		case "notdir":
			l.NotDir = true
		case "owner":
			l.Owner = v
		case "free":
			n, _ := strconv.ParseInt(v, 10, 64)
			l.Free = n * 1024
		case "done":
			done = true
		}
	}
	return l, done
}
