package core

import (
	"path/filepath"
	"slices"
	"strings"
)

type PictureAsk struct {
	Why     string
	Choices []string
}

var visualTypes = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".heic", ".heif", ".avif", ".tiff", ".tif", ".bmp", ".pdf"}

func VisualType(ext string) bool { return slices.Contains(visualTypes, strings.ToLower(ext)) }

func NamesPictures(text string) bool {
	for _, l := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if VisualType(filepath.Ext(strings.TrimSpace(l))) {
			return true
		}
	}
	return false
}
