package core

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type PromptImage struct {
	N    int    `json:"n"`
	Path string `json:"path"`
}

var imageToken = regexp.MustCompile(`\[Image #(\d+)\]`)

func ImageToken(n int) string { return "[Image #" + strconv.Itoa(n) + "]" }

type PromptPiece struct {
	Text  string
	Image *PromptImage
}

func PromptPieces(text string, images []PromptImage) []PromptPiece {
	byN := make(map[int]PromptImage, len(images))
	for _, im := range images {
		byN[im.N] = im
	}
	var out []PromptPiece
	words := func(s string) {
		if s == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].Image == nil {
			out[n-1].Text += s
			return
		}
		out = append(out, PromptPiece{Text: s})
	}
	at := 0
	for _, m := range imageToken.FindAllStringSubmatchIndex(text, -1) {
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		im, ok := byN[n]
		if !ok {
			continue
		}
		words(text[at:m[0]])
		out = append(out, PromptPiece{Image: &im})
		at = m[1]
	}
	words(text[at:])
	return out
}

func ImagesIn(text string, images []PromptImage) []PromptImage {
	var out []PromptImage
	seen := map[int]bool{}
	for _, p := range PromptPieces(text, images) {
		if p.Image != nil && !seen[p.Image.N] {
			seen[p.Image.N] = true
			out = append(out, *p.Image)
		}
	}
	return out
}

func JoinPrompts(a string, aImages []PromptImage, b string, bImages []PromptImage) (string, []PromptImage) {
	top := 0
	for _, im := range aImages {
		top = max(top, im.N)
	}
	out := append([]PromptImage(nil), ImagesIn(a, aImages)...)
	var moved string
	for _, p := range PromptPieces(b, bImages) {
		if p.Image == nil {
			moved += p.Text
			continue
		}
		im := PromptImage{N: p.Image.N + top, Path: p.Image.Path}
		moved += ImageToken(im.N)
		if !containsImage(out, im.N) {
			out = append(out, im)
		}
	}
	return a + "\n\n" + moved, out
}

func containsImage(images []PromptImage, n int) bool {
	for _, im := range images {
		if im.N == n {
			return true
		}
	}
	return false
}

func NumberedInOrder(text string, images []PromptImage) (string, []PromptImage) {
	var b strings.Builder
	var out []PromptImage
	to := map[int]int{}
	for _, p := range PromptPieces(text, images) {
		if p.Image == nil {
			b.WriteString(p.Text)
			continue
		}
		n, ok := to[p.Image.N]
		if !ok {
			n = len(out) + 1
			to[p.Image.N] = n
			out = append(out, PromptImage{N: n, Path: p.Image.Path})
		}
		b.WriteString(ImageToken(n))
	}
	return b.String(), out
}

var pictureTypes = map[AgentKind][]string{
	AgentClaude:   {".png", ".jpg", ".jpeg", ".gif", ".webp"},
	AgentCodex:    {".png", ".jpg", ".jpeg", ".gif", ".webp"},
	AgentOpencode: {".png", ".jpg", ".jpeg", ".gif", ".webp"},
}

func (k AgentKind) PictureTypes() []string {
	if t, ok := pictureTypes[k]; ok {
		return t
	}
	return pictureTypes[AgentClaude]
}

func (k AgentKind) TakesPicture(path string) bool {
	return slices.Contains(k.PictureTypes(), strings.ToLower(filepath.Ext(path)))
}
