package worktreename

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const MaxWords = 60

const (
	maxPicked = 3
	least     = 0.5
)

//go:embed weights.bin
var weights []byte

var builtIn = sync.OnceValues(func() (*model, error) {
	m, err := load(bytes.NewReader(weights))
	if err != nil {
		return nil, fmt.Errorf("worktreename: the built-in model: %w", err)
	}
	return m, nil
})

func Load() error {
	_, err := builtIn()
	return err
}

func Name(task string, taken func(string) bool) string {
	if labelled.MatchString(task) {
		return core.BranchFromTask(task, taken)
	}
	m, err := builtIn()
	if err != nil {
		return core.BranchFromTask(task, taken)
	}
	picked := m.picks(Words(task))
	if len(picked) == 0 {
		return core.BranchFromTask(task, taken)
	}
	return core.BranchFromWords(picked, taken)
}

var labelled = regexp.MustCompile(`^\s*[^\s:]+(?:[ \t]+[^\s:]+){0,3}:\s`)

var wordRun = regexp.MustCompile(`[\p{L}\p{N}]+`)

func Words(task string) []string {
	s := core.DropPromptImages(strings.ToLower(task))
	s = strings.NewReplacer("'", "", "\u2019", "").Replace(s)
	return wordRun.FindAllString(s, MaxWords)
}

var plainPL = strings.NewReplacer("ą", "a", "ć", "c", "ę", "e", "ł", "l", "ń", "n", "ó", "o", "ś", "s", "ź", "z", "ż", "z")

type model struct {
	rows, dim, hid int
	emb            []float32
	fwd, bwd       gru
	outW           []float32
	outB           float32
}

type gru struct{ wih, whh, bih, bhh []float32 }

func (m *model) picks(words []string) []string {
	if len(words) < 2 {
		return nil
	}
	p := m.chances(words)
	order := make([]int, len(words))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return p[order[a]] > p[order[b]] })
	var keep []int
	seen := map[string]bool{}
	for _, i := range order {
		if p[i] < least || len(keep) == maxPicked {
			break
		}
		w := plainPL.Replace(words[i])
		if seen[w] {
			continue
		}
		seen[w] = true
		keep = append(keep, i)
	}
	sort.Ints(keep)
	out := make([]string, len(keep))
	for k, i := range keep {
		out[k] = plainPL.Replace(words[i])
	}
	return out
}

func (m *model) chances(words []string) []float32 {
	in, hid, n := m.dim+1, m.hid, len(words)
	x := make([]float32, n*in)
	hf, hb := make([]float32, (n+1)*hid), make([]float32, (n+1)*hid)
	for i, w := range words {
		m.embed(w, x[i*in:i*in+m.dim])
		x[i*in+m.dim] = float32(i) / 20
	}
	for i := range n {
		m.fwd.step(in, hid, x[i*in:(i+1)*in], hf[i*hid:(i+1)*hid], hf[(i+1)*hid:(i+2)*hid])
	}
	for i := n - 1; i >= 0; i-- {
		m.bwd.step(in, hid, x[i*in:(i+1)*in], hb[(i+1)*hid:(i+2)*hid], hb[i*hid:(i+1)*hid])
	}
	p := make([]float32, n)
	for i := range n {
		s := m.outB
		for j := range hid {
			s += m.outW[j]*hf[(i+1)*hid+j] + m.outW[hid+j]*hb[i*hid+j]
		}
		p[i] = sigmoid(s)
	}
	return p
}

func (m *model) embed(word string, out []float32) {
	clear(out)
	s := []byte("<" + plainPL.Replace(word) + ">")
	at := make([]int, 0, len(s)+1)
	for i := range string(s) {
		at = append(at, i)
	}
	at = append(at, len(s))
	letters := len(at) - 1
	n := 0
	add := func(piece []byte) {
		row := int(crc32.ChecksumIEEE(piece)%uint32(m.rows)) * m.dim
		for i, v := range m.emb[row : row+m.dim] {
			out[i] += v
		}
		n++
	}
	add(s)
	for k := 2; k <= 4; k++ {
		for i := 0; i+k <= letters; i++ {
			add(s[at[i]:at[i+k]])
		}
	}
	for i := range out {
		out[i] /= float32(n)
	}
}

func sigmoid(x float32) float32 { return float32(1 / (1 + math.Exp(float64(-x)))) }

func (g gru) step(in, hid int, x, h, out []float32) {
	for j := range hid {
		var ir, iz, inn, hr, hz, hn float32
		wr, wz, wn := g.wih[j*in:(j+1)*in], g.wih[(hid+j)*in:(hid+j+1)*in], g.wih[(2*hid+j)*in:(2*hid+j+1)*in]
		for k, v := range x {
			ir += wr[k] * v
			iz += wz[k] * v
			inn += wn[k] * v
		}
		ur, uz, un := g.whh[j*hid:(j+1)*hid], g.whh[(hid+j)*hid:(hid+j+1)*hid], g.whh[(2*hid+j)*hid:(2*hid+j+1)*hid]
		for k, v := range h {
			hr += ur[k] * v
			hz += uz[k] * v
			hn += un[k] * v
		}
		r := sigmoid(ir + g.bih[j] + hr + g.bhh[j])
		z := sigmoid(iz + g.bih[hid+j] + hz + g.bhh[hid+j])
		nn := float32(math.Tanh(float64(inn + g.bih[2*hid+j] + r*(hn+g.bhh[2*hid+j]))))
		out[j] = (1-z)*nn + z*h[j]
	}
}

func load(src io.Reader) (*model, error) {
	r := bufio.NewReader(src)
	line, err := r.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var head struct {
		Rows, Dim, Hid int
		Table          string
	}
	if err := json.Unmarshal(line, &head); err != nil {
		return nil, err
	}
	if head.Rows <= 0 || head.Dim <= 0 || head.Hid <= 0 {
		return nil, errors.New("no rows, dim or hid in the head")
	}
	m := &model{rows: head.Rows, dim: head.Dim, hid: head.Hid}
	floats := func(n int) []float32 {
		raw := make([]byte, 4*n)
		if _, e := io.ReadFull(r, raw); e != nil && err == nil {
			err = e
		}
		out := make([]float32, n)
		for i := range out {
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[4*i:]))
		}
		return out
	}
	switch head.Table {
	case "q8":
		scale := floats(m.rows)
		raw := make([]byte, m.rows*m.dim)
		if _, e := io.ReadFull(r, raw); e != nil && err == nil {
			err = e
		}
		m.emb = make([]float32, len(raw))
		for i, b := range raw {
			m.emb[i] = float32(int8(b)) * scale[i/m.dim]
		}
	case "f32":
		m.emb = floats(m.rows * m.dim)
	default:
		return nil, fmt.Errorf("word table %q: q8 or f32", head.Table)
	}
	in := m.dim + 1
	layer := func() gru {
		return gru{wih: floats(3 * m.hid * in), whh: floats(3 * m.hid * m.hid), bih: floats(3 * m.hid), bhh: floats(3 * m.hid)}
	}
	m.fwd, m.bwd = layer(), layer()
	m.outW = floats(2 * m.hid)
	m.outB = floats(1)[0]
	if err != nil {
		return nil, err
	}
	if _, e := r.ReadByte(); e != io.EOF {
		return nil, errors.New("bytes left over after the weights")
	}
	return m, nil
}
