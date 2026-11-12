//go:build !darwin

package pasteboard

type Mac struct{}

func (Mac) Image() []byte { return nil }

func (Mac) Files() []string { return nil }

func (Mac) SetText(string) {}
