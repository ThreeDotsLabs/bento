package core

type CutFiles struct {
	WorktreeID ID
	Paths      []string
	Count      int
}

type CopyTreeFiles struct {
	WorktreeID ID
	Paths      []string
	Cut        bool
}

type CopyTreeFilesRequested CopyTreeFiles

type TreeFilesCopied struct {
	WorktreeID ID
	Paths      []string
	Cut        bool
	Count      int
}

type ShowInFinder struct {
	Paths  []string
	Beside string
}

type ShowInFinderRequested ShowInFinder

type EndCut struct{}

func (CopyTreeFiles) isCommand()        {}
func (TreeFilesCopied) isCommand()      {}
func (EndCut) isCommand()               {}
func (ShowInFinder) isCommand()         {}
func (ShowInFinderRequested) isEvent()  {}
func (CopyTreeFilesRequested) isEvent() {}

func (a *applier) applyCut(cmd Command) error {
	switch c := cmd.(type) {
	case CopyTreeFiles:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if len(c.Paths) == 0 {
			return ValidationError{"no files selected"}
		}
		for _, p := range c.Paths {
			if !insideWorktree(p) {
				return ValidationError{"copy: path outside the worktree: " + p}
			}
		}
		op := FileOpCopy
		if c.Cut {
			op = FileOpCut
		}
		if why := a.s.RemEnvFileWhy(op, c.WorktreeID, c.WorktreeID); why != "" {
			return ValidationError{CantOnRemEnv(op, why)}
		}
		a.emit(CopyTreeFilesRequested(c))
		return nil
	case TreeFilesCopied:
		a.s.Cut = nil
		if c.Cut {
			a.s.Cut = &CutFiles{WorktreeID: c.WorktreeID, Paths: c.Paths, Count: c.Count}
		}
		return nil
	case EndCut:
		a.s.Cut = nil
		return nil
	case ShowInFinder:
		if len(c.Paths) == 0 {
			return ValidationError{"no files to show"}
		}
		for _, p := range c.Paths {
			if why := a.s.OnRemEnvWhy(p); why != "" {
				return ValidationError{CantOnRemEnv(FileOpShow, why)}
			}
		}
		a.emit(ShowInFinderRequested(c))
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) IsCut(wt ID, p string) bool {
	if s.Cut == nil || s.Cut.WorktreeID != wt {
		return false
	}
	for _, c := range s.Cut.Paths {
		if Under(p, c) {
			return true
		}
	}
	return false
}
