package tools

import "strings"

type LangPick struct {
	Server                 string
	Language               string
	Tool, Backend, Version string
	Min                    string
	Needs                  []string
	Greyed                 string
}

var LangPicks = []LangPick{
	{Server: "gopls", Language: "Go", Tool: "go:golang.org/x/tools/gopls", Version: "0.23.0", Min: "0.19.0", Needs: []string{"go"}},
	{Server: "ty", Language: "Python", Tool: "ty", Backend: "aqua:astral-sh/ty", Version: "0.0.112"},
	{Server: "rust-analyzer", Language: "Rust", Tool: "rust-analyzer", Backend: "aqua:rust-lang/rust-analyzer", Version: "2026-09-21"},
	{Server: "vtsls", Language: "TypeScript and JavaScript", Tool: "npm:@vtsls/language-server", Backend: "npm:@vtsls/language-server", Version: "0.3.0", Needs: []string{"node"}},
	{Server: "bash-language-server", Language: "Shell", Tool: "npm:bash-language-server", Backend: "npm:bash-language-server", Version: "5.8.1", Needs: []string{"node"}},
	{Server: "sqls", Language: "SQL", Tool: "go:github.com/sqls-server/sqls", Version: "0.2.48", Needs: []string{"go"}},
	{Server: "clangd", Language: "C and C++", Tool: "clangd", Version: "23.1.0",
		Greyed: "clangd isn't in mise's registry: Add Your Own Tool… freezes its GitHub release (github:clangd/clangd)"},
	{Server: "phpactor", Language: "PHP", Tool: "phpactor", Version: "2026.11.22.0",
		Greyed: "phpactor runs on PHP, which only plugin scripts install: bento can't freeze PHP yet"},
	{Server: "jdtls", Language: "Java", Tool: "jdtls", Version: "1.63.0", Needs: []string{"java"},
		Greyed: "jdtls comes from download.eclipse.org, which publishes no checksum bento can freeze yet"},
	{Server: "kotlin-lsp", Language: "Kotlin", Tool: "kotlin-lsp", Version: "271.2085.0", Needs: []string{"java"},
		Greyed: "Kotlin LSP comes from JetBrains' downloads, which bento can't freeze yet"},
	{Server: "csharp-ls", Language: "C#", Tool: "csharp-ls", Version: "0.29.0",
		Greyed: "csharp-ls installs as a .NET tool, and bento's catalogue has no .NET SDK it can freeze yet"},
	{Server: "sourcekit-lsp", Language: "Swift", Tool: "sourcekit-lsp",
		Greyed: "sourcekit-lsp comes with Swift, and bento's catalogue has no Swift it can freeze yet"},
}

func LangPickFor(server string) (LangPick, bool) {
	for _, p := range LangPicks {
		if p.Server == server {
			return p, true
		}
	}
	return LangPick{}, false
}

type GoCommandPick struct {
	Name, Package, About string
}

var GoCommands = []GoCommandPick{
	{Name: "gopls", Package: "golang.org/x/tools/gopls", About: "Go's language server"},
	{Name: "goimports", Package: "golang.org/x/tools/cmd/goimports", About: "gofmt that adds and removes imports"},
	{Name: "staticcheck", Package: "honnef.co/go/tools/cmd/staticcheck", About: "Go's linter of bugs and simplifications"},
	{Name: "govulncheck", Package: "golang.org/x/vuln/cmd/govulncheck", About: "known vulnerabilities your Go code reaches"},
	{Name: "dlv", Package: "github.com/go-delve/delve/cmd/dlv", About: "Delve, Go's debugger"},
	{Name: "sqls", Package: "github.com/sqls-server/sqls", About: "SQL's language server"},
}

func DebianUpstream(v string) string {
	if _, after, ok := strings.Cut(v, ":"); ok {
		v = after
	}
	if i := strings.IndexAny(v, "+-~"); i >= 0 {
		v = v[:i]
	}
	return v
}
