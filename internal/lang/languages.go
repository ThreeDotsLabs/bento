package lang

import (
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/bashls"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/clangd"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/csharpls"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/gopls"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/jdtls"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/kotlinlsp"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/phpactor"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/rustanalyzer"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/sourcekitlsp"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/sqls"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/ty"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/vtsls"
)

var (
	cBlock       = [2]string{"/*", "*/"}
	htmlBlock    = [2]string{"<!--", "-->"}
	goServer     = gopls.New()
	tsServer     = vtsls.New()
	rustServer   = rustanalyzer.New()
	pyServer     = ty.New()
	cServer      = clangd.New()
	javaServer   = jdtls.New()
	kotlinServer = kotlinlsp.New()
	csServer     = csharpls.New()
	phpServer    = phpactor.New()
	swiftServer  = sourcekitlsp.New()
	shServer     = bashls.New()
	sqlServer    = sqls.New()
)

var Plain = Language{ID: "plaintext", Name: "Plain Text"}

var languages = []Language{
	{ID: "go", Name: "Go", Extensions: []string{".go"}, LineComment: "//", BlockComment: cBlock, Server: goServer},
	{ID: "go.mod", Name: "Go Module", Filenames: []string{"go.mod"}, LineComment: "//", Server: goServer},
	{ID: "go.work", Name: "Go Workspace", Filenames: []string{"go.work"}, LineComment: "//", Server: goServer},
	{ID: "go.sum", Name: "Go Checksums", Filenames: []string{"go.sum", "go.work.sum"}},

	{ID: "typescript", Name: "TypeScript", Extensions: []string{".ts", ".mts", ".cts"}, LineComment: "//", BlockComment: cBlock, Server: tsServer, Group: "TypeScript and JavaScript"},
	{ID: "typescriptreact", Name: "TSX", Extensions: []string{".tsx"}, LineComment: "//", BlockComment: cBlock, Server: tsServer},
	{ID: "javascript", Name: "JavaScript", Extensions: []string{".js", ".mjs", ".cjs"}, LineComment: "//", BlockComment: cBlock, Server: tsServer},
	{ID: "javascriptreact", Name: "JSX", Extensions: []string{".jsx"}, LineComment: "//", BlockComment: cBlock, Server: tsServer},
	{ID: "rust", Name: "Rust", Extensions: []string{".rs"}, LineComment: "//", BlockComment: cBlock, Server: rustServer},
	{ID: "python", Name: "Python", Extensions: []string{".py", ".pyi"}, LineComment: "#", Server: pyServer},
	{ID: "c", Name: "C", Extensions: []string{".c", ".h"}, LineComment: "//", BlockComment: cBlock, Server: cServer, Group: "C and C++"},
	{ID: "cpp", Name: "C++", Extensions: []string{".cpp", ".cc", ".cxx", ".c++", ".hpp", ".hh", ".hxx", ".h++", ".ipp", ".tpp", ".inl"}, LineComment: "//", BlockComment: cBlock, Server: cServer},
	{ID: "java", Name: "Java", Extensions: []string{".java"}, LineComment: "//", BlockComment: cBlock, Server: javaServer},
	{ID: "kotlin", Name: "Kotlin", Extensions: []string{".kt", ".kts"}, LineComment: "//", BlockComment: cBlock, Server: kotlinServer},
	{ID: "csharp", Name: "C#", Extensions: []string{".cs", ".csx"}, LineComment: "//", BlockComment: cBlock, Server: csServer},
	{ID: "php", Name: "PHP", Extensions: []string{".php", ".phtml"}, LineComment: "//", BlockComment: cBlock, Server: phpServer},
	{ID: "swift", Name: "Swift", Extensions: []string{".swift"}, Filenames: []string{"Package.swift"}, LineComment: "//", BlockComment: cBlock, Server: swiftServer},
	{ID: "shellscript", Name: "Shell", Extensions: []string{".sh", ".bash", ".zsh"},
		Filenames: []string{".bashrc", ".bash_profile", ".zshrc", ".zprofile", ".zshenv", ".profile", ".envrc"}, LineComment: "#", Server: shServer},
	{ID: "sql", Name: "SQL", Extensions: []string{".sql"}, LineComment: "--", BlockComment: cBlock, Server: sqlServer, ServerOff: true,
		ServerOffWhy: "Follows aliases inside a file. Table and column names need a live database, which bento doesn't connect to."},

	{ID: "markdown", Name: "Markdown", Extensions: []string{".md", ".markdown", ".mdx"}, BlockComment: htmlBlock},
	{ID: "json", Name: "JSON", Extensions: []string{".json"}},
	{ID: "jsonc", Name: "JSON with Comments", Extensions: []string{".jsonc"},
		Filenames: []string{"tsconfig.json", "jsconfig.json", ".eslintrc.json", "devcontainer.json"}, LineComment: "//", BlockComment: cBlock},
	{ID: "yaml", Name: "YAML", Extensions: []string{".yaml", ".yml"}, LineComment: "#"},
	{ID: "toml", Name: "TOML", Extensions: []string{".toml"}, Filenames: []string{"Cargo.lock"}, LineComment: "#"},
	{ID: "makefile", Name: "Makefile", Extensions: []string{".mk"}, Filenames: []string{"Makefile", "makefile", "GNUmakefile"}, LineComment: "#"},
	{ID: "dockerfile", Name: "Dockerfile", Extensions: []string{".dockerfile"},
		Filenames: []string{"Dockerfile", "Containerfile", "Dockerfile.*", "*.Dockerfile"}, LineComment: "#"},
	{ID: "html", Name: "HTML", Extensions: []string{".html", ".htm"}, BlockComment: htmlBlock},
	{ID: "css", Name: "CSS", Extensions: []string{".css"}, BlockComment: cBlock},
	{ID: "scss", Name: "SCSS", Extensions: []string{".scss"}, LineComment: "//", BlockComment: cBlock},
	Plain,
}
