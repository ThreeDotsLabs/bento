package uiview

import "github.com/ThreeDotsLabs/bento/internal/keymap"

type StripAction struct {
	Id      string
	Label   string
	Primary bool
	Tip     string
	Do      func()
	Of      keymap.Action
	Chord   string
	Busy    bool
	Keeps   bool
	Off     string
	Wider   bool
}
