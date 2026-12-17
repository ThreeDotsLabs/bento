package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const header = `Third-party software in bento

bento is free software under the GNU General Public License, version 3
only: COPYRIGHT and LICENSE in its source,
https://github.com/ThreeDotsLabs/bento. It is built with the software,
fonts and artwork below, each under its own licence, whose text
follows its name.
`

const rule = "========================================================================"

func writeNotices(ctx context.Context, w io.Writer, root string, mods modules, srcs []source) error {
	list, err := mods.list(ctx, root)
	if err != nil {
		return err
	}
	goroot, goversion, err := mods.goroot(ctx, root)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString(header)

	files, found, err := legalFiles(goroot)
	if err != nil {
		return fmt.Errorf("Go: %w", err)
	}
	entry(&b, "Go "+strings.TrimPrefix(goversion, "go"), "Its standard library and runtime. "+strings.Join(found, ", ")+".", files)

	for _, m := range list {
		files, found, err := legalFiles(m.Dir)
		if err != nil {
			return fmt.Errorf("module %s: %w", m.Path, err)
		}
		about := strings.Join(found, ", ") + "."
		if m.Replace != "" {
			about = "bento's copy with changes, " + filepath.Clean(m.Replace) + ". " + about
		}
		entry(&b, m.Path+" "+m.Version, about, files)
	}

	for _, s := range srcs {
		files, err := sourceFiles(root, s.files)
		if err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		entry(&b, s.name, s.about, files)
	}
	_, err = io.WriteString(w, b.String())
	return err
}

func entry(b *strings.Builder, name, about string, files []legalFile) {
	entryUnder(b, rule, name, about, files)
}

func entryUnder(b *strings.Builder, rule, name, about string, files []legalFile) {
	fmt.Fprintf(b, "\n%s\n%s\n%s\n", rule, name, about)
	for _, f := range files {
		fmt.Fprintf(b, "\n--- %s ---\n\n%s\n", f.name, strings.TrimRight(f.text, "\n"))
	}
}

func sourceFiles(root string, patterns []string) ([]legalFile, error) {
	var files []legalFile
	for _, p := range patterns {
		paths, err := filepath.Glob(filepath.Join(root, p))
		if err != nil {
			return nil, err
		}
		if len(paths) == 0 {
			return nil, fmt.Errorf("%s: not in the tree", p)
		}
		for _, path := range paths {
			raw, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil, err
			}
			files = append(files, legalFile{filepath.ToSlash(rel), string(raw)})
		}
	}
	return files, nil
}
