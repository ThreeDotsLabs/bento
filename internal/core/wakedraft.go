package core

type WakeDraft struct {
	Text   string        `json:"text,omitempty"`
	Images []PromptImage `json:"images,omitempty"`
	Send   bool          `json:"send,omitempty"`
	Moved  bool          `json:"moved,omitempty"`
}

func (d WakeDraft) Empty() bool { return d.Text == "" && len(d.Images) == 0 }

func (ag Agent) Waits() bool { return len(ag.Outbox) > 0 || !ag.WakeDraft.Empty() }

type SetWakeDraft struct {
	PaneID ID
	Text   string
	Images []PromptImage
	Send   bool
}

type WakeDraftDelivered struct {
	PaneID ID
	Text   string
}

func (SetWakeDraft) isCommand()       {}
func (WakeDraftDelivered) isCommand() {}

func (a *applier) applyWakeDraft(cmd Command) error {
	switch c := cmd.(type) {
	case SetWakeDraft:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			return NotFoundError{"agent", c.PaneID}
		}
		d := WakeDraft{Text: c.Text, Images: ImagesIn(c.Text, c.Images), Send: c.Send}
		if d.Text == "" {
			d = WakeDraft{}
		}
		ag.WakeDraft = d
		a.emit(PaneChanged{c.PaneID})
		if !d.Empty() {
			a.emit(OutboxChanged{ag.ID})
		}
		return nil
	case WakeDraftDelivered:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			return NotFoundError{"agent", c.PaneID}
		}
		if ag.WakeDraft.Text == c.Text {
			ag.WakeDraft = WakeDraft{}
			a.emit(PaneChanged{c.PaneID})
		}
		return nil
	}
	return ErrUnknownCommand
}
