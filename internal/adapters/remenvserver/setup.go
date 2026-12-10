package remenvserver

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
)

const (
	maxSetupBytes = 64 << 10
	maxSetups     = 64
)

func checkSetup(setup []string) error {
	if len(setup) > maxSetups {
		return fmt.Errorf("a start runs at most %d setup commands", maxSetups)
	}
	for _, c := range setup {
		if strings.ContainsRune(c, 0) {
			return errors.New("a setup command holds a NUL")
		}
		if len(c) > maxSetupBytes {
			return fmt.Errorf("a setup command is at most %d bytes", maxSetupBytes)
		}
	}
	return nil
}

func runSetup(scripts, env []string, out io.Writer) error {
	for _, c := range scripts {
		cmd := exec.Command("/bin/sh", "-e", "-c", c)
		cmd.Env, cmd.Stdout, cmd.Stderr = env, out, out
		if err := cmd.Run(); err != nil {
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			}
			words := fmt.Sprintf("the space's setup script couldn't run %q.", firstSetupWords(c))
			if code > 0 {
				words = fmt.Sprintf("the space's setup script stopped at %q: it ended with exit code %d.", firstSetupWords(c), code)
			}
			return &InitFailed{Note: launchnote.Note{Kind: launchnote.KindFailed, Cause: launchnote.CauseSetup, Command: firstSetupWords(c), Code: code, Words: words,
				Line: fmt.Sprintf("setup %q: %v", firstSetupWords(c), err)}}
		}
	}
	return nil
}

func firstSetupWords(c string) string {
	c, _, _ = strings.Cut(strings.TrimSpace(c), "\n")
	if len(c) > 60 {
		c = c[:60] + "…"
	}
	return c
}
