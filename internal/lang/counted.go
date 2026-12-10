package lang

import (
	"path/filepath"
	"strings"
)

func CountedAs(p string) string {
	switch l := ForPath(p); l.ID {
	case Plain.ID:
	case "typescriptreact":
		return "TypeScript"
	case "javascriptreact":
		return "JavaScript"
	default:
		return l.Name
	}
	base := filepath.Base(p)
	if name, ok := countedByName[base]; ok {
		return name
	}
	return countedByEnding[strings.ToLower(filepath.Ext(base))]
}

var countedByName = map[string]string{
	"Gemfile": "Ruby", "Rakefile": "Ruby", "Podfile": "Ruby", "Vagrantfile": "Ruby",
	"CMakeLists.txt": "CMake", "Jenkinsfile": "Groovy",
	"BUILD": "Starlark", "BUILD.bazel": "Starlark", "WORKSPACE": "Starlark",
}

var countedByEnding = map[string]string{
	".rb": "Ruby", ".rake": "Ruby", ".gemspec": "Ruby", ".erb": "HTML+ERB",
	".lua": "Lua", ".proto": "Protocol Buffer", ".graphql": "GraphQL", ".gql": "GraphQL",
	".tf": "HCL", ".tfvars": "HCL", ".hcl": "HCL", ".nix": "Nix", ".bzl": "Starlark",
	".vue": "Vue", ".svelte": "Svelte", ".astro": "Astro", ".mdx": "MDX",
	".less": "Less", ".sass": "Sass", ".styl": "Stylus",
	".hbs": "Handlebars", ".ejs": "EJS", ".pug": "Pug", ".twig": "Twig",
	".rst": "reStructuredText", ".tex": "TeX",
	".ex": "Elixir", ".exs": "Elixir", ".erl": "Erlang", ".hrl": "Erlang",
	".scala": "Scala", ".dart": "Dart", ".r": "R", ".jl": "Julia",
	".hs": "Haskell", ".ml": "OCaml", ".mli": "OCaml", ".fs": "F#", ".fsx": "F#",
	".clj": "Clojure", ".cljs": "Clojure", ".cljc": "Clojure", ".elm": "Elm",
	".groovy": "Groovy", ".gradle": "Gradle", ".zig": "Zig", ".nim": "Nim", ".cr": "Crystal",
	".pl": "Perl", ".pm": "Perl", ".ps1": "PowerShell", ".psm1": "PowerShell",
	".bat": "Batchfile", ".cmd": "Batchfile", ".cmake": "CMake", ".sol": "Solidity",
	".vim": "Vim Script", ".el": "Emacs Lisp", ".rkt": "Racket", ".scm": "Scheme",
	".lisp": "Common Lisp", ".f90": "Fortran", ".asm": "Assembly", ".mm": "Objective-C++",
	".prisma": "Prisma", ".json5": "JSON5",
}
