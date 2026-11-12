package fileicons

import (
	"path"
	"strings"
)

//go:generate go run ./gen

type Icon struct {
	Rune   rune
	Colour uint32
}

func For(p string) (icon Icon, known bool) {
	name := strings.ToLower(path.Base(p))
	if ic, ok := byName[name]; ok {
		return ic, true
	}
	if lang, ok := languageOfName[name]; ok {
		if ic, ok := byLanguage[lang]; ok {
			return ic, true
		}
	}
	for i := 0; i < len(name); i++ {
		if name[i] != '.' {
			continue
		}
		ext := name[i+1:]
		if ic, ok := byExtension[ext]; ok {
			return ic, true
		}
		if lang, ok := languageOfExtension[ext]; ok {
			if ic, ok := byLanguage[lang]; ok {
				return ic, true
			}
		}
	}
	return defaultIcon, false
}

var languageOfExtension = map[string]string{
	"go": "go", "ts": "typescript", "mts": "typescript", "cts": "typescript", "tsx": "typescriptreact",
	"js": "javascript", "mjs": "javascript", "cjs": "javascript", "jsx": "javascriptreact",
	"json": "json", "jsonc": "jsonc", "jsonl": "jsonl", "md": "markdown", "markdown": "markdown", "mdx": "markdown",
	"yml": "yaml", "yaml": "yaml", "py": "python", "pyi": "python", "rb": "ruby", "rake": "ruby", "gemspec": "ruby",
	"rs": "rust", "java": "java", "c": "c", "cc": "cpp", "cpp": "cpp", "cxx": "cpp", "ino": "cpp",
	"cs": "csharp", "csx": "csharp", "css": "css", "scss": "scss", "less": "less", "html": "html", "htm": "html",
	"xhtml": "html", "xml": "xml", "xsd": "xml", "xsl": "xml", "plist": "xml", "sql": "sql",
	"sh": "shellscript", "bash": "shellscript", "zsh": "shellscript", "fish": "shellscript", "ksh": "shellscript",
	"ps1": "powershell", "psm1": "powershell", "bat": "bat", "cmd": "bat", "php": "php", "phtml": "php",
	"pl": "perl", "pm": "perl", "lua": "lua", "swift": "swift", "dart": "dart", "clj": "clojure", "cljs": "clojure",
	"cljc": "clojure", "coffee": "coffeescript", "jl": "julia", "tex": "latex", "ltx": "latex", "sty": "latex",
	"bib": "latex", "hcl": "terraform", "groovy": "groovy", "properties": "properties", "env": "dotenv",
	"fs": "fsharp", "fsx": "fsharp", "fsi": "fsharp", "m": "objective-c", "mm": "objective-cpp", "mk": "makefile",
	"hbs": "handlebars", "handlebars": "handlebars", "pug": "jade", "cshtml": "razor", "razor": "razor",
	"pcss": "postcss", "postcss": "postcss", "hx": "haxe", "rst": "markdown", "erl": "elixir", "cu": "cuda-cpp",
	"prompt.md": "prompt", "instructions.md": "instructions", "zshrc": "shellscript", "bashrc": "shellscript",
}

var languageOfName = map[string]string{
	"dockerfile": "dockerfile", "containerfile": "dockerfile",
	"makefile": "makefile", "gnumakefile": "makefile",
	"docker-compose.yml": "dockercompose", "docker-compose.yaml": "dockercompose",
	"compose.yml": "dockercompose", "compose.yaml": "dockercompose",
	".gitignore": "ignore", ".dockerignore": "ignore", ".ignore": "ignore",
	".env": "dotenv", ".envrc": "dotenv",
	"go.mod": "go", "go.sum": "go", "go.work": "go",
	"taskfile.yml": "yaml", "taskfile.yaml": "yaml",
	"commit_editmsg": "git-commit", "gemfile": "ruby", "rakefile": "ruby",
	"jenkinsfile": "groovy", "cmakelists.txt": "makefile",
	".bashrc": "shellscript", ".zshrc": "shellscript", ".profile": "shellscript",
}

func KnownCount() int {
	return len(byName) + len(byExtension) + len(languageOfExtension) + len(languageOfName)
}
