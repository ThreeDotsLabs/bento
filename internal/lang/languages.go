package lang

import (
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/gopls"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/rustanalyzer"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/vtsls"
)

var (
	cBlock     = [2]string{"/*", "*/"}
	htmlBlock  = [2]string{"<!--", "-->"}
	goServer   = gopls.New()
	tsServer   = vtsls.New()
	rustServer = rustanalyzer.New()
)

var Plain = Language{ID: "plaintext", Name: "Plain Text"}

var languages = []Language{
	{ID: "go", Name: "Go", Extensions: []string{".go"}, LineComment: "//", BlockComment: cBlock, Server: goServer},
	{ID: "go.mod", Name: "Go Module", Filenames: []string{"go.mod"}, LineComment: "//", Server: goServer},
	{ID: "go.work", Name: "Go Workspace", Filenames: []string{"go.work"}, LineComment: "//", Server: goServer},
	{ID: "go.sum", Name: "Go Checksums", Filenames: []string{"go.sum", "go.work.sum"}},

	{ID: "typescript", Name: "TypeScript", Extensions: []string{".ts", ".mts", ".cts"}, LineComment: "//", BlockComment: cBlock, Server: tsServer},
	{ID: "typescriptreact", Name: "TSX", Extensions: []string{".tsx"}, LineComment: "//", BlockComment: cBlock, Server: tsServer},
	{ID: "javascript", Name: "JavaScript", Extensions: []string{".js", ".mjs", ".cjs"}, LineComment: "//", BlockComment: cBlock, Server: tsServer},
	{ID: "javascriptreact", Name: "JSX", Extensions: []string{".jsx"}, LineComment: "//", BlockComment: cBlock, Server: tsServer},
	{ID: "rust", Name: "Rust", Extensions: []string{".rs"}, LineComment: "//", BlockComment: cBlock, Server: rustServer},

	{ID: "markdown", Name: "Markdown", Extensions: []string{".md", ".markdown", ".mdx"}, BlockComment: htmlBlock},
	{ID: "json", Name: "JSON", Extensions: []string{".json"}},
	{ID: "jsonc", Name: "JSON with Comments", Extensions: []string{".jsonc"},
		Filenames: []string{"tsconfig.json", "jsconfig.json", ".eslintrc.json", "devcontainer.json"}, LineComment: "//", BlockComment: cBlock},
	{ID: "yaml", Name: "YAML", Extensions: []string{".yaml", ".yml"}, LineComment: "#"},
	{ID: "toml", Name: "TOML", Extensions: []string{".toml"}, Filenames: []string{"Cargo.lock"}, LineComment: "#"},
	{ID: "shellscript", Name: "Shell", Extensions: []string{".sh", ".bash", ".zsh"},
		Filenames: []string{".bashrc", ".bash_profile", ".zshrc", ".zprofile", ".zshenv", ".profile", ".envrc"}, LineComment: "#"},
	{ID: "makefile", Name: "Makefile", Extensions: []string{".mk"}, Filenames: []string{"Makefile", "makefile", "GNUmakefile"}, LineComment: "#"},
	{ID: "dockerfile", Name: "Dockerfile", Extensions: []string{".dockerfile"},
		Filenames: []string{"Dockerfile", "Containerfile", "Dockerfile.*", "*.Dockerfile"}, LineComment: "#"},
	{ID: "html", Name: "HTML", Extensions: []string{".html", ".htm"}, BlockComment: htmlBlock},
	{ID: "css", Name: "CSS", Extensions: []string{".css"}, BlockComment: cBlock},
	{ID: "scss", Name: "SCSS", Extensions: []string{".scss"}, LineComment: "//", BlockComment: cBlock},
	{ID: "sql", Name: "SQL", Extensions: []string{".sql"}, LineComment: "--", BlockComment: cBlock},
	{ID: "python", Name: "Python", Extensions: []string{".py", ".pyi"}, LineComment: "#"},
	Plain,
}
