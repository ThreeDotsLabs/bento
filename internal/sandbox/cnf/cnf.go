package cnf

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
)

//go:embed all:files
var hook embed.FS

const (
	Dir   = "cnf"
	Index = "index.tsv"
)

const (
	Bash    = "bento-cnf.bash"
	Zsh     = "bento-cnf.zsh"
	ZDotDir = "zsh"
)

type Own struct {
	Command, Space, Source string
}

var commandName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

func IndexOf(names []catalog.Name, own []Own, inImage map[string]bool) []byte {
	lines := map[string]string{}
	for _, o := range own {
		if commandName.MatchString(o.Command) && !inImage[o.Command] {
			lines[o.Command] = fmt.Sprintf("bento: %s is a tool of the user's own in %s, from %s. Ask for it with propose_tools (bento MCP), with that source.", o.Command, o.Space, o.Source)
		}
	}
	for _, n := range names {
		if _, ok := lines[n.Command]; ok || !commandName.MatchString(n.Command) || inImage[n.Command] {
			continue
		}
		lines[n.Command] = said(n)
	}
	var b bytes.Buffer
	for _, c := range slices.Sorted(maps.Keys(lines)) {
		b.WriteString(c + "\t" + lines[c] + "\n")
	}
	return b.Bytes()
}

func said(n catalog.Name) string {
	what := n.Command
	if n.Tool != n.Command {
		what = n.Command + " (" + n.Tool + ")"
	}
	ask := "Ask for it with propose_tools (bento MCP): the user approves; you get it at a restart."
	switch n.Source {
	case catalog.FromPicks:
		return "bento: " + what + " is in bento's picks, its file checked by bento's lock. " + ask
	case catalog.FromDebian:
		return "bento: " + what + " is the Debian 13 package " + n.Tool + ", checked by Debian's signed index. " + ask
	}
	where := "bento: " + what + " is in mise's registry"
	if n.Backend != "" {
		where += " (" + n.Backend + ")"
	}
	switch n.Proof {
	case catalog.ProofSignature:
		return where + "; its author signs its files. " + ask
	case catalog.ProofChecksum:
		return where + "; its author's checksum file confirms its files. " + ask
	case catalog.ProofNone:
		return where + "; nothing of its author's vouches for its file: it is added from its release, frozen by its hash. " + ask
	}
	if n.Backend == "" {
		return where + ", only through plugin scripts bento doesn't run: it needs a source of the user's (a release or a file's address). " + ask
	}
	return where + "; search_tools (bento MCP) says who vouches for its file. " + ask
}

func Install(fsys files.FS, helper string, index []byte) error {
	dir := filepath.Join(helper, Dir)
	err := fs.WalkDir(hook, "files", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, "files"), "/")
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if d.IsDir() {
			return fsys.MkdirAll(dst, 0o755)
		}
		b, err := hook.ReadFile(p)
		if err != nil {
			return err
		}
		return writeIfChanged(fsys, dst, b)
	})
	if err != nil {
		return fmt.Errorf("writing the command-not-found hook: %w", err)
	}
	if index != nil {
		if err := writeIfChanged(fsys, filepath.Join(dir, Index), index); err != nil {
			return fmt.Errorf("writing the command-not-found index: %w", err)
		}
	}
	return nil
}

var tmpSeq atomic.Uint64

func writeIfChanged(fsys files.FS, dst string, b []byte) error {
	if have, err := fsys.ReadFile(dst); err == nil && bytes.Equal(have, b) {
		return nil
	}
	tmp := fmt.Sprintf("%s.%d.tmp", dst, tmpSeq.Add(1))
	if err := fsys.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return fsys.Rename(tmp, dst)
}

func Env(helper string, shellTab bool, was func(string) string) map[string]string {
	dir := path.Join(helper, Dir)
	if shellTab {
		return map[string]string{"BENTO_CNF_BASH": path.Join(dir, Bash), "BENTO_CNF_ZSH": path.Join(dir, Zsh), "BENTO_CNF_INDEX": path.Join(dir, Index)}
	}
	env := map[string]string{"BASH_ENV": path.Join(dir, Bash), "ZDOTDIR": path.Join(dir, ZDotDir), "BENTO_CNF_INDEX": path.Join(dir, Index)}
	if v := was("BASH_ENV"); v != "" {
		env["BENTO_BASH_ENV"] = v
	}
	if v := was("ZDOTDIR"); v != "" {
		env["BENTO_CNF_ZDOTDIR"] = v
	}
	return env
}
