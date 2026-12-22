package analytics

import (
	"errors"
	"hash/fnv"
	"path"
	"runtime"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

const module = "github.com/ThreeDotsLabs/bento/"

type place struct {
	file, line uint32
}

func (p place) proto() *reportpb.BentoSourceLine {
	return &reportpb.BentoSourceLine{File: p.file, Line: p.line}
}

func fileNumber(repoPath string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(repoPath))
	return h.Sum32()
}

func placeOf(function, file string, line int) (place, bool) {
	rest, ok := strings.CutPrefix(function, module)
	if !ok {
		main, isMain := strings.CutPrefix(function, "main.")
		if !isMain {
			return place{}, false
		}
		rest = "cmd/bento." + main
	}
	slash := strings.LastIndex(rest, "/")
	dot := strings.Index(rest[slash+1:], ".")
	if dot < 0 {
		return place{}, false
	}
	pkg := rest[:slash+1+dot]
	return place{file: fileNumber(pkg + "/" + path.Base(file)), line: uint32(line)}, true
}

func callerPlace(skip int) (place, bool) {
	pc, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return place{}, false
	}
	fn := runtime.FuncForPC(pc)
	if fn == nil {
		return place{}, false
	}
	return placeOf(fn.Name(), file, line)
}

type Place struct {
	p  place
	ok bool
}

func Here(up int) Place {
	p, ok := callerPlace(up + 1)
	return Place{p: p, ok: ok}
}

type madeAt interface{ MadeAt() Place }

func placeMade(err error) (place, bool) {
	var found Place
	for e := err; e != nil; e = errors.Unwrap(e) {
		if m, ok := e.(madeAt); ok && m.MadeAt().ok {
			found = m.MadeAt()
		}
	}
	return found.p, found.ok
}
