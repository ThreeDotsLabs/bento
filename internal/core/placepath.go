package core

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func PlacePath(path string) string {
	_, p := placeOfPath(path)
	return p
}

func (s *State) PlaceNameOfPath(path string) string {
	remEnv, _ := placeOfPath(path)
	if remEnv == "" {
		return ThisMac
	}
	if h, ok := s.RemEnv(remEnv); ok {
		return h.Name
	}
	return "the remote environment it was on"
}

func placeOfPath(path string) (ID, string) {
	if remEnv, p, ok := remenv.SplitRemEnvPath(path); ok {
		return ID(remEnv), p
	}
	return "", path
}

func PlaceWords(words string) string {
	root := remenv.RemEnvPrefix("")
	for {
		i := strings.Index(words, root)
		if i < 0 {
			return words
		}
		rest := words[i+len(root):]
		end := strings.IndexByte(rest, '/')
		if end < 0 {
			end = len(rest)
			for j, r := range rest {
				if r == ' ' || r == '\'' || r == '"' || r == ')' || r == ':' || r == ',' {
					end = j
					break
				}
			}
			words = words[:i] + "/" + rest[end:]
			continue
		}
		words = words[:i] + rest[end:]
	}
}
