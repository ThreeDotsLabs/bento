package ui

import (
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const startFromListed = 8

func (u *UI) pollStartFromAsk() {
	ask := u.state.StartFromAsk
	if ask == nil || u.dialog.kind != uiview.DialogNone {
		return
	}
	u.sink.Push(core.EndStartFromAsk{ID: ask.ID})
	u.OpenConfirm(startFromQuestion(*ask))
}

func startFromQuestion(ask core.StartFromAsk) uiview.ConfirmSpec {
	spec := uiview.ConfirmSpec{
		Title:    fmt.Sprintf("Start %s from %s?", ask.Dst, ask.Src),
		Message:  ask.Dst + " has work of its own. bento keeps it as a ref first.",
		Action:   "Start from " + ask.Src,
		Cmd:      ask.Move,
		Restores: true,
	}
	if files := append(append([]string{}, ask.Uncommitted...), ask.Untracked...); len(files) > 0 {
		lines, ids := startFromLines(files)
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "files", Group: counted(len(files), "uncommitted file", "uncommitted files"), Lost: true, Files: true, Lines: lines, LineIds: ids,
			What: startFromFilesWhat(len(ask.Uncommitted), len(ask.Untracked))})
	}
	if ask.Commits > 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "commits", Kind: "Not in " + ask.Src, Lost: true, Prose: true,
			Name: counted(ask.Commits, "commit", "commits"),
			What: verb(ask.Commits, "stays", "stay") + " as a ref under refs/bento/kept/" + ask.Dst + "/"})
	}
	if ask.Ignored > 0 {
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "ignored", Kind: "Ignored by git", Prose: true,
			Name: counted(ask.Ignored, "file", "files") + " " + verb(ask.Ignored, "stays", "stay") + " where " + verb(ask.Ignored, "it is", "they are")})
	}
	return spec
}

func startFromLines(files []string) (lines, ids []string) {
	for i, f := range files {
		if i == startFromListed {
			lines = append(lines, fmt.Sprintf("+%d more", len(files)-i))
			ids = append(ids, "file:more")
			break
		}
		lines = append(lines, f)
		ids = append(ids, fmt.Sprintf("file:%d", i))
	}
	return lines, ids
}

func startFromFilesWhat(tracked, untracked int) string {
	switch {
	case untracked == 0:
		return "leave the folder · kept in the ref"
	case tracked == 0:
		return "untracked: " + verb(untracked, "stays", "stay") + " in the folder · kept in the ref too"
	}
	return "changes to tracked files leave the folder, untracked ones stay · all kept in the ref"
}

func startFromFacts(raw, src string) []asksheet.Fact {
	var w struct {
		Uncommitted []string `json:"uncommitted"`
		Untracked   []string `json:"untracked"`
		Commits     int      `json:"commits"`
	}
	if json.Unmarshal([]byte(raw), &w) != nil {
		return nil
	}
	var out []asksheet.Fact
	if n := len(w.Uncommitted) + len(w.Untracked); n > 0 {
		out = append(out, lost("uncommitted", "Uncommitted", counted(n, "file", "files")+" · "+startFromFilesWhat(len(w.Uncommitted), len(w.Untracked))))
	}
	if w.Commits > 0 {
		out = append(out, lost("commits", "Not in "+src, counted(w.Commits, "commit", "commits")+" · "+verb(w.Commits, "stays", "stay")+" as the ref"))
	}
	return out
}
