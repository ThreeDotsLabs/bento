package app

import (
	"cmp"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
)

func (a *App) RemEnvIsolationOf(id core.ID) (remenv.Isolation, bool) {
	v, ok := a.remEnvsState().verified[id]
	return v, ok
}

func (a *App) VerifyRemEnvIsolation(id, space core.ID) {
	h, ok := a.State.RemEnv(id)
	link := a.RemEnvs.Link
	if !ok || link == nil {
		return
	}
	st := a.remEnvsState()
	if st.verified == nil {
		st.verified = map[core.ID]remenv.Isolation{}
	}
	if st.verified[id].Running {
		return
	}
	var spec remenv.AgentSpec
	var name, spaceName string
	var pkgs []string
	var runSb core.Sandbox
	spaces := slices.Clone(a.State.Spaces)
	slices.SortStableFunc(spaces, func(x, y core.Space) int {
		return boolRank(x.ID != space) - boolRank(y.ID != space)
	})
	for _, sp := range spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != id || spec.WorktreeDir != "" {
				continue
			}
			_, remote, ok := remenv.SplitRemEnvPath(wt.Path)
			if !ok {
				continue
			}
			spec = remenv.AgentSpec{WorktreeDir: remote, Image: image.Tag(), Docker: h.Docker, ImageUser: remEnvAgentImageUser}
			if repo, _, err := remEnvWorktreeDirs(h, sp.Path, wt.Branch); err == nil {
				spec.RepoDir = repo
			}
			spec.Git, spec.NoNetwork, spec.MemoryMB, spec.CPUs = remEnvSandbox(sp.Sandbox, h, spec.Docker)
			spec.Network = remEnvNetRule(sp.Sandbox)
			pkgs = remEnvPackages(sp.Sandbox.Packages)
			if len(pkgs) > 0 {
				spec.Image = image.PackagesTag(image.Tag(), pkgs)
			}
			name, spaceName, runSb = sp.Name+" / "+wt.DisplayName(), sp.Name, sp.Sandbox
		}
	}
	if spec.WorktreeDir == "" {
		sb := sandbox.NewSpaceSandbox(a.State.Sandboxing, func(core.SandboxType) bool { return true })
		spec = remenv.AgentSpec{RepoDir: cmp.Or(h.Choice.SandboxDir, remenv.DefaultSandboxDir), Image: image.Tag(), Docker: h.Docker, ImageUser: remEnvAgentImageUser}
		spec.Git, spec.NoNetwork, spec.MemoryMB, spec.CPUs = remEnvSandbox(sb, h, spec.Docker)
		spec.Network = remEnvNetRule(sb)
		pkgs = remEnvPackages(sb.Packages)
		if len(pkgs) > 0 {
			spec.Image = image.PackagesTag(image.Tag(), pkgs)
		}
		name, runSb = remenv.ScratchWorktree, sb
	}
	if spec.Docker == "" {
		spec.Docker = remenv.AnswerAccount
	}
	st.verified[id] = remenv.Isolation{Running: true, Worktree: name}
	a.runRemEnvVerify(h, spec, pkgs, name, spaceName, space, runSb)
}
