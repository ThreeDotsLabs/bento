package clangd

import (
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

func (Adapter) Setup(fsys files.FS, root, file string) *server.Setup {
	dirs := langkit.Upward(root, file)
	if d, _ := langkit.FirstWith(fsys, dirs, "compile_commands.json", filepath.Join("build", "compile_commands.json"), "compile_flags.txt", ".clangd"); d != "" {
		return nil
	}
	project := ""
	for _, d := range dirs {
		if _, err := fsys.Stat(filepath.Join(d, "CMakeLists.txt")); err == nil {
			project = d
		}
	}
	if project == "" {
		return nil
	}
	return &server.Setup{Dir: project, Missing: "CMake hasn't said how these files compile (no compile_commands.json), so clangd guesses and may not find their headers",
		Name: "cmake", Command: "cmake -S . -B build -DCMAKE_EXPORT_COMPILE_COMMANDS=ON"}
}
