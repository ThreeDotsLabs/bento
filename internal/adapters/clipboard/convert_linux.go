package clipboard

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"

	"github.com/ThreeDotsLabs/bento/internal/pasteboard"
)

const convertWait = 30 * time.Second

func (System) Converts(ext string) bool {
	switch strings.ToLower(ext) {
	case ".bmp", ".tiff", ".tif":
		return true
	case ".heic", ".heif", ".avif":
		return has("heif-convert")
	case ".pdf":
		return has("pdftoppm") && has("pdfinfo")
	}
	return false
}

func has(prog string) bool { _, err := exec.LookPath(prog); return err == nil }

func (System) Picture(path string) ([]byte, string, error) {
	if pasteboard.PhotoType(path) {
		dir, err := os.MkdirTemp("", "bento-picture-")
		if err != nil {
			return nil, "", err
		}
		defer os.RemoveAll(dir)
		out := filepath.Join(dir, "picture.jpg")
		if err := run2(path, "heif-convert", "-q", "90", path, out); err != nil {
			return nil, "", err
		}
		b, err := os.ReadFile(out)
		return b, ".jpg", err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, "", fmt.Errorf("%s couldn't be read as a picture: %w", filepath.Base(path), err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, "", err
	}
	return b.Bytes(), ".png", nil
}

func (System) PDFPageCount(path string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), convertWait)
	defer cancel()
	out, err := exec.CommandContext(ctx, "pdfinfo", path).Output()
	if err != nil {
		return 0, fmt.Errorf("%s couldn't be read as a PDF: %w", filepath.Base(path), err)
	}
	for _, l := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(l, "Pages:"); ok {
			return strconv.Atoi(strings.TrimSpace(v))
		}
	}
	return 0, fmt.Errorf("%s couldn't be read as a PDF", filepath.Base(path))
}

func (System) PDFPages(path string, max int) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "bento-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	px := strconv.Itoa(pasteboard.MaxPicturePx)
	if err := run2(path, "pdftoppm", "-png", "-f", "1", "-l", strconv.Itoa(max), "-scale-to", px, path, filepath.Join(dir, "page")); err != nil {
		return nil, err
	}
	names, _ := filepath.Glob(filepath.Join(dir, "page-*.png"))
	sort.Slice(names, func(i, j int) bool { return pageNo(names[i]) < pageNo(names[j]) })
	var out [][]byte
	for _, n := range names {
		b, err := os.ReadFile(n)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func pageNo(name string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(filepath.Base(name)[len("page-"):], ".png"))
	return n
}

func run2(file, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), convertWait)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s couldn't be converted by %s: %v %s", filepath.Base(file), name, err, strings.TrimSpace(string(out)))
	}
	return nil
}
