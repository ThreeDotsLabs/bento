package forge

type PREdit struct {
	Title *string
	Body  *string
	Base  *string
}

func (e PREdit) Empty() bool { return e.Title == nil && e.Body == nil && e.Base == nil }

type Comparison struct {
	Ahead, Behind int
}
