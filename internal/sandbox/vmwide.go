package sandbox

import "path/filepath"

func VMTooWide(p string) string {
	switch p = filepath.Clean(p); {
	case p == "/":
		return "the Private VM isn't given the whole Mac: name a folder inside it"
	case p == "/Users":
		return "the Private VM isn't given every user's home: name a folder inside yours"
	case filepath.Dir(p) == "/Users":
		return "the Private VM isn't given a whole home folder: name a folder inside it"
	case p == "/private" || p == "/var":
		return "the Private VM isn't given the Mac's system folders: name a folder inside them"
	}
	return ""
}
