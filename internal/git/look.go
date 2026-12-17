package git

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var errNoResult = errors.New("this git can't give the update's result")

func (r *repo) InTheWay(ctx context.Context, head, incoming Oid, how MergeHow) ([]WayFile, error) {
	trees, err := r.resultTrees(ctx, head, incoming, how)
	if errors.Is(err, errNoResult) {
		paths, err := r.inTheWayByLists(ctx, head, incoming, how)
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		need := "2.40"
		if how == MergeCommit {
			need = "2.38"
		}
		return r.byTheirBytes(ctx, head, incoming, how, paths, need)
	}
	if err != nil {
		return nil, err
	}
	written, err := r.written(ctx, head, trees)
	if err != nil || len(written) == 0 {
		return nil, err
	}
	found := r.onTheDisk(written)
	if len(found) == 0 {
		return nil, nil
	}
	if found, err = r.notInTheIndex(ctx, found); err != nil || len(found) == 0 {
		return nil, err
	}
	if found, err = r.notWhatComes(ctx, found, written); err != nil || len(found) == 0 {
		return nil, err
	}
	if found, err = r.inTheCone(ctx, found); err != nil || len(found) == 0 {
		return nil, err
	}
	return r.ignoredOf(ctx, found, written)
}

type resultStep struct{ tree, by string }

func (r *repo) resultTrees(ctx context.Context, head, incoming Oid, how MergeHow) ([]resultStep, error) {
	switch how {
	case MergeFastForward:
		return []resultStep{{tree: string(incoming) + "^{tree}"}}, nil
	case MergeCommit:
		t, err := r.mergeTree(ctx, string(head), string(incoming))
		if err != nil {
			return nil, err
		}
		return []resultStep{{tree: t}}, nil
	}
	out, err := r.read(ctx, "rev-list", "--reverse", "--cherry-pick", "--right-only", "--no-merges", "--parents", "--end-of-options", string(incoming)+"..."+string(head))
	if err != nil {
		return nil, err
	}
	prev, err := r.read(ctx, "rev-parse", "--verify", "--end-of-options", string(incoming)+"^{tree}")
	if err != nil {
		return nil, err
	}
	steps := []resultStep{{tree: strings.TrimSpace(prev)}}
	for line := range strings.Lines(out) {
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, errNoResult
		}
		t, err := r.mergeTree(ctx, steps[len(steps)-1].tree, f[0], "--merge-base="+f[1])
		if err != nil {
			return nil, err
		}
		steps = append(steps, resultStep{tree: t, by: f[0]})
	}
	return steps, nil
}

func (r *repo) mergeTree(ctx context.Context, ours, theirs string, opts ...string) (string, error) {
	args := append([]string{"merge-tree", "--write-tree", "--no-messages", "--name-only"}, opts...)
	out, stderr, code, err := r.exit(ctx, append(args, ours, theirs)...)
	if err != nil {
		return "", err
	}
	if code > 1 {
		return "", fmt.Errorf("%w: git merge-tree: %s", errNoResult, strings.TrimSpace(stderr))
	}
	t, _, _ := strings.Cut(out, "\n")
	if t = strings.TrimSpace(t); t == "" {
		return "", fmt.Errorf("%w: git merge-tree gave no tree", errNoResult)
	}
	return t, nil
}

type incomingBlob struct {
	mode string
	oid  string
	by   string
	tree string
}

func (r *repo) written(ctx context.Context, head Oid, steps []resultStep) (map[string][]incomingBlob, error) {
	written := map[string][]incomingBlob{}
	from := string(head) + "^{tree}"
	for _, step := range steps {
		to := step.tree
		out, err := r.read(ctx, "diff-tree", "-r", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", from, to, "--")
		if err != nil {
			return nil, err
		}
		f := strings.Split(out, "\x00")
		for i := 0; i+1 < len(f); i += 2 {
			meta := strings.Fields(strings.TrimPrefix(f[i], ":"))
			p := f[i+1]
			if len(meta) < 5 || !InsidePath(p) {
				continue
			}
			mode, oid := meta[1], meta[3]
			if mode == "000000" || mode == "160000" {
				continue
			}
			written[p] = append(written[p], incomingBlob{mode: mode, oid: oid, by: step.by, tree: to})
		}
		from = to
	}
	return written, nil
}

type diskFind struct {
	at, real   string
	folder     bool
	writes     string
	info       fs.FileInfo
	need, have string
}

func (r *repo) onTheDisk(written map[string][]incomingBlob) []diskFind {
	paths := make([]string, 0, len(written))
	for p := range written {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	kind := map[string]fs.FileInfo{}
	lstat := func(p string) fs.FileInfo {
		if fi, ok := kind[p]; ok {
			return fi
		}
		fi, err := r.fsys.Lstat(filepath.Join(r.top, filepath.FromSlash(p)))
		if err != nil {
			fi = nil
		}
		kind[p] = fi
		return fi
	}
	seen := map[string]bool{}
	var found []diskFind
	add := func(d diskFind) {
		if !seen[d.at] {
			seen[d.at] = true
			found = append(found, d)
		}
	}
	for _, p := range paths {
		there := true
		parts := strings.Split(p, "/")
		for i := 1; i < len(parts) && there; i++ {
			d := strings.Join(parts[:i], "/")
			switch fi := lstat(d); {
			case fi == nil:
				there = false
			case !fi.IsDir():
				add(diskFind{at: d, writes: p, info: fi})
				there = false
			}
		}
		if !there {
			continue
		}
		if fi := lstat(p); fi != nil {
			add(diskFind{at: p, folder: fi.IsDir(), writes: p, info: fi})
		}
	}
	return found
}

func (r *repo) notInTheIndex(ctx context.Context, found []diskFind) ([]diskFind, error) {
	out, err := r.read(ctx, "ls-files", "-z", "--cached")
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	for _, p := range parseTracked(out) {
		held[p] = true
	}
	return slices.DeleteFunc(found, func(f diskFind) bool { return held[f.at] }), nil
}

func (r *repo) notWhatComes(ctx context.Context, found []diskFind, written map[string][]incomingBlob) ([]diskFind, error) {
	var out []diskFind
	for _, f := range found {
		if !f.folder && f.at == f.writes {
			same, need := r.sameAsComes(ctx, f.at, f.info, written[f.at])
			if same {
				continue
			}
			if need != "" {
				f.need, f.have = need, r.gitVersion(ctx)
			}
		}
		real, err := r.realName(f.at)
		if err != nil {
			return nil, err
		}
		f.real = real
		out = append(out, f)
	}
	return out, nil
}

func (r *repo) sameAsComes(ctx context.Context, p string, fi fs.FileInfo, blobs []incomingBlob) (same bool, need string) {
	if len(blobs) == 0 {
		return false, ""
	}
	for _, b := range blobs {
		ok, n := r.isAForm(ctx, p, fi, b)
		switch {
		case ok:
		case n == "":
			return false, ""
		default:
			need = n
		}
	}
	return need == "", need
}

func (r *repo) isAForm(ctx context.Context, p string, fi fs.FileInfo, b incomingBlob) (same bool, need string) {
	ok := r.isAFormHere(ctx, p, fi, b)
	if ok || b.tree == "" || !versionBefore(r.gitVersion(ctx), "2.40") {
		return ok, ""
	}
	out, err := r.read(ctx, "diff", "--name-only", "HEAD", b.tree, "--", ".gitattributes", ":(glob)**/.gitattributes")
	if err != nil || strings.TrimSpace(out) != "" {
		return false, "2.40"
	}
	return false, ""
}

func (r *repo) isAFormHere(ctx context.Context, p string, fi fs.FileInfo, b incomingBlob) bool {
	full := filepath.Join(r.top, filepath.FromSlash(p))
	link := fi.Mode()&fs.ModeSymlink != 0
	var content []byte
	switch {
	case link:
		to, err := r.fsys.Readlink(full)
		if err != nil {
			return false
		}
		content = []byte(to)
	case fi.Mode().IsRegular():
		c, err := r.fsys.ReadFile(full)
		if err != nil {
			return false
		}
		content = c
	default:
		return false
	}
	if (b.mode == "120000") != link {
		return false
	}
	if r.blobOid(content) == b.oid {
		return true
	}
	if link {
		return false
	}
	if written, err := r.read(ctx, "cat-file", "--filters", "--path="+p, "--end-of-options", b.oid); err == nil && written == string(content) {
		return true
	}
	if b.tree == "" {
		return false
	}
	written, err := r.read(ctx, "--attr-source="+b.tree, "cat-file", "--filters", "--path="+p, "--end-of-options", b.oid)
	return err == nil && written == string(content)
}

func (r *repo) blobOid(content []byte) string {
	var h hash.Hash = sha1.New()
	if r.format == "sha256" {
		h = sha256.New()
	}
	fmt.Fprintf(h, "blob %d\x00", len(content))
	h.Write(content)
	return hex.EncodeToString(h.Sum(nil))
}

func (r *repo) byTheirBytes(ctx context.Context, head, incoming Oid, how MergeHow, paths []string, need string) ([]WayFile, error) {
	older := versionBefore(r.gitVersion(ctx), need)
	sparse := older && r.isSparse(ctx)
	var base Oid
	if how == Rebase {
		base, _ = r.MergeBase(ctx, head, incoming)
	}
	var files []WayFile
	if how != MergeFastForward && r.renamesCome(ctx, head, incoming) {
		for _, p := range paths {
			files = append(files, WayFile{Path: p})
		}
		return files, nil
	}
	for _, p := range paths {
		fi, err := r.fsys.Lstat(filepath.Join(r.top, filepath.FromSlash(p)))
		if err != nil || fi.IsDir() {
			files = append(files, WayFile{Path: p})
			continue
		}
		blobs := r.blobsThatCome(ctx, p, head, incoming, base)
		if len(blobs) == 0 {
			files = append(files, WayFile{Path: p})
			continue
		}
		same, unsure := false, ""
		for _, b := range blobs {
			ok, n := r.isAForm(ctx, p, fi, b)
			same = same || ok
			if n != "" {
				unsure = n
			}
		}
		if same {
			continue
		}
		if unsure == "" && older && (sparse || !r.surelyWritten(ctx, p, head, incoming, base)) {
			unsure = need
		}
		f := WayFile{Path: p}
		if unsure != "" {
			f.Need, f.Have = unsure, r.gitVersion(ctx)
		}
		files = append(files, f)
	}
	return files, nil
}

func (r *repo) isSparse(ctx context.Context) bool {
	out, _, code, err := r.exit(ctx, "config", "--bool", "core.sparseCheckout")
	return err == nil && code == 0 && strings.TrimSpace(out) == "true"
}

func (r *repo) surelyWritten(ctx context.Context, p string, head, incoming, base Oid) bool {
	if base != "" {
		if out, err := r.read(ctx, "--literal-pathspecs", "diff", "--name-only", "--no-renames", "--diff-filter=ACMRT", string(base), string(incoming), "--", p); err == nil && strings.TrimSpace(out) != "" {
			return true
		}
	}
	out, err := r.read(ctx, "--literal-pathspecs", "log", "--cherry-pick", "--right-only", "--no-merges", "--no-renames", "--diff-filter=ACMRT", "--format=%H", "--end-of-options", string(incoming)+"..."+string(head), "--", p)
	return err == nil && strings.TrimSpace(out) != ""
}

func (r *repo) renamesCome(ctx context.Context, head, incoming Oid) bool {
	base, err := r.MergeBase(ctx, head, incoming)
	if err != nil || base == "" {
		return true
	}
	for _, to := range []Oid{head, incoming} {
		out, err := r.read(ctx, "diff", "--name-status", "-z", "--find-renames", "--diff-filter=R", "--end-of-options", string(base), string(to))
		if err != nil || out != "" {
			return true
		}
	}
	return false
}

func (r *repo) blobsThatCome(ctx context.Context, p string, head, incoming, base Oid) []incomingBlob {
	var commits []string
	commits = append(commits, string(incoming))
	if base != "" {
		out, err := r.read(ctx, "--literal-pathspecs", "log", "--format=%H", "--no-renames", "--end-of-options", string(base)+".."+string(head), "--", p)
		if err == nil {
			commits = append(commits, strings.Fields(out)...)
		}
	}
	var blobs []incomingBlob
	for _, c := range commits {
		out, err := r.read(ctx, "--literal-pathspecs", "ls-tree", "-z", "--end-of-options", c, "--", p)
		if err != nil {
			continue
		}
		for _, e := range strings.Split(out, "\x00") {
			meta, name, ok := strings.Cut(e, "\t")
			f := strings.Fields(meta)
			if !ok || name != p || len(f) < 3 || f[1] != "blob" {
				continue
			}
			blobs = append(blobs, incomingBlob{mode: f[0], oid: f[2], tree: c + "^{tree}"})
		}
	}
	return blobs
}

func versionBefore(have, need string) bool {
	var hMajor, hMinor, nMajor, nMinor int
	if _, err := fmt.Sscanf(have, "%d.%d", &hMajor, &hMinor); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(need, "%d.%d", &nMajor, &nMinor); err != nil {
		return false
	}
	return hMajor < nMajor || hMajor == nMajor && hMinor < nMinor
}

func (r *repo) gitVersion(ctx context.Context) string {
	out, err := r.read(ctx, "version")
	if err != nil {
		return ""
	}
	return shortVersion(out)
}

func (r *repo) realName(p string) (string, error) {
	parts := strings.Split(p, "/")
	dir := r.top
	for i, part := range parts {
		want, err := r.fsys.Lstat(filepath.Join(dir, part))
		if err != nil {
			return p, nil
		}
		entries, err := r.fsys.ReadDir(dir)
		if err != nil {
			return "", err
		}
		name := ""
		for _, e := range entries {
			if e.Name() == part {
				name = part
				break
			}
		}
		for _, e := range entries {
			if name != "" {
				break
			}
			if fi, err := r.fsys.Lstat(filepath.Join(dir, e.Name())); err == nil && os.SameFile(fi, want) {
				name = e.Name()
			}
		}
		if name == "" {
			name = part
		}
		parts[i] = name
		dir = filepath.Join(dir, name)
	}
	return strings.Join(parts, "/"), nil
}

func (r *repo) inTheCone(ctx context.Context, found []diskFind) ([]diskFind, error) {
	sparse, _, code, err := r.exit(ctx, "config", "--bool", "core.sparseCheckout")
	if err != nil || code != 0 || strings.TrimSpace(sparse) != "true" {
		return found, err
	}
	var in bytes.Buffer
	for _, f := range found {
		in.WriteString(f.writes)
		in.WriteByte(0)
	}
	if out, err := r.input(ctx, &in, nil, "sparse-checkout", "check-rules", "-z"); err == nil {
		writes := map[string]bool{}
		for _, p := range strings.Split(out, "\x00") {
			writes[p] = true
		}
		return slices.DeleteFunc(found, func(f diskFind) bool { return !writes[f.writes] }), nil
	}
	cone, _, _, err := r.exit(ctx, "config", "--bool", "core.sparseCheckoutCone")
	if err != nil {
		return found, err
	}
	if strings.TrimSpace(cone) != "true" {
		have := r.gitVersion(ctx)
		for i := range found {
			found[i].need, found[i].have = "2.42", have
		}
		return found, nil
	}
	out, stderr, code, err := r.exit(ctx, "sparse-checkout", "list")
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("git sparse-checkout list: %s", strings.TrimSpace(stderr))
	}
	var dirs []string
	for line := range strings.Lines(out) {
		d := strings.TrimRight(line, "\n")
		if strings.HasPrefix(d, `"`) {
			if u, err := strconv.Unquote(d); err == nil {
				d = u
			}
		}
		if d != "" {
			dirs = append(dirs, strings.Trim(d, "/"))
		}
	}
	return slices.DeleteFunc(found, func(f diskFind) bool { return !coneWrites(dirs, f.writes) }), nil
}

func coneWrites(dirs []string, p string) bool {
	parent := path.Dir(p)
	if parent == "." {
		return true
	}
	for _, d := range dirs {
		if p == d || strings.HasPrefix(p, d+"/") || d == parent || strings.HasPrefix(d, parent+"/") {
			return true
		}
	}
	return false
}

func (r *repo) ignoredOf(ctx context.Context, found []diskFind, written map[string][]incomingBlob) ([]WayFile, error) {
	names := make([]string, 0, len(found))
	for _, f := range found {
		names = append(names, f.real)
	}
	slices.Sort(names)
	names = slices.Compact(names)
	by := func(f string) Oid {
		for _, d := range found {
			if f != d.real && !strings.HasPrefix(f, d.real+"/") {
				continue
			}
			blobs := written[d.writes]
			for _, b := range blobs {
				if b.by == "" {
					return ""
				}
			}
			if len(blobs) > 0 {
				return Oid(blobs[0].by)
			}
		}
		return ""
	}
	way := map[string]bool{}
	for len(names) > 0 {
		n := min(len(names), ignoredAtChunk)
		out, err := r.read(ctx, append([]string{"--literal-pathspecs", "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--"}, names[:n]...)...)
		if err != nil {
			return nil, err
		}
		for _, f := range parseTracked(out) {
			way[f] = true
		}
		names = names[n:]
	}
	unsure := func(f string) (need, have string) {
		for _, d := range found {
			if f == d.real || strings.HasPrefix(f, d.real+"/") {
				return d.need, d.have
			}
		}
		return "", ""
	}
	var files []WayFile
	for _, f := range sortedSet(way) {
		need, have := unsure(f)
		files = append(files, WayFile{Path: f, By: by(f), Need: need, Have: have})
	}
	return files, nil
}

func (r *repo) replayWrites(ctx context.Context, base, head Oid) ([]string, error) {
	out, err := r.read(ctx, "log", "--no-renames", "--no-ext-diff", "--diff-filter=d", "--name-only", "--format=", "-z", "--end-of-options", string(base)+".."+string(head), "--")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var paths, folders []string
	for _, p := range strings.Split(out, "\x00") {
		p = strings.TrimLeft(p, "\n")
		if p == "" || !InsidePath(p) || seen[p] {
			continue
		}
		seen[p] = true
		paths = append(paths, p)
		for d := path.Dir(p); d != "." && d != "/" && !seen[d]; d = path.Dir(d) {
			seen[d] = true
			folders = append(folders, d)
		}
	}
	if len(folders) == 0 {
		return paths, nil
	}
	slices.Sort(folders)
	atBase := map[string]bool{}
	for rest := folders; len(rest) > 0; {
		n := min(len(rest), ignoredAtChunk)
		out, err := r.read(ctx, append([]string{"--literal-pathspecs", "ls-tree", "-z", "-d", "--name-only", "--end-of-options", string(base), "--"}, rest[:n]...)...)
		if err != nil {
			return nil, err
		}
		for _, d := range strings.Split(out, "\x00") {
			atBase[d] = true
		}
		rest = rest[n:]
	}
	for _, d := range folders {
		if !atBase[d] {
			paths = append(paths, d)
		}
	}
	return paths, nil
}

func (r *repo) inTheWayByLists(ctx context.Context, head, incoming Oid, how MergeHow) ([]string, error) {
	added, err := r.Names(ctx, head, incoming, "A")
	if err != nil {
		return nil, err
	}
	var base Oid
	if how != MergeFastForward {
		if base, err = r.MergeBase(ctx, head, incoming); err != nil {
			return nil, err
		}
	}
	if how == MergeCommit && base != "" {
		theirs, err := r.Names(ctx, base, incoming, "d")
		if err != nil {
			return nil, err
		}
		keep := map[string]bool{}
		for _, p := range theirs {
			keep[p] = true
		}
		added = slices.DeleteFunc(added, func(p string) bool { return !keep[p] })
	}
	if how == Rebase && base != "" {
		replayed, err := r.replayWrites(ctx, base, head)
		if err != nil {
			return nil, err
		}
		added = append(added, replayed...)
	}
	if len(added) == 0 {
		return nil, nil
	}
	slices.Sort(added)
	return r.IgnoredAt(ctx, head, slices.Compact(added)...)
}
