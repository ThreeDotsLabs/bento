package uiview

type StripAction struct {
	Id      string
	Label   string
	Primary bool
	Tip     string
	Do      func()
	Chord   string
	Busy    bool
	Keeps   bool
	Off     string
	Wider   bool
}
