//go:build !darwin

package notify

type NativeToaster struct{}

func NewNativeToaster(fallback Toaster, onClick func(id string), log *Log) (*NativeToaster, bool) {
	return nil, false
}

func (*NativeToaster) Toast(Toast) error { return nil }

func (*NativeToaster) Permission() Permission { return PermissionNone }
