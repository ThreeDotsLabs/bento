package remenvserver

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/shellinteg"
)

const containerShellDir = "/tmp/bento-shell"

func writeShellIntegration(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return shellinteg.Install(osFiles, dir)
}

func shellLaunch(sh, dir, image string, env []string) (argv, out []string) {
	vars := map[string]string{}
	var order []string
	set := func(k, v string) {
		if _, ok := vars[k]; !ok {
			order = append(order, k)
		}
		vars[k] = v
	}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		set(k, v)
	}
	p := filepath.Dir(agentClaudePath)
	if vars["PATH"] != "" {
		p += ":" + vars["PATH"]
	}
	if typed := shellinteg.Typed(dir); isDir(typed) {
		p = typed + ":" + p
		set("BENTO_TYPED_AGENT", AgentInitPath)
		set("BENTO_TYPED_DIR", typed)
	}
	set("PATH", p)
	if first, _, ok := strings.Cut(p, ":"+image); ok && image != "" {
		set("BENTO_PATH_FIRST", first)
	}
	argv = []string{sh, "-l"}
	if st, ok := shellinteg.ForLogin(dir, sh, func(k string) string { return vars[k] }); ok {
		argv = append([]string{sh}, st.Args...)
		for _, kv := range st.Env {
			k, v, _ := strings.Cut(kv, "=")
			set(k, v)
		}
	}
	for _, k := range order {
		out = append(out, k+"="+vars[k])
	}
	return argv, out
}

func insideDir(dir, p string) bool {
	if !filepath.IsAbs(p) {
		return false
	}
	p = filepath.Clean(p)
	return p == dir || strings.HasPrefix(p, dir+string(filepath.Separator))
}

func containerShell() string {
	for _, s := range []string{"/bin/bash", "/bin/zsh", "/bin/sh"} {
		if _, err := os.Stat(s); err == nil {
			return s
		}
	}
	return "/bin/sh"
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func shellInit(env []string) error {
	sh := containerShell()
	dir := containerShellDir
	if writeShellIntegration(dir) != nil {
		dir = ""
	}
	env = append(env, agent.TypedShellParent+"="+strconv.Itoa(os.Getpid()))
	argv := []string{sh, "-l"}
	if dir != "" {
		argv, env = shellLaunch(sh, dir, os.Getenv("PATH"), env)
	}
	return runChild(sh, argv, env)
}
