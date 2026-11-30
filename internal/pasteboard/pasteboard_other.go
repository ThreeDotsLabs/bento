//go:build !darwin

package pasteboard

import "errors"

type System struct{}

func (System) Images() [][]byte { return nil }

func (System) Files() []string { return nil }

func (System) SetText(string) {}

func (System) Converts(string) bool { return false }

var errNoConvert = errors.New("bento can't convert pictures on this system")

func (System) Picture(string) ([]byte, string, error) { return nil, "", errNoConvert }

func (System) PDFPageCount(string) (int, error) { return 0, errNoConvert }

func (System) PDFPages(string, int) ([][]byte, error) { return nil, errNoConvert }
