package noio

import (
	_ "embed"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	forbidden atomic.Bool
	mu        sync.Mutex
	used      []string
)

func Forbid() (allow func()) {
	mu.Lock()
	used = nil
	mu.Unlock()
	forbidden.Store(true)
	return func() { forbidden.Store(false) }
}

func Check(port string) {
	if forbidden.Load() {
		mu.Lock()
		used = append(used, port+"\n"+string(debug.Stack()))
		mu.Unlock()
		panic(fmt.Sprintf("noio: %s used while real ports are forbidden", port))
	}
	if inTest.pkg == "" || inTest.all || integrationBuild {
		return
	}
	if inTest.record != "" {
		record(inTest.record, inTest.pkg, port)
		return
	}
	if inTest.ports[port] {
		return
	}
	fmt.Fprintf(os.Stderr, "noio: a unit test of %s used the real %s.\nI/O goes through a port with a stub (docs/AGENTS.md, Tests and the harness).\n%s", inTest.pkg, port, debug.Stack())
	os.Exit(2)
}

func Used() []string {
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), used...)
}

const module = "github.com/ThreeDotsLabs/bento/"

//go:embed pending.txt
var pending string

type testBinary struct {
	pkg    string
	all    bool
	ports  map[string]bool
	record string
}

var inTest = readBinary()

func readBinary() testBinary {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return testBinary{}
	}
	return binaryOf(bi.Path, pending, os.Getenv("NOIO_RECORD"))
}

func binaryOf(path, pending, record string) testBinary {
	full, ok := strings.CutSuffix(path, ".test")
	if !ok {
		return testBinary{}
	}
	pkg := strings.TrimPrefix(full, module)
	b := testBinary{pkg: pkg, ports: map[string]bool{}}
	if strings.HasPrefix(pkg, "internal/adapters/") || strings.HasPrefix(pkg, "cmd/") {
		b.all = true
		return b
	}
	b.record = record
	for _, line := range strings.Split(pending, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") || f[0] != pkg {
			continue
		}
		for _, p := range f[1:] {
			b.ports[strings.ReplaceAll(p, "_", " ")] = true
		}
	}
	return b
}

var recorded sync.Map

func record(file, pkg, port string) {
	if _, dup := recorded.LoadOrStore(port, true); dup {
		return
	}
	w, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "noio: recording %s's %s in %s: %v\n", pkg, port, file, err)
		return
	}
	defer w.Close()
	fmt.Fprintf(w, "%s %s\n", pkg, strings.ReplaceAll(port, " ", "_"))
}
