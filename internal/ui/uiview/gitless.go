package uiview

func GitWindow(id ToolWindowID) bool { return id == TwCommit || id == TwPulls || id == TwBranch }
