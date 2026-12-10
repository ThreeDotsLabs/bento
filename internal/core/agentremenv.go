package core

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (s *State) AgentRemEnvOf(ag *Agent) (h RemEnv, linkDown bool, ok bool) {
	_, wt := s.worktree(ag.WorktreeID)
	if wt == nil || wt.RemEnv == "" {
		return RemEnv{}, false, false
	}
	h, ok = s.RemEnv(wt.RemEnv)
	if !ok {
		return RemEnv{}, false, false
	}
	for k := range wt.Tabs {
		panes := wt.Tabs[k].Panes
		for p := range panes {
			if panes[p].ID == ag.PaneID {
				return h, panes[p].RemEnvLinkDown, true
			}
		}
	}
	return h, false, true
}

func RemEnvFolderWords(h RemEnv, wtPath string) string {
	_, there, ok := remenv.SplitRemEnvPath(wtPath)
	if !ok {
		return ""
	}
	if home := strings.TrimSuffix(h.Facts.Home, "/"); home != "" {
		if rest, found := strings.CutPrefix(there, home); found && (rest == "" || rest[0] == '/') {
			there = "~" + rest
		}
	}
	return there + " there"
}

func RemEnvMachineWords(h RemEnv) string {
	f := h.Facts
	if f.OS == "" && f.Arch == "" && f.Cores == 0 && f.Memory == 0 {
		return ""
	}
	var parts []string
	for _, p := range []string{h.Target.Dest, f.OS, f.Arch} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if f.Cores > 0 {
		parts = append(parts, strconv.Itoa(f.Cores)+" "+plural(f.Cores, "core"))
	}
	if f.Memory > 0 {
		parts = append(parts, remenv.GB(f.Memory))
	}
	return strings.Join(parts, " · ")
}
