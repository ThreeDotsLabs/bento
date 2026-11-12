package mermaid

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed assets/mermaid.min.js.gz
var bundleGz []byte

var script = sync.OnceValues(func() (string, error) {
	r, err := gzip.NewReader(bytes.NewReader(bundleGz))
	if err != nil {
		return "", fmt.Errorf("mermaid bundle: %w", err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("mermaid bundle: %w", err)
	}
	return string(b), nil
})

const (
	MaxSource = 50_000
	MaxSide   = 4096
	MaxPixels = 16_000_000
	Timeout   = 10 * time.Second
)

var ErrUnsupported = errors.New("mermaid diagrams are not drawn on this platform")

type Options struct {
	Dark  bool
	Scale float32
}

func Is(lang string) bool { return strings.EqualFold(strings.TrimSpace(lang), "mermaid") }

func Render(ctx context.Context, src string, o Options) (image.Image, error) {
	if strings.TrimSpace(src) == "" {
		return nil, errors.New("empty diagram")
	}
	if len(src) > MaxSource {
		return nil, fmt.Errorf("diagram is %d bytes, over the %d limit", len(src), MaxSource)
	}
	if !utf8.ValidString(src) {
		return nil, errors.New("diagram is not valid UTF-8")
	}
	if o.Scale <= 0 {
		o.Scale = 1
	}
	b64, err := render(ctx, src, o)
	if err != nil {
		return nil, err
	}
	return decode(b64)
}

func decode(b64 string) (image.Image, error) {
	if len(b64) > base64.StdEncoding.EncodedLen(MaxPixels*4+1<<20) {
		return nil, errors.New("diagram picture too large")
	}
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, fmt.Errorf("diagram picture: %w", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("diagram picture: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxSide || cfg.Height > MaxSide || cfg.Width*cfg.Height > MaxPixels {
		return nil, fmt.Errorf("diagram picture is %d×%d, over %d a side or %d pixels", cfg.Width, cfg.Height, MaxSide, MaxPixels)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("diagram picture: %w", err)
	}
	return img, nil
}

const page = `<!doctype html><html><head><meta charset="utf-8">` +
	`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:">` +
	`</head><body></body></html>`

const rules = `[{"trigger":{"url-filter":".*"},"action":{"type":"block"}},` +
	`{"trigger":{"url-filter":"^about:"},"action":{"type":"ignore-previous-rules"}},` +
	`{"trigger":{"url-filter":"^data:"},"action":{"type":"ignore-previous-rules"}}]`

const drawJS = `
if (typeof mermaid === 'undefined') throw new Error('mermaid did not load');
mermaid.initialize({
  startOnLoad: false,
  securityLevel: 'strict',
  theme: dark ? 'dark' : 'default',
  htmlLabels: false,
  flowchart: { htmlLabels: false },
  maxTextSize: 50000,
  suppressErrorRendering: true,
});
const id = 'bento' + (globalThis.bentoN = (globalThis.bentoN || 0) + 1);
let svg;
try {
  ({ svg } = await mermaid.render(id, src));
} finally {
  for (const n of document.querySelectorAll('#' + id + ', #d' + id)) n.remove();
}
const el = new DOMParser().parseFromString(svg, 'image/svg+xml').documentElement;
if (el.nodeName !== 'svg') throw new Error('mermaid returned no picture');
const box = el.viewBox && el.viewBox.baseVal;
let w = box && box.width, h = box && box.height;
if (!w || !h) throw new Error('mermaid returned an empty picture');
el.setAttribute('width', w);
el.setAttribute('height', h);
el.removeAttribute('style');
const s = Math.min(scale, maxSide / w, maxSide / h, Math.sqrt(maxPixels / (w * h)));
const img = new Image();
img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(new XMLSerializer().serializeToString(el));
await img.decode();
const c = document.createElement('canvas');
c.width = Math.max(1, Math.floor(w * s));
c.height = Math.max(1, Math.floor(h * s));
c.getContext('2d').drawImage(img, 0, 0, c.width, c.height);
return c.toDataURL('image/png').slice('data:image/png;base64,'.length);
`
