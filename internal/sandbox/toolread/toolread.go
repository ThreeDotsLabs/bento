package toolread

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/catalog"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/provenance"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type ToolSearch struct {
	Query   string
	Groups  []catalog.Group
	Pending bool
	Err     string
}

type ToolResolve struct {
	Pending bool
	Err     string
	Frozen  core.FrozenTool
}

type PackagesFreeze struct {
	Pending bool
	Err     string
	Frozen  *core.FrozenPackages
	Changed []string
}

type VersionsRead struct {
	Pending bool
	Err     string
	Listed  []string
}

type SourceRead struct {
	Pending bool
	Err     string
	Sources map[tools.Platform]provenance.Source
	Recipe  *catalog.RecipeProof
}

type OwnReleaseRead struct {
	Pending        bool
	Err            string
	Status         int
	Repo           string
	Private        bool
	Login          string
	ResetsAt       string
	Tags           []string
	Count          int
	Tag, Published string
	Assets         []OwnAsset
	Matched        tools.Assets
}

type OwnAsset struct {
	Name, URL string
	Size      int64
}

type OwnAddressRead struct {
	Pending   bool
	Err       string
	Status    int
	Pattern   tools.Pattern
	Found     bool
	Format    string
	Platforms map[tools.Platform]OwnCandidate
}

type OwnCandidate struct {
	URL   string
	Found bool
	Size  int64
}

type OwnFilesRequest struct {
	Space         core.ID
	Name, Version string
	URLs          map[tools.Platform]string
	Own           core.OwnTool
	Secret        *core.Secret `json:",omitempty"`
	Approved      []string     `json:",omitempty"`
}

type OwnFilesRead struct {
	Pending                              bool
	Wait                                 core.StepWait
	Err                                  string
	Frozen                               core.FrozenTool
	Sizes                                tools.Sizes
	Sources                              map[tools.Platform]provenance.Source
	Inside                               []OwnEntry
	Tried, TriedErr                      string
	TriedMissing, TriedPackage, TriedWhy string
}

type OwnEntry struct {
	Path       string
	Dir, Exec  bool
	ScriptHead string
}

type CompareRead struct {
	Pending              bool
	Err                  string
	Commits              int
	Authors              []string
	Files                int
	Additions, Deletions int
}
