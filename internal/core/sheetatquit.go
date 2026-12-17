package core

type SheetAtQuit struct {
	Request      NewWorktree `json:"request"`
	Draft        string      `json:"draft,omitempty"`
	Again        bool        `json:"again,omitempty"`
	Edited       bool        `json:"edited,omitempty"`
	Back         bool        `json:"back,omitempty"`
	Cancelled    string      `json:"cancelled,omitempty"`
	ProposalCard ID          `json:"proposalCard,omitempty"`
	ProposalRow  ID          `json:"proposalRow,omitempty"`
}

type KeepSheetAtQuit struct{ Sheet *SheetAtQuit }

func (KeepSheetAtQuit) isCommand() {}

func (a *applier) keepSheetAtQuit(c KeepSheetAtQuit) error {
	if c.Sheet != nil {
		if a.s.space(c.Sheet.Request.SpaceID) == nil {
			return NotFoundError{"space", c.Sheet.Request.SpaceID}
		}
		sheet := *c.Sheet
		sheet.Request.Images = append([]PromptImage(nil), c.Sheet.Request.Images...)
		c.Sheet = &sheet
	}
	a.s.SheetAtQuit = c.Sheet
	return nil
}
