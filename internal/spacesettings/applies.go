package spacesettings

import (
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

var rowOptions = map[string]sandbox.Option{
	"sandbox.network": sandbox.OptNetwork, "sandbox.except": sandbox.OptNetwork, "sandbox.ports": sandbox.OptPorts, core.ForwardRulesKey: sandbox.OptPorts,
	"sandbox.docker": sandbox.OptDocker, "sandbox.allow-sudo": sandbox.OptSudo, "sandbox.git": sandbox.OptGit,
	"sandbox.worktrees": sandbox.OptWorktrees, "sandbox.home": sandbox.OptHome, "sandbox.skills": sandbox.OptSkills,
	"sandbox.image.dockerfile": sandbox.OptImage, "sandbox.image.context": sandbox.OptImage, "sandbox.image.tag": sandbox.OptImage,
	"sandbox.image.user": sandbox.OptImage, "sandbox.image.own-claude": sandbox.OptImage, "sandbox.image.args.*": sandbox.OptImage,
	"tools.*": sandbox.OptImage, "tool-updates.*": sandbox.OptImage, "packages": sandbox.OptImage,
	"sandbox.agent": sandbox.OptAgent, "sandbox.env.*": sandbox.OptSetup, "sandbox.setup": sandbox.OptSetup,
	"sandbox.services.*": sandbox.OptSetup, "sandbox.secrets.*": sandbox.OptSecrets, "sandbox.caches.*": sandbox.OptCaches,
	"sandbox.folders.*":        sandbox.OptFiles,
	"sandbox.limits.memory-mb": sandbox.OptLimits, "sandbox.limits.cpus": sandbox.OptLimits,
	"sandbox.limits.memory-percent": sandbox.OptLimits, "sandbox.limits.cpus-percent": sandbox.OptLimits,
}

var containRows = map[string]string{
	"sandbox.other-spaces.*": "Not available · with no sandbox that holds them apart, agents read your Mac as you do, so bento can't hide a space from them",
}

var containRowsMac = map[string]string{
	"sandbox.other-spaces.*": "Not available · in the Mac sandbox agents reach bento as you do, so bento can't hide a space from them; they read none of its files",
}

var vmRows = []string{"sandbox.vm.cpus", "sandbox.vm.memory-gb", "sandbox.vm.disk-gb", "sandbox.vm.stop-after-min"}

var everywhereRows = map[string]string{
	"sandbox.runs-in": "it is how agents run",
	"sandbox.tools":   "bento's tools are given to agents however they run",
	"sandbox.extras":  "the GPU is in each sandbox; the extras are the Mac sandbox's, said by its values",
}

var notInRows = map[string]map[core.SandboxType]string{
	"sandbox.built-inside": {core.SandboxMac: "Not available · " + sandbox.MacNoBuiltInside},
	"sandbox.except": {
		core.SandboxNone: "Not available · everything is reachable",
		core.SandboxMac:  "Not available · the Mac sandbox can't filter by address: its network is open, or only bento, the localhost ports you list and HTTPS",
	},
}

var gitRows = []string{"sandbox.git", "sandbox.worktrees", "worktree.path", "worktree.on-create", "worktree.on-remove"}

var runsTypes = []core.SandboxType{core.SandboxNone, core.SandboxMac, core.SandboxDocker, core.SandboxVM}

func NotIn(key string) map[core.SandboxType]string {
	r, ok := Find(key)
	if !ok {
		return nil
	}
	out := map[core.SandboxType]string{}
	if why, ok := containRows[r.Key]; ok {
		for _, t := range runsTypes {
			if !(core.Sandbox{Type: t}).Contains() {
				out[t] = why
			}
			if mac, ok := containRowsMac[r.Key]; ok && t == core.SandboxMac {
				out[t] = mac
			}
		}
		return out
	}
	if why, ok := notInRows[r.Key]; ok {
		for t, w := range why {
			out[t] = w
		}
		return out
	}
	for _, k := range vmRows {
		if r.Key == k {
			for _, t := range runsTypes {
				if t != core.SandboxVM {
					out[t] = "Not available · only a Private VM has a VM of its own"
				}
			}
			return out
		}
	}
	o, ok := rowOptions[r.Key]
	if !ok {
		return nil
	}
	for _, t := range runsTypes {
		if c := sandbox.Availability(t, o); c.Avail == sandbox.NotAvailable {
			out[t] = "Not available · " + c.Text
		}
	}
	return out
}

func NeedsGit(key string) bool {
	r, ok := Find(key)
	if !ok {
		return false
	}
	for _, k := range gitRows {
		if r.Key == k {
			return true
		}
	}
	return false
}

func DoesntApply(key string, t core.SandboxType, git bool) string {
	if !git && NeedsGit(key) {
		return "needs git: the folder isn't a git repository"
	}
	return NotIn(key)[t]
}

func AppliesWords(key string) string {
	not := NotIn(key)
	var in []string
	for _, t := range runsTypes {
		if _, ok := not[t]; !ok {
			in = append(in, core.RunsWord(t))
		}
	}
	s := "however agents run"
	if len(not) > 0 {
		s = "only with " + strings.Join(in, ", ")
	}
	if NeedsGit(key) {
		s += ", in a git repository"
	}
	return s
}

func NewSpaceYou(team, you []byte, sb core.Sandbox) []byte {
	f, err := spacefile.FromText(team, you)
	if err != nil {
		return you
	}
	var keys []string
	switch {
	case !f.HasSandbox && sb.On():
		keys = spacefile.ChangedKeys(core.Sandbox{}, sb)
	case f.HasSandbox:
		keys = spacefile.ChangedKeys(f.Sandbox, sb)
	}
	if len(keys) == 0 {
		return you
	}
	mem, err := files.NewMemory("/new-space", nil)
	if err != nil {
		return you
	}
	root := "/new-space/folder"
	if err := mem.MkdirAll(filepath.Join(root, ".bento"), 0o755); err != nil {
		return you
	}
	for l, b := range map[spacefile.Layer][]byte{spacefile.Project: team, spacefile.Mine: you} {
		if b != nil {
			if err := mem.WriteFile(filepath.Join(root, l.Rel()), b, 0o644); err != nil {
				return you
			}
		}
	}
	if err := spacefile.SetSandbox(mem, root, spacefile.Mine, sb, keys); err != nil {
		return you
	}
	out, err := mem.ReadFile(filepath.Join(root, spacefile.Mine.Rel()))
	if err != nil {
		return you
	}
	return out
}
