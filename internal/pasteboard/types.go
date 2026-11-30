package pasteboard

import (
	"path/filepath"
	"slices"
	"strings"
)

const MaxPicturePx = 2400

var convertible = []string{".heic", ".heif", ".avif", ".tiff", ".tif", ".bmp", ".pdf"}

func PhotoType(path string) bool {
	return slices.Contains([]string{".heic", ".heif", ".avif"}, strings.ToLower(filepath.Ext(path)))
}
