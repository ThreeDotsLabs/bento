package core

type WakeDraft struct {
	Text     string        `json:"text,omitempty"`
	Images   []PromptImage `json:"images,omitempty"`
	Send     bool          `json:"send,omitempty"`
	Moved    bool          `json:"moved,omitempty"`
	Handing  bool          `json:"-"`
	Next     string        `json:"-"`
	NextSend bool          `json:"-"`
}

func (d WakeDraft) Empty() bool { return d.Text == "" && len(d.Images) == 0 }

func (ag Agent) WakeDraftGoes() bool {
	idle := ag.Status == Idle || ag.Status == Done || ag.Status == Interrupted
	return ag.Ready && idle && !ag.Unsent && !ag.OutboxHeld
}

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

type WakeDraftHanding struct {
	PaneID  ID
	Text    string
	Handing bool
}

func (SetWakeDraft) isCommand()       {}
func (WakeDraftDelivered) isCommand() {}
func (WakeDraftHanding) isCommand()   {}

func (a *applier) applyWakeDraft(cmd Command) error {
	switch c := cmd.(type) {
	case SetWakeDraft:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			return NotFoundError{"agent", c.PaneID}
		}
		if ag.WakeDraft.Handing {
			ag.WakeDraft.Next, ag.WakeDraft.NextSend = c.Text, c.Send
			a.emit(PaneChanged{c.PaneID})
			return nil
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
	case WakeDraftHanding:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			return NotFoundError{"agent", c.PaneID}
		}
		d := ag.WakeDraft
		if d.Text != c.Text || d.Handing == c.Handing {
			return nil
		}
		switch {
		case c.Handing:
			d.Handing, d.Next, d.NextSend = true, d.Text, d.Send
		case d.Next != "":
			d = WakeDraft{Text: d.Next, Images: ImagesIn(d.Next, d.Images), Send: d.NextSend, Moved: d.Moved}
		default:
			d.Handing, d.Next, d.NextSend = false, "", false
		}
		ag.WakeDraft = d
		a.emit(PaneChanged{c.PaneID})
		return nil
	}
	return ErrUnknownCommand
}
