package sandbox

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

type MacConfig struct {
	ClaudeSkills, AgentsSkills, CodexSkills SkillNames
	ClaudeParts, CodexParts                 []string
	SharedFolder, CodexStates               string
	MacSandbox                              string
	StatusLine                              statusline.Facts
	Home                                    string
	Copy                                    CopyLine
	SkillLinks                              []core.SkillLink
}

const SkillsChooseLabel = "Choose Links…"

type CopyLine struct {
	Filled, Recorded bool
	Command          string
	Scripts          []string
}

type SkillNames struct {
	Folder     string
	Names      []string
	Linked     int
	LinkedInto string
}
