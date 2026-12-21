package app

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/vm"
)

const (
	vmRestartAction = "restart_vm"
	vmAsIsAction    = "start_vm_as_is"
)

func (a *App) vmOthers(paneID core.ID) int {
	sp, _, _, ok := a.State.Pane(paneID)
	if !ok {
		return 0
	}
	n := 0
	anyPane(sp, func(p core.Pane) bool {
		if runsInVMBesides(p, paneID) {
			n++
		}
		return false
	})
	return n
}

type vmAnswer int

const (
	vmAsk vmAnswer = iota
	vmAsIs
	vmRestarted
)

type vmRestartNeeded struct{ core.VMRestart }

func (e vmRestartNeeded) Error() string {
	if len(e.Folders) > 0 {
		return "The space's VM doesn't see " + strings.Join(e.Folders, ", ") + " yet, and adding it restarts the VM, which would stop the space's other agents."
	}
	return "The space's VM runs with its old CPUs and memory, and changing them restarts the VM, which would stop the space's other agents."
}

func vmRestartFor(ch vm.Change, worktree string, fsys files.FS) error {
	r := core.VMRestart{Folders: tildeAll(ch.Folders, fsys), Settings: ch.Settings, AsIs: true}
	for _, f := range ch.Folders {
		if worktree == f || strings.HasPrefix(worktree, f+"/") {
			r.AsIs = false
		}
	}
	return saidErr{vmRestartNeeded{r}}
}

func seenMounts(mounts []core.SandboxMount, seen []vm.Mount, fsys files.FS) []core.SandboxMount {
	var out []core.SandboxMount
	for _, m := range mounts {
		src := filepath.Clean(expandPath(fsys, m.Source))
		if len(vm.Cover(seen, []vm.Mount{{Path: src, Writable: !m.ReadOnly}})) == len(seen) {
			out = append(out, m)
		}
	}
	return out
}

func tildeAll(paths []string, fsys files.FS) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = tildePath(fsys, p)
	}
	return out
}

func foldersWords(fs []string) string {
	switch len(fs) {
	case 0:
		return ""
	case 1:
		return fs[0]
	case 2:
		return fs[0] + " and " + fs[1]
	}
	return fs[0] + ", " + fs[1] + " and " + strconv.Itoa(len(fs)-2) + " more"
}

func (a *App) restartVMFor(spaceID, paneID core.ID) {
	a.stopVMThen(spaceID, "Restarting the VM for its new folders…", func() {
		a.answerVM(paneID, vmRestarted)
		a.restartSpaceSandboxes(spaceID, paneID)
	})
}

func (a *App) startVMAsIs(paneID core.ID) {
	a.answerVM(paneID, vmAsIs)
	a.restartSandboxPane(paneID)
}

func (a *App) answerVM(paneID core.ID, ans vmAnswer) {
	if a.sbx.vmAnswer == nil {
		a.sbx.vmAnswer = map[core.ID]vmAnswer{}
	}
	a.sbx.vmAnswer[paneID] = ans
}

func droppedSources(before, after sandbox.Plan, fsys files.FS) []string {
	kept := map[string]bool{}
	for _, m := range after.Mounts {
		kept[m.Source] = true
	}
	var out []string
	for _, m := range before.Mounts {
		if p := tildePath(fsys, m.Source); !kept[m.Source] && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}
