package remenvserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func GitCLI(home, word string, in io.Reader, out, errOut io.Writer) int {
	r, err := remenv.DecodeGitRequest(word)
	if err != nil {
		fmt.Fprintln(errOut, "bento-server git:", err)
		return 128
	}
	return runGit(context.Background(), home, r, in, out, errOut)
}

func runGit(ctx context.Context, home string, r remenv.GitRequest, in io.Reader, out, errOut io.Writer) int {
	local := func(p string) string { return fromMac(p, r.Prefix) }
	dir := filepath.Clean(local(r.Dir))
	home = filepath.Clean(home)
	if dir != home && !strings.HasPrefix(dir, home+string(filepath.Separator)) {
		fmt.Fprintf(errOut, "bento-server git: %s is outside the account's home\n", dir)
		return 128
	}
	args := make([]string, 0, len(r.Args))
	for _, a := range r.Args {
		args = append(args, local(a))
	}
	args = gitcmd.WithUserCredentials(osFiles, dir, args)
	cmd := gitcmd.CommandContext(osFiles, ctx, dir, args...)
	if r.Asked {
		cmd = gitcmd.UserCommandContext(osFiles, ctx, dir, args...)
	}
	cmd.Env = append(cmd.Env, "GIT_ASKPASS=/bin/false", "SSH_ASKPASS=/bin/false")
	for _, kv := range remenv.GitEnv(r.Env) {
		k, v, _ := strings.Cut(kv, "=")
		cmd.Env = append(cmd.Env, k+"="+local(v))
	}
	cmd.Stdin, cmd.Stderr = in, errOut
	translate := printsPaths(r.Args)
	var buf bytes.Buffer
	if translate {
		cmd.Stdout = &buf
	} else {
		cmd.Stdout = out
	}
	err := cmd.Run()
	if translate {
		_, _ = io.WriteString(out, toMac(buf.String(), r.Prefix))
	}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && ctx.Err() == nil:
		return exit.ExitCode()
	case err != nil:
		fmt.Fprintln(errOut, "bento-server git:", err)
		return 128
	}
	return 0
}

func fromMac(word, prefix string) string {
	if rest, ok := strings.CutPrefix(word, prefix+"/"); ok {
		return "/" + rest
	}
	if word == prefix {
		return "/"
	}
	if k, v, ok := strings.Cut(word, "="); ok && strings.HasPrefix(k, "-") {
		if rest, ok := strings.CutPrefix(v, prefix+"/"); ok {
			return k + "=/" + rest
		}
	}
	return word
}

func printsPaths(args []string) bool {
	for i, a := range args {
		if strings.HasPrefix(a, "-") || i > 0 && slices.Contains([]string{"-c", "-C"}, args[i-1]) {
			continue
		}
		return a == "rev-parse" || a == "worktree" && slices.Contains(args[i:], "list")
	}
	return false
}

func toMac(text, prefix string) string {
	var b strings.Builder
	for text != "" {
		field, end := text, ""
		if i := strings.IndexAny(text, "\n\x00"); i >= 0 {
			field, end = text[:i], text[i:i+1]
			text = text[i+1:]
		} else {
			text = ""
		}
		p := strings.TrimPrefix(field, "worktree ")
		if strings.HasPrefix(p, "/") && path.Clean(p) != p {
			continue
		}
		switch {
		case strings.HasPrefix(field, "/"):
			field = prefix + field
		case strings.HasPrefix(field, "worktree /"):
			field = "worktree " + prefix + strings.TrimPrefix(field, "worktree ")
		}
		if end == "" {
			end = "\n"
		}
		b.WriteString(field)
		b.WriteString(end)
	}
	return b.String()
}
