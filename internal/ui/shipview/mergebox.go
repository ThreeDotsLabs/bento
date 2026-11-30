package shipview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type mergeBox struct {
	merge, method, ready         widget.Clickable
	auto, autoOff                widget.Clickable
	methodMenu                   menus.Menu
	chosen                       string
	squash                       widget.Bool
	update, showChecks, showMain widget.Clickable
	checksOpen, mainOpen         bool
	checkFolds                   map[string]bool
	checkTrees                   map[string]*checkTreeMemo
	steps                        map[core.PRKey]*mergeStep
	sendTo                       prCheckSend
	links                        map[string]*widget.Clickable
	scrollChecks                 bool
	ciTo                         ciTarget
	ciRuns                       map[string]*ciRun
	checkMenus                   map[string]*menus.Menu
	treesBuilt                   uint64
	site                         string
}
