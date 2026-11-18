package sandbox

type MacConfig struct {
	ClaudeSkills, AgentsSkills, CodexSkills SkillNames
	ClaudeParts, CodexParts                 []string
	SharedFolder, CodexStates               string
	MacSandbox                              string
}

type SkillNames struct {
	Folder     string
	Names      []string
	Linked     int
	LinkedInto string
}
