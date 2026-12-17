package remenv

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/semver"
)

type Carried struct {
	Revision        uint64
	Size            int64
	Signed          bool
	MinGlibc        string
	Version, SHA256 string
	ServerVersion   semver.Version
	Missing         string
}

func (c Carried) VersionOf() semver.Version {
	if c.ServerVersion.IsZero() {
		return semver.Revision(c.Revision)
	}
	return c.ServerVersion
}

func (c Carried) Checks(h Hello) bool {
	return c.Missing == "" && c.SHA256 != "" && h.Revision == c.Revision && h.SHA256 == c.SHA256
}

type SentServer struct {
	Revision uint64 `json:"revision"`
	SHA256   string `json:"sha256"`
	Signed   bool   `json:"signed,omitempty"`
}

func ServerWords(c Carried, h Hello, s ServerFacts, sent []SentServer, now time.Time) string {
	if h.Revision == 0 {
		return "not read yet"
	}
	if c.Checks(h) {
		return c.Provenance()
	}
	for _, x := range sent {
		if h.SHA256 != "" && x.SHA256 == h.SHA256 && x.Revision == h.Revision {
			return Carried{Signed: x.Signed}.Provenance()
		}
	}
	if s.From != "" {
		return strings.TrimPrefix(putBy(s, now), ", ") + "; not checked on this Mac"
	}
	return "not checked on this Mac"
}

func SentNote(signed bool) string {
	if signed {
		return "a signed release"
	}
	return "a development build, not signed"
}

func (c Carried) Provenance() string {
	if c.Signed {
		return "a signed release"
	}
	return "a development build"
}

type DockerAnswer string

const (
	AnswerAccount DockerAnswer = "account"
	AnswerMachine DockerAnswer = "machine"
)

type Choice struct {
	Docker       DockerAnswer
	Keys         []string `json:",omitempty"`
	LingerAnyway bool
	SandboxDir   string
}

const (
	NoSudo        = "No sudo"
	NeedsSudo     = "Needs sudo"
	NeedsSudoOnce = "Needs sudo once"
)

type Plan struct {
	RemEnv, Account string
	Machine         string
	Already         []string
	Server          ServerStep
	Docker          DockerStep
	Sandbox         SandboxStep
	SignIn          SignInStep
	Asked           []string
	Waits           string
	Unread          []string
}

type ServerCase int

const (
	ServerInstall ServerCase = iota
	ServerSame
	ServerOlder
	ServerNewer
	ServerCantRun
	ServerNoLinger
	ServerMissing
)

type ServerStep struct {
	Case        ServerCase
	Title, Meta string
	NoSudo      bool
	Note, Body  string
	Ticked      bool
	Failed      bool
	Linger      *RootLines
	Under       string
	Waits       string
}

func (s ServerStep) RunName() string {
	switch s.Case {
	case ServerOlder:
		return "Update bento's server"
	case ServerSame, ServerNewer:
		return s.Title
	}
	return "Install bento's server"
}

type DockerStep struct {
	Status  string
	Answers []Answer
	Picked  DockerAnswer
	Lines   *RootLines
	Ticked  bool
	Problem string
	Unused  string
}

const MachineDockerMin = "20.10"

type Answer struct {
	ID     DockerAnswer
	Title  string
	Sudo   string
	Detail string
	Body   string
	Amber  bool
	Grey   string
}

func (d DockerStep) RunName() string {
	for _, a := range d.Answers {
		if a.ID != d.Picked {
			continue
		}
		switch {
		case strings.HasPrefix(a.Title, "Use"):
			return a.Title
		case a.ID == AnswerAccount:
			return "Install Docker in this account"
		default:
			return "Install the machine's Docker"
		}
	}
	return "Docker"
}

type SandboxStep struct {
	Dir string
}

func (s SandboxStep) RunName() string { return "Try a sandbox in " + s.Dir }

type SignInStep struct {
	Use       string
	Title     string
	Paragraph string
	SignIn    bool
}

const ImageStepName = "Build the sandbox's image"

type UseAccount struct {
	Name   string
	SignIn bool
	Keys   bool
}

func SignInToName(account, _ string) string { return "Sign in to " + account }

func KeysName(_ string) string { return "Sign in & access" }

const DefaultSandboxDir = "~/src"

func SandboxDirProblem(dir string) string {
	switch {
	case dir == "":
		return "Type a folder in the remote environment"
	case !strings.HasPrefix(dir, "~/") && !strings.HasPrefix(dir, "/"):
		return "A folder starts with ~/ or /"
	case len(dir) > 200:
		return "That folder's name is too long"
	case strings.ContainsAny(dir, ":,\x00"):
		return "A folder for a sandbox can't have : or , in its name"
	case slices.Contains(strings.Split(dir, "/"), ".."):
		return "A folder for a sandbox can't go up with .."
	}
	for _, r := range dir {
		if r < 0x20 || r == 0x7f {
			return "That folder's name has a character that isn't printed"
		}
	}
	return ""
}

func SameDir(a, b string) bool {
	norm := func(d string) string {
		if d == "" {
			d = DefaultSandboxDir
		}
		return strings.TrimSuffix(d, "/")
	}
	return norm(a) == norm(b)
}

func ProbeNote(sandboxUID, account uint32) string {
	switch {
	case sandboxUID == 0:
		return "it wrote, you edited, the files came back yours"
	case sandboxUID == account:
		return "the sandbox's user is this account: nothing to share"
	}
	return fmt.Sprintf("the sandbox's user is uid %d here: it wrote, you edited, the files came back yours", sandboxUID)
}

const (
	StartSetupLabel    = "Start Setup"
	ContinueSetupLabel = "Continue Setup"
)

func SetUpLabel(_ string) string { return StartSetupLabel }

func PlanOf(remEnv string, f Facts, c Carried, ch Choice, now time.Time) Plan {
	return PlanUsing(remEnv, f, c, ch, now, UseAccount{Keys: true})
}

func PlanUsing(remEnv string, f Facts, c Carried, ch Choice, now time.Time, use UseAccount) Plan {
	p := Plan{RemEnv: remEnv, Account: Name(f.Account, remEnv), Unread: f.Unread}
	p.Machine = strings.TrimSuffix(p.Account+" · "+f.Machine(), " · ")
	p.Server = serverStep(remEnv, f, c, ch, now)
	p.Docker = dockerStep(remEnv, f, ch)
	dir := ch.SandboxDir
	if dir == "" {
		dir = DefaultSandboxDir
	}
	p.Sandbox = SandboxStep{Dir: dir}
	p.SignIn = signInStep(remEnv, use)
	p.Already = already(f)
	p.Asked = asked(p, f)
	p.Waits = waits(remEnv, p, ch)
	return p
}

func already(f Facts) []string {
	var out []string
	if w := f.WayWords(); w != "" {
		out = append(out, w)
	}
	if f.Git != "" {
		out = append(out, "git "+shortVersion(f.Git))
	}
	if f.HomeFree > 0 {
		out = append(out, GB(f.HomeFree)+" free")
	}
	if f.Linger {
		out = append(out, "Programs keep running after you log out")
	}
	if d := f.Docker.Machine; d.Path != "" && d.Answers && !d.Snap && !d.IsPodman {
		out = append(out, "Docker "+shortVersion(firstNonEmpty(d.Server, d.Version))+", the machine's")
	}
	if d := f.Docker.Account; d.Installed && d.Running {
		out = append(out, "Docker "+shortVersion(d.Version)+" in this account")
	}
	return out
}

func shortVersion(v string) string {
	parts := strings.Split(v, ".")
	if len(parts) > 2 {
		parts = parts[:2]
	}
	return strings.Join(parts, ".")
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func serverStep(remEnv string, f Facts, c Carried, ch Choice, now time.Time) ServerStep {
	s := ServerStep{Title: "Install bento's server", NoSudo: true}
	s.Meta = MB(c.Size) + " · " + c.Provenance()
	have := f.Server.Newest()
	switch {
	case c.Missing != "" && have == 0:
		s.Case, s.Failed, s.NoSudo, s.Meta = ServerMissing, true, false, ""
		s.Title = "bento's server can't be sent to " + remEnv
		s.Note = c.Missing + ". Nothing is sent."
		s.Waits = c.Missing
		return s
	case f.System != "" && f.System != "Linux" || f.Arch != "" && f.Arch != "arm64" && f.Arch != "amd64":
		s.Case, s.Failed, s.NoSudo, s.Meta = ServerCantRun, true, false, ""
		s.Title = "bento's server can't run on " + remEnv
		s.Note = fmt.Sprintf("%s is %s on %s; bento's server runs on Linux on arm64 and amd64. Nothing is sent.", remEnv, firstNonEmpty(f.System, "an unknown system"), firstNonEmpty(f.Arch, "an unknown processor"))
		s.Waits = remEnv + " needs Linux on arm64 or amd64 for bento's server"
		return s
	case !GlibcAtLeast(f.Glibc, c.MinGlibc):
		s.Case, s.Failed, s.NoSudo, s.Meta = ServerCantRun, true, false, ""
		s.Title = "bento's server can't run on " + remEnv
		found := "no glibc bento could read"
		if f.Glibc != "" {
			found = "glibc " + f.Glibc
		}
		s.Note = fmt.Sprintf("%s has %s; bento's server needs %s or newer. Nothing is sent.", remEnv, found, c.MinGlibc)
		s.Waits = remEnv + " needs glibc " + c.MinGlibc + " or newer for bento's server"
		return s
	case have == 0 && (f.HomeNoExec || homeTooSmall(f, c)):
		need := 2 * c.Size
		why := "~ doesn't let programs run"
		if !f.HomeNoExec {
			why = fmt.Sprintf("~ has %s free", MB(f.HomeFree))
		}
		ses := f.Session
		if ValidSession(ses.Path) && ses.Exec && ses.Free >= need {
			s.Under = ses.Path
			s.Note = fmt.Sprintf("%s, so it goes in %s, linked from ~: %s empties that at each restart, and bento sends it again then", why, ses.Path, remEnv)
			return s
		}
		s.Case, s.Failed, s.NoSudo, s.Meta = ServerCantRun, true, false, ""
		s.Title = "bento's server can't run on " + remEnv
		sesWhy := "there is no session folder"
		switch {
		case ses.Path != "" && !ses.Exec:
			sesWhy = ses.Path + " doesn't let programs run either"
		case ses.Path != "":
			sesWhy = fmt.Sprintf("%s has %s free", ses.Path, MB(ses.Free))
		}
		s.Note = fmt.Sprintf("bento's server needs %s free in a folder that lets programs run: %s, and %s. Nothing is sent.", MB(need), why, sesWhy)
		s.Waits = fmt.Sprintf("bento's server needs %s free in a folder of %s that lets programs run", MB(need), remEnv)
		return s
	case have == c.Revision && c.Revision != 0:
		s.Case, s.Ticked = ServerSame, true
		s.Title = "bento's server is installed"
		s.Note = "already there: revision " + strconv.FormatUint(have, 10) + putBy(f.Server, now) + " · nothing to send"
	case have > c.Revision:
		s.Case, s.Ticked = ServerNewer, true
		s.Title = "bento's server is installed"
		s.Note = fmt.Sprintf("already there: revision %d, newer than this Mac's %d · bento uses it and changes nothing", have, c.Revision)
	case have != 0:
		s.Case, s.Meta = ServerOlder, ""
		s.Title = "Update bento's server"
		s.Note = fmt.Sprintf("revision %d is there, not running · this Mac carries %d", have, c.Revision)
		s.Body = "bento updates it in place."
		if f.Server.Running != 0 {
			n := f.Server.Agents
			s.Note = fmt.Sprintf("revision %d runs there, %s · this Mac carries %d", have, agentsWorking(n), c.Revision)
			switch n {
			case 0:
			case 1:
				s.Body = "bento updates it in place and the agent keeps working. If it can't, it starts again with its conversation and gets the Resume prompt."
			default:
				s.Body = fmt.Sprintf("bento updates it in place and the %d agents keep working. If it can't, they start again with their conversations and get the Resume prompt.", n)
			}
		}
	}
	if !f.Linger && f.LingerSelf == "no" && !ch.LingerAnyway && (s.Case == ServerInstall || s.Case == ServerOlder) {
		return LingerRefused(remEnv, f, s)
	}
	return s
}

func agentsWorking(n int) string {
	switch n {
	case 0:
		return "no agent working"
	case 1:
		return "1 agent working"
	}
	return strconv.Itoa(n) + " agents working"
}

func ServerUnder(f Facts, c Carried) string {
	if !f.HomeNoExec && !homeTooSmall(f, c) {
		return ""
	}
	if ses := f.Session; ValidSession(ses.Path) && ses.Exec && ses.Free >= 2*c.Size {
		return ses.Path
	}
	return ""
}

func homeTooSmall(f Facts, c Carried) bool {
	return f.HomeFree > 0 && c.Size > 0 && f.HomeFree < 2*c.Size
}

func LingerRefused(remEnv string, f Facts, s ServerStep) ServerStep {
	s.Case = ServerNoLinger
	s.Note = remEnv + " ends this account's programs at logout"
	s.Body = "bento's server and its agents would end with your last connection, and this account may not change that."
	if l, ok := LingerLine(f); ok {
		s.Linger = &l
	}
	return s
}

const LingerAnywayCost = "Go On Anyway: agents there end when the last connection closes."

func putBy(s ServerFacts, now time.Time) string {
	if s.From == "" {
		return ""
	}
	out := ", put there from " + s.From
	if !s.At.IsZero() {
		out += " " + Ago(now.Sub(s.At))
	}
	return out
}

func Ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	case d < 48*time.Hour:
		return "yesterday"
	}
	return plural(int(d/(24*time.Hour)), "day") + " ago"
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

func dockerStep(remEnv string, f Facts, ch Choice) DockerStep {
	d := DockerStep{}
	pin, hasPin := DockerPins[f.Arch]
	m, acc := f.Docker.Machine, f.Docker.Account
	tooOld := m.Path != "" && !m.Snap && !m.IsPodman && m.Version != "" && !GlibcAtLeast(shortVersion(m.Version), MachineDockerMin)
	machineUsable := m.Path != "" && m.Answers && !m.Snap && !m.IsPodman && !tooOld
	machineDenied := m.Path != "" && m.Denied && !m.Snap && !m.IsPodman && !tooOld
	accLines, accOK, accWhy := AccountDockerLines(f, remEnv)
	lackLines, lackOK, lackWhy := LackingLines(f, remEnv)
	accLackLines, accLackOK, accLackWhy := AccountLackingLines(f, remEnv)
	lackDetail := func(a *Answer, l RootLines, ok bool, why, ran string) {
		switch {
		case !ok:
			a.Grey = why
		case len(l.Lines) == 0:
		case l.ForAdmin:
			a.Sudo, a.Detail = NeedsSudoOnce, "an admin runs "+l.Count()
		default:
			a.Sudo, a.Detail = NeedsSudoOnce, ran
		}
	}

	account := Answer{ID: AnswerAccount, Title: "Install in this account"}
	switch {
	case acc.Installed && acc.Running:
		account.Title, account.Sudo, account.Detail = "Use Docker in this account", NoSudo, "nothing to install"
		account.Body = "Docker " + shortVersion(acc.Version) + " is already here. Sandboxes stay in this account, not root."
		lackDetail(&account, accLackLines, accLackOK, accLackWhy, "for "+accLackLines.Count())
	case !hasPin:
		account.Grey = "bento pins no Docker for " + firstNonEmpty(f.Arch, "this processor")
		account.Sudo = NoSudo
	case !accOK:
		account.Sudo, account.Grey = NeedsSudoOnce, accWhy
	case len(accLines.Lines) > 0 && accLines.ForAdmin:
		account.Sudo, account.Detail = NeedsSudoOnce, "an admin runs "+accLines.Count()
		account.Body = MB(pin.Unpacked()) + " into ~/bin, then no more sudo. Sandboxes stay in this account."
	case len(accLines.Lines) > 0:
		account.Sudo, account.Detail = NeedsSudoOnce, "for "+accLines.Count()
		account.Body = MB(pin.Unpacked()) + " into ~/bin, then no more sudo. Sandboxes stay in this account."
	default:
		account.Sudo, account.Detail = NoSudo, MB(pin.Unpacked())+" · into ~/bin"
		account.Body = "Verified ready for this account. Nothing outside the account changes."
	}
	if machineUsable && !(acc.Installed && acc.Running) {
		account.Body = "A second Docker. Sandboxes stay in this account, not root."
	}

	machine := Answer{ID: AnswerMachine, Amber: true}
	docker := groupOf(f.Groups, "docker")
	switch {
	case tooOld:
		machine.Title, machine.Sudo, machine.Detail = "Use the machine's Docker", NeedsSudo, "too old"
		machine.Grey = "Docker " + m.Version + " is too old: bento needs " + MachineDockerMin + " or newer"
	case machineUsable:
		machine.Title, machine.Sudo, machine.Detail = "Use the machine's Docker", NoSudo, "nothing to install"
		machine.Body = "In its docker group: " + members(docker, Name(f.Account, remEnv)) + ". Each can act as root on this machine."
		lackDetail(&machine, lackLines, lackOK, lackWhy, runAtStep2)
	case m.Path != "" && !m.Running && !m.Snap && !m.IsPodman:
		machine.Title, machine.Sudo, machine.Detail = "Use the machine's Docker", NeedsSudo, "not running"
		machine.Body = "Docker isn't running yet. Members of its docker group can act as root on this machine."
		if _, ok, why := StartDockerLine(f, remEnv); !ok {
			machine.Grey = why
		}
	case machineDenied:
		machine.Title, machine.Sudo = "Use the machine's Docker", NeedsSudo
		group := firstNonEmpty(m.SocketGroup, "docker")
		machine.Body = "Docker " + shortVersion(m.Version) + " is here; adds " + f.Account + " to " + group + " (" + members(withMember(groupOf(f.Groups, group), f.Account), Name(f.Account, remEnv)) + "). Each can act as root on this machine."
		if l, ok, why := GroupLine(f, remEnv); !ok {
			machine.Grey = why
		} else if l.ForAdmin {
			machine.Detail = "an admin runs " + l.Count()
		} else {
			machine.Detail = runAtStep2
		}
	case m.Path != "" && m.Running && !m.Snap && !m.IsPodman:
		machine.Title, machine.Sudo, machine.Detail = "Use the machine's Docker", NeedsSudo, "doesn't answer"
		machine.Grey = "Docker on this machine doesn't answer"
	default:
		machine.Title, machine.Sudo, machine.Detail = "Install the machine's Docker", NeedsSudo, runAtStep2
		if !f.CanSudo() {
			machine.Detail = "an admin runs the lines"
		}
		if docker != nil && len(docker.Members) > 0 {
			machine.Body = "Docker group becomes " + members(withMember(docker, f.Account), Name(f.Account, remEnv)) + ". Each can act as root on this machine."
		} else {
			machine.Body = "Adds " + f.Account + " to the docker group (can act as root on this machine)."
		}
		if _, ok, why := MachineDockerLines(f, remEnv); !ok && m.Path == "" {
			machine.Grey = why
		}
	}

	switch {
	case acc.Installed && acc.Running:
		d.Status = "Docker " + shortVersion(acc.Version) + " in this account"
		d.Answers = []Answer{account, machine}
	case machineUsable:
		d.Status = "Docker " + shortVersion(firstNonEmpty(m.Server, m.Version)) + " on this machine"
		d.Answers = []Answer{machine, account}
	case machineDenied:
		d.Status = "Docker " + shortVersion(m.Version) + " · " + f.Account + " not in " + firstNonEmpty(m.SocketGroup, "docker") + " group"
		d.Answers = []Answer{machine, account}
	case account.Grey != "":
		d.Status = "Not installed"
		d.Answers = []Answer{machine, account}
	default:
		d.Status = "Not installed"
		if len(accLines.Lines) > 0 {
			d.Status += " · " + missingWords(f)
		}
		d.Answers = []Answer{account, machine}
	}
	switch {
	case m.Snap:
		d.Problem = "Docker " + m.Version + " from snap is at " + m.Path + ": bento doesn't use it (snap keeps it from your folders), and uninstalls nothing. bento needs Docker from the system's packages or docker.com, or Docker in this account"
	case tooOld:
		d.Problem = "Docker " + m.Version + " at " + m.Path + " is too old: bento needs " + MachineDockerMin + " or newer, and uninstalls nothing. Docker in this account needs no update of it"
	case m.IsPodman || f.Docker.Podman && m.Path == "":
		d.Problem = "Only Podman is on " + remEnv + ": it counts as no Docker. bento needs Docker, the machine's or in this account"
	}

	if acc.Installed && acc.BentoPut && ch.Docker == AnswerMachine {
		d.Unused = "Docker in this account is installed but not used"
	}
	d.Picked = ch.Docker
	if d.Picked == "" || answerGrey(d.Answers, d.Picked) != "" {
		d.Picked = d.Answers[0].ID
		if answerGrey(d.Answers, d.Picked) != "" {
			d.Picked = d.Answers[1].ID
		}
	}
	switch d.Picked {
	case AnswerAccount:
		switch {
		case acc.Installed && acc.Running && len(accLackLines.Lines) > 0:
			d.Lines = &accLackLines
		case acc.Installed && acc.Running:
			d.Ticked = true
		case accOK && len(accLines.Lines) > 0:
			d.Lines = &accLines
		}
	case AnswerMachine:
		switch {
		case machineUsable && len(lackLines.Lines) > 0:
			d.Lines = &lackLines
		case machineUsable:
			d.Ticked = true
		case m.Path != "" && !m.Running:
			if l, ok, _ := StartDockerLine(f, remEnv); ok {
				d.Lines = &l
			}
		case machineDenied:
			if l, ok, _ := GroupLine(f, remEnv); ok {
				d.Lines = &l
			}
		case m.Path != "":
		default:
			if l, ok, _ := MachineDockerLines(f, remEnv); ok {
				d.Lines = &l
			}
		}
	}
	return d
}

func missingWords(f Facts) string {
	n := 0
	if f.NeedsGit() {
		n++
	}
	if !f.NewUIDMap {
		n++
	}
	if f.NeedsIPTables() {
		n++
	}
	if f.NeedsUserBus() {
		n++
	}
	if f.NeedsSetFACL() {
		n++
	}
	if !f.SubUID.Enough() || !f.SubGID.Enough() {
		n++
	}
	if NeedsProfile(f) {
		n++
	}
	if n == 1 {
		return "1 prerequisite needs sudo"
	}
	return fmt.Sprintf("%d prerequisites need sudo", n)
}

const runAtStep2 = "you press Run at step 2"

func answerGrey(as []Answer, id DockerAnswer) string {
	for _, a := range as {
		if a.ID == id {
			return a.Grey
		}
	}
	return "no such answer"
}

func groupOf(gs []Group, name string) *Group {
	for i := range gs {
		if gs[i].Name == name {
			return &gs[i]
		}
	}
	return nil
}

func members(g *Group, self string) string {
	if g == nil {
		return "nobody yet"
	}
	if len(g.Members) == 0 {
		if g.Directory {
			return "bento can't see who is in it"
		}
		return "nobody yet"
	}
	account, _, _ := strings.Cut(self, "@")
	var out []string
	for _, m := range g.Members {
		if m == account {
			out = append(out, self)
			continue
		}
		out = append(out, m)
	}
	return joinAnd(out)
}

func withMember(g *Group, account string) *Group {
	if g == nil || account == "" || slices.Contains(g.Members, account) {
		return g
	}
	out := *g
	out.Members = append(slices.Clone(g.Members), account)
	return &out
}

func joinAnd(s []string) string {
	switch len(s) {
	case 0:
		return ""
	case 1:
		return s[0]
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

func signInStep(remEnv string, use UseAccount) SignInStep {
	if use.SignIn {
		return SignInStep{
			Use:       use.Name,
			Title:     SignInToName(use.Name, remEnv),
			SignIn:    true,
			Paragraph: "Signs in to " + use.Name + " directly on this machine via browser at step 4 (or skip until first agent). Nothing leaves this Mac.",
		}
	}
	starts := ""
	if use.Name != "" {
		starts = "New Claude agents start on " + use.Name + ". "
	}
	return SignInStep{
		Title:     KeysName(remEnv),
		Paragraph: starts + "Ticked keys stay in bento's server memory on this machine until you remove them in Settings. A Claude plan signs in on this machine when an agent starts.",
	}
}

func asked(p Plan, f Facts) []string {
	var out []string
	if l := p.Docker.Lines; l != nil {
		switch {
		case l.ForAdmin:
			out = append(out, "Admin runs "+l.Count()+" as root")
		case f.Sudo == SudoNoPassword:
			out = append(out, "Press Run at step 2 (no password)")
		default:
			out = append(out, "Sudo password at step 2 (in this tab)")
		}
	}
	if p.SignIn.SignIn {
		out = append(out, "Sign in to "+p.SignIn.Use+" in browser (optional)")
	}
	return out
}

func waits(remEnv string, p Plan, ch Choice) string {
	switch {
	case p.Server.Waits != "":
		return p.Server.Waits
	case answerGrey(p.Docker.Answers, p.Docker.Picked) != "":
		return answerGrey(p.Docker.Answers, p.Docker.Picked)
	}
	return ""
}

func UpdateDue(c Carried, running uint64, hello Hello) (due, other bool) {
	switch {
	case c.Missing != "" || c.Revision == 0:
		return false, false
	case c.Revision > running:
		return true, false
	}
	other = c.Revision == running && hello.Revision == c.Revision && c.SHA256 != "" && hello.SHA256 != "" && hello.SHA256 != c.SHA256
	return other, other
}
