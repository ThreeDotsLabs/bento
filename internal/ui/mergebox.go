package ui

import (
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type mergeBox struct {
	merge, method, ready         widget.Clickable
	auto, autoOff                widget.Clickable
	methodMenu                   menu
	chosen                       string
	update, showChecks, showMain widget.Clickable
	checksOpen, mainOpen         bool
	checkFolds                   map[string]bool
	checkTrees                   map[string]*checkTreeMemo
	steps                        map[core.PRKey]*mergeStep
	sendTo                       prCheckSend
	links                        map[string]*widget.Clickable
	scrollChecks                 bool
}
