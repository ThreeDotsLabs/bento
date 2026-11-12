package diffimage

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

const Limit = 20 << 20

type Picture struct {
	Image    image.Image
	Size     int
	Missing  bool
	TooLarge bool
	Err      string
	SVG      bool
	Natural  image.Point
	Anim     *Animation
}

func (p Picture) Dims() image.Point {
	if p.Natural != (image.Point{}) || p.Image == nil {
		return p.Natural
	}
	return p.Image.Bounds().Size()
}

func IsSVG(p string) bool { return strings.EqualFold(path.Ext(p), ".svg") }

func Is(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff", ".ico", ".heic", ".heif", ".avif":
		return true
	}
	return false
}

func Decode(b []byte, missing bool) Picture {
	switch {
	case missing:
		return Picture{Missing: true}
	case len(b) > Limit:
		return Picture{Size: len(b), TooLarge: true}
	}
	img, format, err := image.Decode(bytes.NewReader(b))
	switch {
	case err == nil && format == "gif":
		if a := decodeAnimation(b); a != nil {
			return Picture{Image: a.Play().Image(), Size: len(b), Anim: a}
		}
	case err != nil && isSVG(b):
		if n, natural, serr := decodeSVG(b); serr == nil {
			return Picture{Image: n, Size: len(b), SVG: true, Natural: natural}
		}
		return Picture{Size: len(b), Err: err.Error(), SVG: true}
	case err != nil:
		n, nerr := decodeNative(b)
		if nerr != nil {
			return Picture{Size: len(b), Err: err.Error()}
		}
		img = n
	}
	return Picture{Image: img, Size: len(b)}
}

func isSVG(b []byte) bool {
	return bytes.Contains(b[:min(len(b), 1024)], []byte("<svg"))
}

func (p Picture) Caption() string {
	switch {
	case p.Missing:
		return "No file"
	case p.TooLarge:
		return "Too large to preview · " + Bytes(p.Size)
	case p.Image == nil:
		return "Cannot show this image · " + Bytes(p.Size)
	}
	d := p.Dims()
	if p.Anim != nil {
		return fmt.Sprintf("%d×%d · %d frames · %s", d.X, d.Y, p.Anim.Frames(), Bytes(p.Size))
	}
	return fmt.Sprintf("%d×%d · %s", d.X, d.Y, Bytes(p.Size))
}

func Bytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%d KB", (n+512)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}
