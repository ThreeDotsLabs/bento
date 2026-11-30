package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxPictures = 20

type copied struct {
	images                             [][]byte
	ready, convert, others, cant, gone []string
	pdfs                               []copiedPDF
	text                               string
	files                              bool
}

type copiedPDF struct {
	path  string
	pages int
}

func (c copied) visual() bool {
	return len(c.images)+len(c.ready)+len(c.convert)+len(c.pdfs)+len(c.cant) > 0
}

func (c copied) asks() bool {
	return c.files && len(c.convert)+len(c.pdfs)+len(c.others)+len(c.cant) > 0
}

func readCopied(fsys files.FS, pb Pasteboard, takes func(path string) bool, text string) copied {
	c := copied{text: text}
	list := pb.Files()
	if len(list) == 0 {
		c.images = pb.Images()
		return c
	}
	c.files = true
	for _, f := range list {
		if _, err := fsys.Stat(f); err != nil {
			c.gone = append(c.gone, f)
			continue
		}
		ext := strings.ToLower(filepath.Ext(f))
		switch {
		case takes(f):
			c.ready = append(c.ready, f)
		case ext == ".pdf":
			pages := 0
			if pb.Converts(ext) {
				pages, _ = pb.PDFPageCount(f)
			}
			c.pdfs = append(c.pdfs, copiedPDF{path: f, pages: pages})
		case core.VisualType(ext) && pb.Converts(ext):
			c.convert = append(c.convert, f)
		case core.VisualType(ext):
			c.cant = append(c.cant, f)
		default:
			c.others = append(c.others, f)
		}
	}
	return c
}

type pasteChoice int

const (
	choiceAttach pasteChoice = iota
	choicePages
	choiceNames
)

func (c copied) pictureAsk(agent string) (core.PictureAsk, []pasteChoice) {
	ask := core.PictureAsk{Why: c.why(agent)}
	var choices []pasteChoice
	add := func(label string, ch pasteChoice) {
		ask.Choices = append(ask.Choices, label)
		choices = append(choices, ch)
	}
	add(c.attachLabel(false), choiceAttach)
	if c.drawablePages() > 0 {
		add(c.attachLabel(true), choicePages)
	}
	if n := len(lines(c.text)); n > 0 {
		add("Type "+plural(n, namesWord(c.text), namesWord(c.text)+"s"), choiceNames)
	}
	return ask, choices
}

func (c copied) why(agent string) string {
	var parts []string
	if len(c.convert) > 0 {
		parts = append(parts, fmt.Sprintf("%s doesn't take %s", agent, typesOf(c.convert)))
	}
	if n := len(c.cant); n > 0 {
		parts = append(parts, oneOrCount(c.cant, "can't be read here", "can't be read here"))
	}
	not := append(pdfPaths(c.pdfs), c.others...)
	if len(not) > 0 {
		parts = append(parts, oneOrCount(not, "isn't a picture", "aren't pictures"))
	}
	return strings.Join(parts, " · ")
}

func (c copied) attachLabel(pages bool) string {
	n := len(c.ready) + len(c.convert)
	var paths []string
	paths = append(paths, c.others...)
	k := 0
	if pages {
		k = c.drawablePages()
		for _, p := range c.pdfs {
			if p.pages == 0 {
				paths = append(paths, p.path)
			}
		}
	} else {
		paths = append(paths, pdfPaths(c.pdfs)...)
	}
	var head string
	switch {
	case n > 0:
		head = "Attach " + plural(n, "Picture", "Pictures")
	case k == 0:
		head = "Give"
	}
	var parts []string
	if head != "" {
		parts = append(parts, head)
	}
	if len(c.convert) == 1 {
		parts = append(parts, filepath.Base(c.convert[0])+" as "+convertedTo(c.convert[0]))
	} else if len(c.convert) > 1 {
		parts = append(parts, fmt.Sprintf("%d Converted", len(c.convert)))
	}
	label := strings.Join(parts, ", ")
	if k > 0 {
		of := filepath.Base(c.pdfs[0].path)
		if len(c.pdfs) > 1 {
			of = fmt.Sprintf("%d PDFs", len(c.pdfs))
		}
		if label == "" {
			label = "Attach " + plural(k, "Page", "Pages") + " of " + of
		} else {
			label += " and " + plural(k, "Page", "Pages") + " of " + of
		}
	}
	if len(paths) == 1 {
		label = joinLabel(label, filepath.Base(paths[0])+" as a Path")
	} else if len(paths) > 1 {
		label = joinLabel(label, fmt.Sprintf("%d Files as Paths", len(paths)))
	}
	return label
}

func joinLabel(label, more string) string {
	switch {
	case label == "":
		return more
	case label == "Give":
		return "Give " + more
	}
	return label + ", " + more
}

func (c copied) drawablePages() int {
	n := 0
	for _, p := range c.pdfs {
		n += p.pages
	}
	return n
}

func pdfPaths(pdfs []copiedPDF) []string {
	out := make([]string, len(pdfs))
	for i, p := range pdfs {
		out[i] = p.path
	}
	return out
}

func convertedTo(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".heic", ".heif", ".avif":
		return "JPEG"
	}
	return "PNG"
}

func typesOf(paths []string) string {
	var types []string
	for _, p := range paths {
		t := strings.ToUpper(strings.TrimPrefix(filepath.Ext(p), "."))
		if !slices.Contains(types, t) {
			types = append(types, t)
		}
	}
	return strings.Join(types, " or ")
}

func oneOrCount(paths []string, one, many string) string {
	if len(paths) == 1 {
		return filepath.Base(paths[0]) + " " + one
	}
	return fmt.Sprintf("%d files %s", len(paths), many)
}

func namesWord(text string) string {
	for _, l := range lines(text) {
		if !strings.HasPrefix(l, "/") {
			return "Name"
		}
	}
	return "Path"
}

func lines(text string) []string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

type taken struct {
	pictures []string
	words    []string
	problems []string
}

func takeCopied(fsys files.FS, pb Pasteboard, c copied, ch pasteChoice, dir string, copyIn bool, limit int, now time.Time) taken {
	var t taken
	n := 0
	save := func(name string, b []byte) {
		if len(b) > limit {
			t.problems = append(t.problems, fmt.Sprintf("%s wasn't pasted: %d MB, up to %d MB pastes.", name, (len(b)+1<<20-1)>>20, limit>>20))
			return
		}
		path, err := savePicture(fsys, dir, b, now, n, "")
		if err != nil {
			t.problems = append(t.problems, fmt.Sprintf("%s couldn't be saved: %v.", name, err))
			return
		}
		n++
		t.pictures = append(t.pictures, path)
	}
	give := func(path string) (string, bool) {
		if !copyIn {
			return path, true
		}
		b, err := fsys.ReadFile(path)
		if err != nil {
			t.problems = append(t.problems, fmt.Sprintf("%s couldn't be read: %v.", filepath.Base(path), err))
			return "", false
		}
		to := filepath.Join(dir, filepath.Base(path))
		if err := writeAtomic(fsys, to, b, 0o644); err != nil {
			t.problems = append(t.problems, fmt.Sprintf("%s couldn't be copied in: %v.", filepath.Base(path), err))
			return "", false
		}
		return to, true
	}
	for i, img := range c.images {
		save(fmt.Sprintf("Image %d", i+1), img)
	}
	for _, f := range c.ready {
		b, err := fsys.ReadFile(f)
		if err != nil {
			t.problems = append(t.problems, fmt.Sprintf("%s couldn't be read: %v.", filepath.Base(f), err))
			continue
		}
		if len(b) > limit {
			t.problems = append(t.problems, fmt.Sprintf("%s wasn't pasted: %d MB, up to %d MB pastes.", filepath.Base(f), (len(b)+1<<20-1)>>20, limit>>20))
			continue
		}
		path, err := savePicture(fsys, dir, b, now, n, filepath.Base(f))
		if err != nil {
			t.problems = append(t.problems, fmt.Sprintf("%s couldn't be saved: %v.", filepath.Base(f), err))
			continue
		}
		n++
		t.pictures = append(t.pictures, path)
	}
	for _, f := range c.convert {
		b, _, err := pb.Picture(f)
		if err != nil {
			t.problems = append(t.problems, err.Error()+".")
			continue
		}
		save(filepath.Base(f), b)
	}
	for _, p := range c.pdfs {
		if ch == choicePages && p.pages > 0 {
			pages, err := pb.PDFPages(p.path, maxPictures)
			if err != nil {
				t.problems = append(t.problems, err.Error()+".")
				continue
			}
			for i, b := range pages {
				save(fmt.Sprintf("Page %d of %s", i+1, filepath.Base(p.path)), b)
			}
			continue
		}
		if w, ok := give(p.path); ok {
			t.words = append(t.words, w)
		}
	}
	for _, f := range c.others {
		if w, ok := give(f); ok {
			t.words = append(t.words, w)
		}
	}
	if len(t.pictures) > maxPictures {
		t.problems = append(t.problems, fmt.Sprintf("%d of %d pictures pasted: up to %d paste at once.", maxPictures, len(t.pictures), maxPictures))
		t.pictures = t.pictures[:maxPictures]
	}
	for _, f := range c.gone {
		t.problems = append(t.problems, filepath.Base(f)+" wasn't pasted: it's no longer where it was copied from.")
	}
	return t
}

func savePicture(fsys files.FS, dir string, b []byte, now time.Time, n int, from string) (string, error) {
	ext := ".png"
	if len(b) > 2 && b[0] == 0xff && b[1] == 0xd8 {
		ext = ".jpg"
	}
	if from != "" {
		ext = "-" + strings.Join(strings.Fields(from), "-")
	}
	name := "image-" + strings.Replace(now.Format("20060102-150405.000000"), ".", "-", 1) + fmt.Sprintf("-%02d", n) + ext
	path := filepath.Join(dir, name)
	if err := writeAtomic(fsys, path, b, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func pathWords(paths []string) string {
	out := make([]string, len(paths))
	for i, p := range paths {
		if strings.ContainsAny(p, " '\"") {
			p = "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
		}
		out[i] = p
	}
	return strings.Join(out, " ")
}

func firstImage(pb Pasteboard) []byte {
	if imgs := pb.Images(); len(imgs) > 0 {
		return imgs[0]
	}
	return nil
}

func prunePictures(fsys files.FS, dir string, keep int) {
	old, _ := fsys.Glob(filepath.Join(dir, "image-*"))
	slices.Sort(old)
	for len(old) > keep {
		_ = fsys.Remove(old[0])
		old = old[1:]
	}
}
