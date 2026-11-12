package core

type ChangeBlock struct {
	HunkID   string
	From, To int
}

type RevertChanges struct {
	WorktreeID ID
	Path       string
	Blocks     []ChangeBlock
}

type UndoRevert struct {
	WorktreeID ID
	Path       string
	Token      string
}

func (RevertChanges) isCommand() {}
func (UndoRevert) isCommand()    {}

type RevertRequested struct {
	WorktreeID ID
	Path       string
	Blocks     []ChangeBlock
}

type UndoRevertRequested struct {
	WorktreeID ID
	Path       string
	Token      string
}

func (RevertRequested) isEvent()     {}
func (UndoRevertRequested) isEvent() {}
