package sandbox

import "github.com/ThreeDotsLabs/bento/internal/core"

type RemEnvReachKind int

const (
	RemEnvSent RemEnvReachKind = iota + 1
	RemEnvSaid
	RemEnvMeaningless
)

type RemEnvReach struct {
	Kind RemEnvReachKind
	Row  string
	Why  string
	Set  func(core.Sandbox) bool
}

var RemEnvReaches = map[string]RemEnvReach{
	"Type":   {Kind: RemEnvMeaningless, Why: "a host's agents run in Docker there whatever this Mac's kind"},
	"Preset": {Kind: RemEnvMeaningless, Why: "a preset is the rows under it; each row's reach is its own"},
	"Git":    {Kind: RemEnvSent},
	"Worktrees": {Kind: RemEnvSaid, Row: "sandbox.worktrees", Set: func(sb core.Sandbox) bool { return sb.Worktrees != "" && sb.Worktrees != core.WorktreesHidden },
		Why: "agents don't see other worktrees yet (bento doesn't mount them there)."},
	"Home":   {Kind: RemEnvSent},
	"Skills": {Kind: RemEnvSent},
	"Caches": {Kind: RemEnvSaid, Row: "sandbox.caches.*", Set: func(sb core.Sandbox) bool { return len(sb.Caches) > 0 },
		Why: "caches aren't persisted between starts yet."},
	"Folders": {Kind: RemEnvSaid, Row: "sandbox.folders.*", Set: func(sb core.Sandbox) bool { return len(sb.Folders) > 0 },
		Why: "the worktree is already on that machine, so these folders are built directly where agents run."},
	"Network": {Kind: RemEnvSent},
	"Except":  {Kind: RemEnvSent},
	"Ports":   {Kind: RemEnvSent},
	"Secrets": {Kind: RemEnvSaid, Row: "sandbox.secrets.*", Set: func(sb core.Sandbox) bool { return len(sb.Secrets) > 0 },
		Why: "agents don't receive these secrets yet (bento doesn't send Mac secrets to remote machines)."},
	"Docker": {Kind: RemEnvSaid, Row: "sandbox.docker", Set: func(sb core.Sandbox) bool { return sb.Docker == core.DockerSocket },
		Why: "agents don't get Docker access (bento doesn't expose the remote machine's Docker socket to containers)."},
	"AllowSudo": {Kind: RemEnvSaid, Row: "sandbox.allow-sudo", Set: func(sb core.Sandbox) bool { return sb.AllowSudo },
		Why: "sudo isn't available (containers run without privilege escalation)."},
	"Edits": {Kind: RemEnvSent},
	"Tools": {Kind: RemEnvSent},
	"OtherSpaces": {Kind: RemEnvSaid, Row: "sandbox.tools", Set: func(sb core.Sandbox) bool { return !sb.OtherSpaces.IsZero() },
		Why: "agents can't access other spaces through bento's tools yet."},
	"Image": {Kind: RemEnvSaid, Row: "sandbox.image.dockerfile", Set: func(sb core.Sandbox) bool { return sb.Image.Dockerfile != "" || sb.Image.Tag != "" },
		Why: "agents run bento's image with the space's packages (custom images from this Mac aren't built there yet)."},
	"Agent": {Kind: RemEnvSaid, Row: "sandbox.agent", Set: func(sb core.Sandbox) bool { return sb.Agent != "" },
		Why: "agents run Claude Code, Codex, or OpenCode as configured by bento (custom commands aren't supported there)."},
	"Env": {Kind: RemEnvSent},
	"Mounts": {Kind: RemEnvSaid, Row: "sandbox.folders.*", Set: func(sb core.Sandbox) bool { return len(sb.Mounts) > 0 },
		Why: "a folder of this Mac can't be mounted on another machine."},
	"Setup": {Kind: RemEnvSent},
	"Services": {Kind: RemEnvSaid, Row: "sandbox.services.*", Set: func(sb core.Sandbox) bool { return len(sb.Services) > 0 },
		Why: "these don't run yet: bento starts a service only beside a sandbox on this Mac."},
	"Limits": {Kind: RemEnvSent},
	"VM":     {Kind: RemEnvMeaningless, Why: "the Private VM of this Mac"},
	"Extras": {Kind: RemEnvSaid, Row: "sandbox.extras", Set: func(sb core.Sandbox) bool { return sb.GPU() },
		Why: "agents don't get GPU access in remote environments yet."},
	"Toolchains":     {Kind: RemEnvSent},
	"ToolUpdates":    {Kind: RemEnvSent},
	"Packages":       {Kind: RemEnvSent},
	"Frozen":         {Kind: RemEnvSent},
	"FrozenPackages": {Kind: RemEnvSent},
}

func RemEnvNotes(key string, sb core.Sandbox) []string {
	var out []string
	for _, name := range remEnvReachOrder {
		r := RemEnvReaches[name]
		if r.Kind == RemEnvSaid && r.Row == key && r.Set(sb) {
			out = append(out, r.Why)
		}
	}
	return out
}

var remEnvReachOrder = []string{"Type", "Preset", "Git", "Worktrees", "Home", "Skills", "Caches", "Folders", "Network", "Except", "Ports",
	"Secrets", "Docker", "AllowSudo", "Edits", "Tools", "OtherSpaces", "Image", "Agent", "Env", "Mounts", "Setup", "Services", "Limits", "VM", "Extras",
	"Toolchains", "ToolUpdates", "Packages", "Frozen", "FrozenPackages"}
