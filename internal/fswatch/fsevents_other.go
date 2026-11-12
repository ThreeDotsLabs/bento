//go:build !darwin

package fswatch

func newBackend(*Watcher) (backend, error) { return nil, ErrUnsupported }
