package app

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lsp"
)

func libraryOf(uri string) string {
	switch {
	case strings.HasPrefix(uri, "jdt:"):
		u, err := url.Parse(uri)
		if err != nil {
			return ""
		}
		first, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
		return first
	case strings.HasPrefix(uri, "jar:"):
		archive, _, ok := strings.Cut(uri, "!/")
		if !ok {
			return ""
		}
		return path.Base(archive)
	}
	return libraryOfPath(lsp.Path(uri))
}

var (
	goModule   = regexp.MustCompile(`/pkg/mod/(.+?@[^/]+)/`)
	goRoot     = regexp.MustCompile(`/go/src/`)
	nodeModule = regexp.MustCompile(`/node_modules/((?:@[^/]+/)?[^/]+)/`)
	pyPackage  = regexp.MustCompile(`/(?:site|dist)-packages/([^/]+)/`)
	rustCrate  = regexp.MustCompile(`/\.cargo/registry/src/[^/]+/([^/]+)/`)
	rustStd    = regexp.MustCompile(`/rustlib/src/rust/library/([^/]+)/`)
)

func libraryOfPath(p string) string {
	if p == "" {
		return ""
	}
	if m := goModule.FindStringSubmatch(p); m != nil {
		return m[1]
	}
	if m := nodeModule.FindStringSubmatch(p); m != nil {
		return m[1]
	}
	if m := pyPackage.FindStringSubmatch(p); m != nil {
		return m[1]
	}
	if m := rustCrate.FindStringSubmatch(p); m != nil {
		return m[1]
	}
	if m := rustStd.FindStringSubmatch(p); m != nil {
		return "Rust's " + m[1]
	}
	if goRoot.MatchString(p) && strings.HasSuffix(p, ".go") {
		return "Go's standard library"
	}
	return ""
}
