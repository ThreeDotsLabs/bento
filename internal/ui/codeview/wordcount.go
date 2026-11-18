package codeview

import "github.com/ThreeDotsLabs/bento/internal/editor/buffer"

type wordCount struct {
	Total    int
	Ver      uint64
	Have     bool
	Selected int
	SelVer   uint64
	Sels     []buffer.Selection
	DocSel   string
	Text     string
	Shown    [2]int
}
