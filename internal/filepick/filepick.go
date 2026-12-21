package filepick

type Kind int

const (
	Folder Kind = iota
	File
)

type Request struct {
	Kind   Kind
	Start  string
	Title  string
	Button string
	Hidden bool
	Stop   <-chan struct{}
}

type Picker interface {
	Why() string
	Pick(r Request, done func(path string, err error))
}

type Fake struct {
	Path     string
	Err      error
	NotHere  string
	Requests []Request
}

func (f *Fake) Why() string { return f.NotHere }

func (f *Fake) Pick(r Request, done func(string, error)) {
	f.Requests = append(f.Requests, r)
	done(f.Path, f.Err)
}
