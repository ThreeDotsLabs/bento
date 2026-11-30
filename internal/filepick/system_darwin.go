//go:build darwin

package filepick

func System() Picker { return Mac{} }
