package app

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/helperbin"
)

func notAWorktree(dir string, err error) error {
	reading := "bento couldn't read the git folders of " + dir
	switch {
	case err == nil:
		return nil
	case errors.Is(err, git.ErrNotARepository) && isGits(err):
		return sentenceErr{text: dir + " isn't a git worktree. " + gitSaid("", err), err: err}
	case errors.Is(err, git.ErrNotARepository):
		return sentenceErr{text: dir + " isn't a git worktree.", err: err}
	case isGits(err):
		return sentenceErr{text: reading + ". " + gitSaid("", err), err: err}
	}
	return stepFailed(reading, err)
}

func buildFolderUnread(main, dir string, err error) error {
	sentence := "bento couldn't read the image's build folder"
	if rel, rerr := filepath.Rel(main, dir); rerr == nil && rel != "." {
		sentence += " " + rel
	}
	return stepFailed(sentence, err)
}

func helperNotInstalled(err error) error {
	if errors.Is(err, helperbin.ErrMissing) {
		return err
	}
	return stepFailed(oswords.Say("Bento couldn't install bento-agent on this Mac"), err)
}

func macNotReady(err error) error {
	return stepFailed(oswords.Say("bento couldn't get the sandbox's folders and settings ready on this Mac"), err)
}

func macSandboxNotReady(err error) error {
	return stepFailed("bento couldn't get the Mac sandbox's folders and settings ready", err)
}

func vmWouldRestart(missing []string) error {
	return saidErr{vmRestartNeeded{core.VMRestart{Folders: missing}}}
}

func vmNotGiven(missing []string, err error) error {
	return failedThen("bento couldn't give the VM "+strings.Join(missing, ", ")+".", err)
}

func noFirewallYet(fw *sandbox.Firewall) string {
	return sandbox.NetworkName(fw.Mode) + " isn't available in this version of bento."
}
