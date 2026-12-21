package app

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type classFileReader interface {
	ClassFileContents(ctx context.Context, uri string) (string, error)
}

func (a *App) classFilesDir() string { return filepath.Join(a.LSPDir, "lsp", "library-sources") }

func (a *App) inClassFiles(path string) bool {
	if a.LSPDir == "" || !filepath.IsAbs(path) {
		return false
	}
	path = filepath.Clean(path)
	if strings.HasPrefix(path, a.classFilesDir()+string(filepath.Separator)) {
		return true
	}
	real := a.realLSPDir()
	return real != "" && strings.HasPrefix(path, filepath.Join(real, "lsp", "library-sources")+string(filepath.Separator))
}

func (a *App) realLSPDir() string {
	c := &a.lang.classesReal
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.of == a.LSPDir {
		return c.dir
	}
	real, err := a.Files.EvalSymlinks(a.LSPDir)
	if err != nil {
		return ""
	}
	c.of, c.dir = a.LSPDir, real
	return real
}

func classFiles(ctx context.Context, fsys files.FS, dir string, c classFileReader, locs []lsp.Location) ([]lsp.Location, error) {
	return classFilesOf(ctx, fsys, dir, c, locs, "")
}

func classFilesOf(ctx context.Context, fsys files.FS, dir string, c classFileReader, locs []lsp.Location, member string) ([]lsp.Location, error) {
	var out []lsp.Location
	var firstErr error
	written := map[string]string{}
	for _, l := range locs {
		write := writeClassFile
		switch {
		case strings.HasPrefix(l.URI, "jdt:"):
		case strings.HasPrefix(l.URI, "jar:"):
			write = func(_ context.Context, fsys files.FS, dir string, _ classFileReader, uri string) (string, error) {
				return writeJarFile(fsys, dir, uri)
			}
		default:
			out = append(out, l)
			continue
		}
		path, ok := written[l.URI]
		if !ok {
			var err error
			path, err = write(ctx, fsys, dir, c, l.URI)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			written[l.URI] = path
			classURIs.Store(path, l.URI)
		}
		l.URI = lsp.URI(path)
		if l.Range == (lsp.Range{}) {
			l.Range = declarationOf(fsys, path, member)
		}
		out = append(out, l)
	}
	return out, firstErr
}

func declarationOf(fsys files.FS, path, member string) lsp.Range {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return lsp.Range{}
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if member != "" && member != name {
		if r, ok := memberOf(string(b), member); ok {
			return r
		}
	}
	re := regexp.MustCompile(`\b(?:class|interface|enum|record|object)\s+(` + regexp.QuoteMeta(name) + `)\b`)
	for i, line := range strings.Split(string(b), "\n") {
		if m := re.FindStringSubmatchIndex(line); m != nil {
			start, end := lsp.ToUTF16(line, len([]rune(line[:m[2]]))), lsp.ToUTF16(line, len([]rune(line[:m[3]])))
			return lsp.Range{Start: lsp.Position{Line: i, Character: start}, End: lsp.Position{Line: i, Character: end}}
		}
	}
	return lsp.Range{}
}

func memberOf(text, member string) (lsp.Range, bool) {
	q := regexp.QuoteMeta(member)
	decl := regexp.MustCompile(`^\s*(?:@\w+\s+)*(?:(?:public|protected|private|static|abstract|default|final|native|synchronized|transient|volatile|override|suspend|inline|open)\s+)*(?:fun\s+|va[lr]\s+|<[^>]*>\s*)?(?:[\w.$\[\]<>?,]+\s+)*(` + q + `)\s*(?:\(|=|;|:)`)
	for i, line := range strings.Split(text, "\n") {
		m := decl.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		head := strings.Fields(line[:m[2]])
		if len(head) == 0 || slices.Contains([]string{"return", "new", "throw", "if", "while", "for", "switch", "case", "else", "assert"}, head[0]) || strings.HasSuffix(strings.TrimSpace(line[:m[2]]), ".") {
			continue
		}
		start, end := lsp.ToUTF16(line, len([]rune(line[:m[2]]))), lsp.ToUTF16(line, len([]rune(line[:m[3]])))
		return lsp.Range{Start: lsp.Position{Line: i, Character: start}, End: lsp.Position{Line: i, Character: end}}, true
	}
	return lsp.Range{}, false
}

func writeClassFile(ctx context.Context, fsys files.FS, dir string, c classFileReader, uri string) (string, error) {
	rel, err := classFilePath(uri)
	if err != nil {
		return "", err
	}
	text, err := c.ClassFileContents(ctx, uri)
	if err != nil {
		return "", fmt.Errorf("reading the class %s: %w", rel, err)
	}
	if text == "" {
		return "", fmt.Errorf("the language server has no text of the class %s", rel)
	}
	return writeReadOnly(fsys, dir, rel, text)
}

const maxJarFile = 8 << 20

func writeJarFile(fsys files.FS, dir, uri string) (string, error) {
	archive, entry, ok := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(uri, "jar:"), "file:"), "!/")
	if !ok || !strings.HasPrefix(archive, "//") {
		return "", fmt.Errorf("not a file in an archive: %s", uri)
	}
	u, err := url.Parse("file:" + archive)
	if err != nil {
		return "", fmt.Errorf("not a file in an archive: %s", uri)
	}
	archive = filepath.FromSlash(u.Path)
	name := filepath.Base(archive)
	if strings.HasSuffix(entry, ".class") {
		class, _, _ := strings.Cut(strings.TrimSuffix(path.Base(entry), ".class"), "$")
		return "", fmt.Errorf("%s is compiled into %s, which has no sources", class, name)
	}
	parts := append([]string{name}, strings.Split(entry, "/")...)
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.Contains(p, `\`) {
			return "", fmt.Errorf("not a file in an archive: %s", uri)
		}
	}
	f, err := fsys.Open(archive)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", name, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", name, err)
	}
	z, err := zip.NewReader(f, info.Size())
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", name, err)
	}
	e, err := z.Open(entry)
	if err != nil {
		return "", fmt.Errorf("reading %s in %s: %w", entry, name, err)
	}
	defer e.Close()
	text, err := io.ReadAll(io.LimitReader(e, maxJarFile+1))
	if err != nil {
		return "", fmt.Errorf("reading %s in %s: %w", entry, name, err)
	}
	if len(text) > maxJarFile {
		return "", fmt.Errorf("%s in %s is over %d MB", entry, name, maxJarFile>>20)
	}
	return writeReadOnly(fsys, dir, filepath.Join(parts...), string(text))
}

func writeReadOnly(fsys files.FS, dir, rel, text string) (string, error) {
	path := filepath.Join(dir, rel)
	if old, err := fsys.ReadFile(path); err == nil && bytes.Equal(old, []byte(text)) {
		return path, nil
	}
	if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("writing the class %s: %w", rel, err)
	}
	tmp := path + ".new"
	if err := fsys.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("writing the class %s: %w", rel, err)
	}
	if err := fsys.WriteFile(tmp, []byte(text), 0o444); err != nil {
		return "", fmt.Errorf("writing the class %s: %w", rel, err)
	}
	if err := fsys.Rename(tmp, path); err != nil {
		return "", fmt.Errorf("writing the class %s: %w", rel, err)
	}
	return path, nil
}

func classFilePath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "jdt" || u.Host != "contents" {
		return "", fmt.Errorf("not a class's URI: %s", uri)
	}
	var segs []string
	for _, s := range strings.Split(u.Path, "/") {
		if s != "" {
			segs = append(segs, s)
		}
	}
	if len(segs) < 2 {
		return "", fmt.Errorf("not a class's URI: %s", uri)
	}
	jar, class := segs[0], segs[len(segs)-1]
	class, _, _ = strings.Cut(strings.TrimSuffix(strings.TrimSuffix(class, ".class"), ".java"), "$")
	if class == "" {
		return "", fmt.Errorf("not a class's URI: %s", uri)
	}
	parts := []string{jar}
	for _, pkg := range segs[1 : len(segs)-1] {
		parts = append(parts, strings.Split(pkg, ".")...)
	}
	parts = append(parts, class+".java")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, `/\`) {
			return "", fmt.Errorf("not a class's URI: %s", uri)
		}
	}
	return filepath.Join(parts...), nil
}
