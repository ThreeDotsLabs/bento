package settingsview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/toolread"
)

type ToolsSource interface {
	SearchTools(q string) ToolSearch
	ResolveTool(name, backend, spec string) ToolResolve
	FreezePackages(names []string) PackagesFreeze
	ToolVersions(name, backend string) VersionsRead
	ToolSource(name string, ft core.FrozenTool) SourceRead
	PackageSource(name, snapshot string, p core.FrozenPackage) SourceRead
	WriteFrozen(spaceID core.ID, tool string)
	UpdateHere(spaceID core.ID, tool string, ft core.FrozenTool)
	OwnRelease(repo, tag string) OwnReleaseRead
	OwnAddress(addr string) OwnAddressRead
	OwnFiles(req OwnFilesRequest) OwnFilesRead
	TeamMovedOK(spaceID core.ID, tool string)
	KeepForMe(spaceID core.ID, tool string, was core.FrozenTool)
	CompareCommits(repo, base, head string) CompareRead
	OwnVersions(url, pattern, path string) VersionsRead
}

func (u *SettingsView) SetTools(s ToolsSource) { u.ToolsSrc = s }

type (
	ToolSearch      = toolread.ToolSearch
	ToolResolve     = toolread.ToolResolve
	PackagesFreeze  = toolread.PackagesFreeze
	VersionsRead    = toolread.VersionsRead
	SourceRead      = toolread.SourceRead
	OwnReleaseRead  = toolread.OwnReleaseRead
	OwnAsset        = toolread.OwnAsset
	OwnAddressRead  = toolread.OwnAddressRead
	OwnCandidate    = toolread.OwnCandidate
	OwnFilesRequest = toolread.OwnFilesRequest
	OwnFilesRead    = toolread.OwnFilesRead
	OwnEntry        = toolread.OwnEntry
	CompareRead     = toolread.CompareRead
)
