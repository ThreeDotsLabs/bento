//go:build !darwin

package appearance

func Accessibility() System { return System{} }

func startWatchingAccess() {}
