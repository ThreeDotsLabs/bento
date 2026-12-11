package remenv

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Facts struct {
	Account    string     `json:"account"`
	UID        int        `json:"uid"`
	Home       string     `json:"home"`
	Hostname   string     `json:"hostname"`
	OS         string     `json:"os"`
	OSID       string     `json:"osID,omitempty"`
	OSLike     []string   `json:"osLike,omitempty"`
	Codename   string     `json:"codename,omitempty"`
	Universe   bool       `json:"universe,omitempty"`
	System     string     `json:"system"`
	Arch       string     `json:"arch"`
	Kernel     string     `json:"kernel"`
	Glibc      string     `json:"glibc"`
	Cores      int        `json:"cores"`
	Memory     int64      `json:"memory"`
	HomeFree   int64      `json:"homeFree"`
	HomeNoExec bool       `json:"homeNoExec,omitempty"`
	Session    SessionDir `json:"session,omitzero"`
	Packages   string     `json:"packages,omitempty"`

	Systemd    bool   `json:"systemd,omitempty"`
	Linger     bool   `json:"linger,omitempty"`
	LingerSelf string `json:"lingerSelf,omitempty"`

	Git     string `json:"git,omitempty"`
	GitRead bool   `json:"gitRead,omitempty"`

	Sudo            Sudo     `json:"sudo"`
	SudoThere       bool     `json:"sudoThere,omitempty"`
	SudoRead        bool     `json:"sudoRead,omitempty"`
	LoginGroups     []string `json:"loginGroups,omitempty"`
	AppArmorUserns  bool     `json:"appArmorUserns,omitempty"`
	RootlessProfile bool     `json:"rootlessProfile,omitempty"`

	NewUIDMap     bool      `json:"newuidmap,omitempty"`
	IPTables      bool      `json:"iptables,omitempty"`
	IPTablesRead  bool      `json:"iptablesRead,omitempty"`
	SetFACL       bool      `json:"setfacl,omitempty"`
	SetFACLRead   bool      `json:"setfaclRead,omitempty"`
	UserBus       bool      `json:"userBus,omitempty"`
	UserBusRead   bool      `json:"userBusRead,omitempty"`
	Delegated     []string  `json:"delegated,omitempty"`
	DelegatedRead bool      `json:"delegatedRead,omitempty"`
	DelegateFile  bool      `json:"delegateFile,omitempty"`
	SubUID        IDRange   `json:"subuid"`
	SubGID        IDRange   `json:"subgid"`
	SubTaken      []IDRange `json:"subTaken,omitempty"`

	Docker DockerFacts `json:"docker"`

	Groups   []Group `json:"groups,omitempty"`
	SSHKeys  []Key   `json:"sshKeys,omitempty"`
	KeysRead bool    `json:"keysRead,omitempty"`

	Server ServerFacts `json:"server"`

	Way string `json:"way,omitempty"`

	Look int `json:"look,omitempty"`

	Unread []string  `json:"unread,omitempty"`
	Read   time.Time `json:"read"`
}

type SessionDir struct {
	Path string `json:"path,omitempty"`
	Exec bool   `json:"exec,omitempty"`
	Free int64  `json:"free,omitempty"`
}

var sessionPath = regexp.MustCompile(`^/run/user/[0-9]{1,10}$`)

func ValidSession(p string) bool { return sessionPath.MatchString(p) }

type Key struct {
	Type        string `json:"type"`
	Fingerprint string `json:"fp"`
	Comment     string `json:"comment,omitempty"`
	CA          bool   `json:"ca,omitempty"`
	ThisMac     bool   `json:"thisMac,omitempty"`
}

func (k Key) Short() string {
	t := strings.TrimPrefix(strings.TrimPrefix(k.Type, "ssh-"), "sk-ssh-")
	fp := strings.TrimPrefix(k.Fingerprint, "SHA256:")
	if len(fp) > 4 {
		fp = fp[len(fp)-4:]
	}
	return t + " …" + fp
}

func (k Key) Words() string {
	w := k.Short()
	switch {
	case k.ThisMac:
		w += ", this Mac's"
	case k.Comment != "":
		w += ", says \"" + k.Comment + "\""
	}
	if k.CA {
		w += ", a certificate authority"
	}
	return w
}

type Sudo int

const (
	SudoNone Sudo = iota
	SudoPassword
	SudoNoPassword
)

func (s Sudo) Has() bool { return s != SudoNone }

type IDRange struct {
	Start int `json:"start,omitempty"`
	Count int `json:"count,omitempty"`
}

func (r IDRange) Enough() bool { return r.Count >= 65536 }

func (r IDRange) End() int { return r.Start + r.Count }

type DockerFacts struct {
	Machine MachineDocker `json:"machine"`
	Account AccountDocker `json:"account"`
	Podman  bool          `json:"podman,omitempty"`
}

type MachineDocker struct {
	Path        string `json:"path,omitempty"`
	Version     string `json:"version,omitempty"`
	Snap        bool   `json:"snap,omitempty"`
	IsPodman    bool   `json:"isPodman,omitempty"`
	Answers     bool   `json:"answers,omitempty"`
	Running     bool   `json:"running,omitempty"`
	Server      string `json:"server,omitempty"`
	Denied      bool   `json:"denied,omitempty"`
	SocketGroup string `json:"socketGroup,omitempty"`
}

type AccountDocker struct {
	Installed bool   `json:"installed,omitempty"`
	BentoPut  bool   `json:"bentoPut,omitempty"`
	Running   bool   `json:"running,omitempty"`
	Version   string `json:"version,omitempty"`
}

type Group struct {
	Name      string   `json:"name"`
	Members   []string `json:"members,omitempty"`
	Directory bool     `json:"directory,omitempty"`
}

type ServerFacts struct {
	Revisions    []uint64  `json:"revisions,omitempty"`
	Running      uint64    `json:"running,omitempty"`
	Started      time.Time `json:"started,omitzero"`
	From         string    `json:"from,omitempty"`
	At           time.Time `json:"at,omitzero"`
	InstallID    string    `json:"installID,omitempty"`
	Units        bool      `json:"units,omitempty"`
	Agents       int       `json:"agents,omitempty"`
	DockerRecord bool      `json:"dockerRecord,omitempty"`
	ShareKept    bool      `json:"shareKept,omitempty"`
	StateKept    bool      `json:"stateKept,omitempty"`
}

func (f Facts) WayWords() string {
	way, code := strings.CutSuffix(f.Way, "+code")
	var w string
	switch way {
	case "key":
		w = "ssh with your key"
	case "password":
		w = "ssh with a password"
	default:
		return ""
	}
	if code {
		w += " and a code"
	}
	return w
}

func (s ServerFacts) Newest() uint64 {
	var n uint64
	for _, r := range s.Revisions {
		n = max(n, r)
	}
	if s.Running > n {
		n = s.Running
	}
	return n
}

func Name(account, remEnv string) string {
	if account == "" {
		return remEnv
	}
	if i := strings.LastIndex(remEnv, "@"); i >= 0 {
		remEnv = remEnv[i+1:]
	}
	return account + "@" + remEnv
}

var accountName = regexp.MustCompile(`^[a-z_][a-z0-9_.-]{0,31}\$?$`)

func ValidAccount(a string) bool { return accountName.MatchString(a) }

func GlibcAtLeast(have, min string) bool {
	if min == "" {
		return true
	}
	h, ok1 := version(have)
	m, ok2 := version(min)
	if !ok1 || !ok2 {
		return false
	}
	for i := range m {
		if i >= len(h) || h[i] < m[i] {
			return false
		}
		if h[i] > m[i] {
			return true
		}
	}
	return true
}

func version(s string) ([]int, bool) {
	var out []int
	for _, p := range strings.Split(s, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	return out, len(out) > 0
}

func (f Facts) Machine() string {
	var parts []string
	if f.OS != "" {
		parts = append(parts, f.OS)
	}
	if f.Arch != "" {
		parts = append(parts, f.Arch)
	}
	if f.Cores > 0 {
		parts = append(parts, fmt.Sprintf("%d cores", f.Cores))
	}
	if f.Memory > 0 {
		parts = append(parts, GB(f.Memory))
	}
	return strings.Join(parts, " · ")
}

func GB(b int64) string { return fmt.Sprintf("%d GB", (b+(1<<29))>>30) }

func MBOf(n, total int64) string {
	m, t := float64(n)/(1<<20), float64(total)/(1<<20)
	if t < 10 {
		return fmt.Sprintf("%.1f of %.1f MB", m, t)
	}
	return fmt.Sprintf("%d of %d MB", int64(m+0.5), int64(t+0.5))
}

func MB(b int64) string {
	m := float64(b) / (1 << 20)
	if m < 10 {
		return fmt.Sprintf("%.1f MB", m)
	}
	return fmt.Sprintf("%d MB", int64(m+0.5))
}

func (f Facts) JoinedSinceLogin(group string) bool {
	if f.Account == "" || len(f.LoginGroups) == 0 || slices.Contains(f.LoginGroups, group) {
		return false
	}
	for _, g := range f.Groups {
		if g.Name == group {
			return slices.Contains(g.Members, f.Account)
		}
	}
	return false
}

const LookVersion = 2

func (f Facts) OlderLook() bool { return f.Look < LookVersion }

func (f Facts) NeedsIPTables() bool { return f.IPTablesRead && !f.IPTables }

func (f Facts) NeedsUserBus() bool {
	return f.UserBusRead && !f.UserBus && f.Packages == "apt"
}

func (f Facts) NeedsSetFACL() bool { return f.SetFACLRead && !f.SetFACL }

func (f Facts) NeedsGit() bool { return f.GitRead && f.Git == "" }

func (f Facts) SudoMissing() bool { return f.Sudo.Has() && f.SudoRead && !f.SudoThere }

func (f Facts) CanSudo() bool { return f.Sudo.Has() && !f.SudoMissing() }

func AdminWhy(f Facts) string {
	if f.SudoMissing() {
		return "sudo isn't installed there"
	}
	return "this account is in no sudo group there"
}

func AdminWhyStart(f Facts) string {
	if f.SudoMissing() {
		return AdminWhy(f)
	}
	return Capital(AdminWhy(f))
}
