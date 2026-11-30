package forge

type RepoFacts struct {
	ID            string
	Name          string
	Owner         string
	IsFork        bool
	Parent        string
	Viewer        string
	CanPush       bool
	CanAdmin      bool
	AutoMerge     bool
	Methods       []string
	DefaultBranch string
	Archived      bool
	Role          string
	IssuesOff     bool
}

type BranchRules struct {
	Required []string
	Queue    bool
	Bypass   bool
}
