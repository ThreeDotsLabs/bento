package core

import "errors"

type rowNamer interface{ SettingRow() string }

type rowError struct {
	key string
	err error
}

func (e rowError) Error() string      { return e.err.Error() }
func (e rowError) Unwrap() error      { return e.err }
func (e rowError) SettingRow() string { return e.key }

func OnRow(key string, err error) error {
	if err == nil {
		return nil
	}
	return rowError{key: key, err: err}
}

func RowOf(err error) string {
	var n rowNamer
	if errors.As(err, &n) {
		return n.SettingRow()
	}
	return ""
}
