package sandbox

import "path/filepath"

func VMTooWide(p string) string {
	switch p = filepath.Clean(p); {
	case p == "/":
		return "the Private VM can't mount the entire filesystem; choose a specific folder"
	case p == "/Users":
		return "the Private VM can't mount all user home directories; choose a folder inside yours"
	case filepath.Dir(p) == "/Users":
		return "the Private VM can't mount an entire home folder; choose a subfolder"
	case p == "/private" || p == "/var":
		return "the Private VM can't mount system folders; choose a specific subfolder"
	}
	return ""
}
