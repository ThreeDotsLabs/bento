package core

type CreateFile struct {
	WorktreeID ID
	Path       string
	Dir        bool
	Template   string
}

type FileCreateRequested struct {
	WorktreeID ID
	Path       string
	Dir        bool
	Template   string
}

func (CreateFile) isCommand()        {}
func (FileCreateRequested) isEvent() {}

func (a *applier) createFile(c CreateFile) error {
	if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if !insideWorktree(c.Path) {
		return ValidationError{"new file: path outside the worktree: " + c.Path}
	}
	a.emit(FileCreateRequested(c))
	return nil
}

type RefreshFiles struct{ WorktreeID ID }

type FilesRefreshRequested struct{ WorktreeID ID }

func (RefreshFiles) isCommand()        {}
func (FilesRefreshRequested) isEvent() {}
