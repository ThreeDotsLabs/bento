package uiview

type RenameKind int

const (
	RenameNone RenameKind = iota
	RenameSpace
	RenameTab
	RenamePane
	RenameFile
	RenameProfile
	RenameWorktree
)
