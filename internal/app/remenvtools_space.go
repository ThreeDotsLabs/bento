package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

func remEnvRevisionNow(ctx context.Context, api remenv.API, h core.RemEnv) uint64 {
	if hello, err := api.Hello(ctx); err == nil && hello.Revision > h.Revision {
		return hello.Revision
	}
	return h.Revision
}

func (a *App) remEnvSpaceTools(ctx context.Context, api remenv.API, h core.RemEnv, sp core.Space, settings core.SandboxSettings, image string, docker remenv.DockerAnswer, screen io.Writer, canAsk bool) (string, []string, error) {
	if len(sp.Sandbox.Toolchains) == 0 {
		return "", nil, nil
	}
	rev := remEnvRevisionNow(ctx, api, h)
	if rev < core.RemEnvSpaceToolsSince {
		return "", nil, &remenv.Failed{Sentence: fmt.Sprintf("The space's Tools on %s need bento's server %d there.", h.Name, core.RemEnvSpaceToolsSince)}
	}
	say := func(what string) { fmt.Fprintf(screen, "%s\r\n", what) }
	lock, err := a.spaceToolLock(ctx, sp.ID, sp.Sandbox, say)
	if err != nil {
		return "", nil, err
	}
	names := lock.Names()
	if len(names) == 0 {
		return "", nil, nil
	}
	var frozen []string
	for n := range frozenNames(sp.Sandbox, sp.Sandbox.Toolchains) {
		frozen = append(frozen, n)
	}
	b, err := json.Marshal(lock)
	if err != nil {
		return "", nil, err
	}
	if slices.ContainsFunc(names, func(n string) bool { return tools.FromNpm(n, lock[n]) }) && rev < remenvapi.NpmToolsSince {
		return "", nil, &remenv.Failed{Sentence: fmt.Sprintf("The space's npm tools on %s need bento's server %d there.", h.Name, remenvapi.NpmToolsSince)}
	}
	if slices.ContainsFunc(names, tools.IsGo) && rev < remenvapi.GoToolsSince {
		return "", nil, &remenv.Failed{Sentence: fmt.Sprintf("The space's Go tools on %s need bento's server %d there.", h.Name, remenvapi.GoToolsSince)}
	}
	scripts := remEnvNpmScripts(h.Name, sp, settings, lock, names, canAsk)
	if len(scripts.ask) > 0 {
		return "", nil, remEnvScriptAsk{items: scripts.ask}
	}
	for _, line := range scripts.said {
		say(line)
	}
	names = scripts.names
	if len(names) == 0 {
		return "", nil, nil
	}
	say(core.RemEnvToolsHead(h.Name, installWords(lock, names)))
	for _, n := range names {
		if t, ok := tools.ToolOf(n, lock[n]); ok && t.Checked != "" {
			say("  " + t.Title + ": " + t.Checked)
		}
	}
	install := func() error {
		return api.InstallTools(ctx, remenv.ToolsInstall{Docker: docker, Image: image, Lock: string(b), Names: names, Frozen: frozen, Scripts: scripts.allowed}, func(p remenv.Progress) {
			if in := remEnvInstalls(names, p.Text); len(in) > 0 {
				runOf(api).says(stepTools, core.RemEnvToolsFirstUse(h.Name, useWords(lock, in)))
			}
			for _, line := range remEnvToolsProgress(h.Name, lock, names, p.Text) {
				say(line)
			}
		})
	}
	err = install()
	var send *remenv.ToolsToSend
	if errors.As(err, &send) {
		var asked []string
		for _, n := range send.Names {
			if _, ok := lock[n]; ok {
				asked = append(asked, n)
			}
		}
		if err = a.sendSignedInTools(ctx, api, h, sp, settings, lock, asked, screen); err == nil {
			err = install()
		}
	}
	if err != nil {
		stop, log := remEnvToolsFailed(h.Name, lock, names, err)
		if len(log) > 0 {
			say(core.RemEnvToolsLog(h.Name))
			for _, l := range log {
				say("    " + l)
			}
		}
		return "", nil, stop
	}
	return string(b), names, nil
}

type remEnvToolsStop struct{ sentence string }

func (e remEnvToolsStop) Error() string { return e.sentence }

func remEnvToolsFailed(remEnv string, lock tools.Lock, names []string, err error) (remEnvToolsStop, []string) {
	head, rest, _ := strings.Cut(err.Error(), "\n")
	var log []string
	for _, l := range strings.Split(rest, "\n") {
		if strings.TrimSpace(l) != "" {
			log = append(log, remenv.Line(l, 1024))
		}
	}
	why := head
	if first := head[:min(1, len(head))]; first != "" && first == strings.ToUpper(first) && first != strings.ToLower(first) {
		return remEnvToolsStop{"The space's tools didn't install on " + remEnv + ". " + remenv.Line(head, remenv.MaxDetail)}, log
	}
	after, ok := strings.CutPrefix(head, "installing ")
	if !ok {
		return remEnvToolsStop{"The space's tools didn't install on " + remEnv + ": " + remenv.Line(head, remenv.MaxDetail)}, log
	}
	if _, said, ok := strings.Cut(after, ": "); ok {
		why = said
	}
	tool := ""
	if spec, ok := strings.CutPrefix(why, "Failed to install "); ok {
		if spec, reason, ok := strings.Cut(spec, ": "); ok {
			if n := failedToolName(lock, names, spec); n != "" {
				tool = installWords(lock, []string{n})
			}
			why, _, _ = strings.Cut(reason, ": ")
			if i := strings.LastIndex(why, " for "); i > 0 && strings.Contains(why[i:], "@") {
				why = why[:i]
			}
		}
	}
	by := "mise"
	if rest, ok := strings.CutPrefix(why, "docker: "); ok {
		by, why = "docker", rest
	}
	if rest, ok := strings.CutPrefix(why, "go: building "); ok {
		by, why = "go", rest
		if cmd, reason, ok := strings.Cut(rest, ": "); ok {
			why = reason
			for _, n := range names {
				if tools.IsGo(n) && tools.GoCommand(n) == cmd {
					tool = installWords(lock, []string{n})
				}
			}
		}
	}
	return remEnvToolsStop{core.RemEnvToolsFailed(remEnv, tool, by, remenv.Line(why, remenv.MaxDetail))}, log
}

func failedToolName(lock tools.Lock, names []string, spec string) string {
	at := strings.LastIndex(spec, "@")
	if at <= 0 {
		return ""
	}
	key := strings.TrimPrefix(spec[:at], "core:")
	for _, n := range names {
		t, ok := tools.ToolOf(n, lock[n])
		if n == key || (ok && (t.MiseKey == key || t.Name == key)) {
			return n
		}
	}
	return ""
}

func (a *App) sendSignedInTools(ctx context.Context, api remenv.API, h core.RemEnv, sp core.Space, settings core.SandboxSettings, lock tools.Lock, names []string, screen io.Writer) error {
	p := tools.LinuxPlatform(h.Facts.Arch)
	s := &sandboxStart{sp: sp, sb: sp.Sandbox, settings: settings}
	env, err := a.signInEnv(ctx, s, lock, names)
	if err != nil {
		return err
	}
	for _, n := range names {
		e := lock[n]
		if e.Own == nil || e.Own.SignIn == "" {
			continue
		}
		f, ok := e.Files[p]
		sum, okSum := strings.CutPrefix(f.Checksum, "sha256:")
		if !ok || !okSum {
			return fmt.Errorf("%s has no file of %s with a SHA-256 to fetch here and send", n, p)
		}
		token := ""
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, tools.SignInEnv(n)+"="); ok {
				token = v
			}
		}
		fmt.Fprintf(screen, "Fetching %s %s on this Mac with its sign-in, to send it to %s checked…\r\n", n, e.Version, h.Name)
		path, size, err := tools.FetchSigned(ctx, a.Files, nil, filepath.Join(a.sandboxCache(), "tools-sent"), f.URL, sum, *e.Own, token)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		file, err := a.Files.Open(path)
		if err != nil {
			return err
		}
		err = api.PutToolFile(ctx, n, e.Version, sum, file, size)
		file.Close()
		if err != nil {
			return fmt.Errorf("sending %s to %s: %w", n, h.Name, err)
		}
	}
	return nil
}

func remEnvToolsProgress(remEnv string, lock tools.Lock, names []string, text string) []string {
	switch {
	case strings.HasPrefix(text, "installing "):
		if in := remEnvInstalls(names, text); len(in) > 0 {
			return core.RemEnvToolsInstalling(remEnv, useWords(lock, in))
		}
	case strings.HasPrefix(text, "installed "):
		if in := namedIn(names, strings.TrimPrefix(text, "installed ")); len(in) > 0 {
			return []string{core.RemEnvToolsInstalled(installWords(lock, in))}
		}
	case text == "every tool is there":
		return []string{core.RemEnvToolsThere}
	}
	return []string{"  " + remenv.Line(text, remenv.MaxDetail)}
}

func remEnvInstalls(names []string, text string) []string {
	list, ok := strings.CutPrefix(text, "installing ")
	if !ok {
		return nil
	}
	return namedIn(names, list)
}

func namedIn(names []string, list string) []string {
	var in []string
	for _, n := range strings.Split(list, ", ") {
		if slices.Contains(names, n) {
			in = append(in, n)
		}
	}
	return in
}
