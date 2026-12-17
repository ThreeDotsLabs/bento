package ty

import (
	"path/filepath"
	"regexp"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

var managers = []struct{ file, name, command string }{
	{"uv.lock", "uv sync", "uv sync"},
	{"poetry.lock", "poetry install", "POETRY_VIRTUALENVS_IN_PROJECT=true poetry install"},
	{"pdm.lock", "pdm install", "pdm install"},
	{"Pipfile", "pipenv install", "PIPENV_VENV_IN_PROJECT=1 pipenv install --dev"},
	{"requirements.txt", "pip install", "python3 -m venv .venv && .venv/bin/pip install -r requirements.txt"},
	{"pyproject.toml", "pip install", "python3 -m venv .venv && .venv/bin/pip install -e ."},
}

var asksForPackages = regexp.MustCompile(`(?m)^\s*dependencies\s*=\s*\[\s*["']`)

func (Adapter) Setup(fsys files.FS, root, file string) *server.Setup {
	if fsys.Getenv("VIRTUAL_ENV") != "" || fsys.Getenv("CONDA_PREFIX") != "" {
		return nil
	}
	dirs := langkit.Upward(root, file)
	if d, _ := langkit.FirstWith(fsys, dirs, ".venv", "ty.toml"); d != "" {
		return nil
	}
	for _, d := range dirs {
		for _, m := range managers {
			b, err := fsys.ReadFile(filepath.Join(d, m.file))
			if err != nil || m.file == "pyproject.toml" && !asksForPackages.Match(b) {
				continue
			}
			return &server.Setup{Dir: d, Missing: "The packages in " + m.file + " aren't installed here (no .venv), so ty can't see them", Name: m.name, Command: m.command}
		}
	}
	return nil
}
