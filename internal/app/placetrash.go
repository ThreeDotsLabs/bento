package app

import (
	"bytes"
	"context"
	"errors"
	"path"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type placeTrash struct {
	mac   Trasher
	files files.FS
}

func (a *App) placeTrasher() placeTrash {
	return placeTrash{mac: a.macTrasher(), files: a.Files}
}

func (t placeTrash) Trash(p string) (string, error) {
	run, ok := t.runnerOf(p)
	if !ok {
		return t.mac.Trash(p)
	}
	id, host, _ := remEnvSplit(p)
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), trashCall)
	defer cancel()
	if err := run(ctx, path.Dir(p), []string{"/bin/sh", "-e", "-c", hostTrashScript, "trash", host}, nil, &out); err != nil {
		return "", trashScriptFailed(out.String(), err)
	}
	to, ok := trashedLine(out.String())
	if !ok {
		return "", errors.New("The remote environment didn't say where in its Trash it went.")
	}
	return remenv.RemEnvPath(id, to), nil
}

func (t placeTrash) Restore(trashed, to string) error {
	run, ok := t.runnerOf(trashed)
	if !ok {
		return t.files.Rename(trashed, to)
	}
	_, from, _ := remEnvSplit(trashed)
	_, back, _ := remEnvSplit(to)
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), trashCall)
	defer cancel()
	if err := run(ctx, path.Dir(trashed), []string{"/bin/sh", "-e", "-c", hostRestoreScript, "restore", from, back}, nil, &out); err != nil {
		if strings.Contains(out.String(), nameTaken) {
			return errors.New("Its name is taken again there.")
		}
		return trashScriptFailed(out.String(), err)
	}
	return nil
}

func (t placeTrash) runnerOf(p string) (worktree.ScriptRunner, bool) {
	r, ok := t.files.(worktree.RunsScriptsElsewhere)
	if !ok {
		return nil, false
	}
	return r.ScriptRunner(p)
}

const trashCall = fileCall * 10

const trashedMark = "BENTO-TRASHED:"

const hostTrashScript = `p=$1
t=${XDG_DATA_HOME:-$HOME/.local/share}/Trash
mkdir -p "$t/files" "$t/info"
b=$(basename "$p"); n=$b; i=2
while [ -e "$t/files/$n" ] || [ -e "$t/info/$n.trashinfo" ]; do n="$b $i"; i=$((i+1)); done
printf '[Trash Info]\nPath=%s\nDeletionDate=%s\n' "$p" "$(date +%Y-%m-%dT%H:%M:%S)" > "$t/info/$n.trashinfo"
mv -- "$p" "$t/files/$n" || { rm -f "$t/info/$n.trashinfo"; exit 1; }
printf '\n` + trashedMark + `%s\n' "$t/files/$n"
`

const hostRestoreScript = `[ ! -e "$2" ] && [ ! -L "$2" ] || { echo "` + nameTaken + `"; exit 1; }
mkdir -p "$(dirname "$2")"
mv -- "$1" "$2"
rm -f "$(dirname "$(dirname "$1")")/info/$(basename "$1").trashinfo"
`

func trashedLine(out string) (string, bool) {
	for _, l := range strings.Split(out, "\n") {
		if at, ok := strings.CutPrefix(strings.TrimRight(l, "\r"), trashedMark); ok && path.IsAbs(at) {
			return at, true
		}
	}
	return "", false
}

const nameTaken = "the name is taken again"

func trashScriptFailed(out string, err error) error {
	return remenv.FailedBy("", "sh", out, err)
}
