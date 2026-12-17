package remenvserver

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/remenvfenced"
)

const rootsName = "roots.json"

type fileRoots struct {
	mu    sync.Mutex
	roots []string
}

func (s *Server) rootsFile() string { return filepath.Join(StateDir(s.Home), rootsName) }

func (s *Server) Roots() []string {
	s.roots.mu.Lock()
	defer s.roots.mu.Unlock()
	if s.roots.roots == nil {
		var list []string
		if b, err := os.ReadFile(s.rootsFile()); err == nil {
			_ = json.Unmarshal(b, &list)
		}
		s.roots.roots = list
	}
	return slices.Clone(s.roots.roots)
}

func (s *Server) AddRoot(dir string) error {
	dir = filepath.Clean(dir)
	home := filepath.Clean(s.Home)
	if !filepath.IsAbs(dir) || dir == home || !strings.HasPrefix(dir, home+string(filepath.Separator)) {
		return errors.New(dir + " is no folder under the account's home")
	}
	list := s.Roots()
	if slices.Contains(list, dir) {
		return nil
	}
	list = append(list, dir)
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := writePrivate(s.rootsFile(), b); err != nil {
		return err
	}
	s.roots.mu.Lock()
	s.roots.roots = list
	s.roots.mu.Unlock()
	return nil
}

func (s *Server) inRoot(p string) (*os.Root, string, error) {
	if !filepath.IsAbs(p) {
		return nil, "", errors.New("a path is absolute")
	}
	p = filepath.Clean(p)
	r := remenv.RootOf(s.Roots(), p)
	if r == "" {
		return nil, "", &remenv.OutsideError{Path: p}
	}
	root, err := os.OpenRoot(r)
	if err != nil {
		return nil, "", err
	}
	rel, err := filepath.Rel(r, p)
	if err != nil {
		_ = root.Close()
		return nil, "", err
	}
	return root, rel, nil
}

func openNoWait(root *os.Root, rel string) (*os.File, error) {
	f, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err == nil && !fi.Mode().IsRegular() {
		err = &fs.PathError{Op: "open", Path: rel, Err: files.ErrNotAFile}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

const maxRead = 8 << 20

type filesService struct {
	remenvv1.UnimplementedFilesServer
	s *Server
}

func refused(err error) error {
	switch {
	case errors.Is(err, files.ErrFenced):
		st, derr := status.New(codes.PermissionDenied, err.Error()).WithDetails(&errdetails.ErrorInfo{Reason: remenv.FencedReason, Domain: "bento"})
		if derr != nil {
			return status.Error(codes.PermissionDenied, err.Error())
		}
		return st.Err()
	case errors.Is(err, remenv.ErrOutside):
		st, derr := status.New(codes.PermissionDenied, err.Error()).WithDetails(&errdetails.ErrorInfo{Reason: remenv.OutsideReason, Domain: "bento"})
		if derr != nil {
			return status.Error(codes.PermissionDenied, err.Error())
		}
		return st.Err()
	case errors.Is(err, fs.ErrNotExist):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, fs.ErrExist):
		return status.Error(codes.AlreadyExists, err.Error())
	}
	return status.Error(codes.PermissionDenied, err.Error())
}

func infoOf(name string, fi fs.FileInfo, link string) *remenvv1.FileInfo {
	return &remenvv1.FileInfo{Name: name, Size: fi.Size(), Mode: uint32(fi.Mode()), MtimeUnixNano: fi.ModTime().UnixNano(), LinkTarget: link, Id: fileID(fi)}
}

func fileID(fi fs.FileInfo) string {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino)
}

func (x filesService) Read(ctx context.Context, r *remenvv1.FilePath) (*remenvv1.FileData, error) {
	out, err := x.read(r)
	if denied(err) && x.s.letAccountRead(ctx, r.GetPath()) {
		out, err = x.read(r)
	}
	return out, err
}

func (x filesService) read(r *remenvv1.FilePath) (*remenvv1.FileData, error) {
	root, rel, err := x.s.inRoot(r.GetPath())
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	fi, err := root.Stat(rel)
	if err != nil {
		return nil, refused(err)
	}
	if off := r.GetOffset(); off > 0 || r.GetMost() > 0 {
		f, err := openNoWait(root, rel)
		if err != nil {
			return nil, refused(err)
		}
		defer f.Close()
		if off > fi.Size() {
			off = fi.Size()
		}
		piece := int64(maxRead)
		if most := r.GetMost(); most > 0 {
			piece = min(most, piece)
		}
		b := make([]byte, min(fi.Size()-off, piece))
		n, err := f.ReadAt(b, off)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, refused(err)
		}
		return &remenvv1.FileData{Data: b[:n], Info: infoOf(filepath.Base(r.GetPath()), fi, "")}, nil
	}
	if fi.Size() > maxWhole {
		return nil, status.Errorf(codes.ResourceExhausted, "%s is %d bytes: bento reads a file of at most %d whole", r.GetPath(), fi.Size(), maxWhole)
	}
	f, err := openNoWait(root, rel)
	if err != nil {
		return nil, refused(err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxWhole+1))
	if err != nil {
		return nil, refused(err)
	}
	if len(b) > maxWhole {
		return nil, status.Errorf(codes.ResourceExhausted, "%s grew past %d bytes while read", r.GetPath(), maxWhole)
	}
	return &remenvv1.FileData{Data: b, Info: infoOf(filepath.Base(r.GetPath()), fi, "")}, nil
}

const maxWhole = 64 << 20

func (x filesService) Write(_ context.Context, r *remenvv1.WriteFileRequest) (*remenvv1.FileInfo, error) {
	root, rel, err := x.s.inRoot(r.GetPath())
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	mode := fs.FileMode(r.GetMode()).Perm()
	if mode == 0 {
		mode = 0o644
		if fi, err := root.Stat(rel); err == nil {
			mode = fi.Mode().Perm()
		}
	}
	if err := root.WriteFile(rel, r.GetData(), mode); err != nil {
		return nil, refused(err)
	}
	fi, err := root.Stat(rel)
	if err != nil {
		return nil, refused(err)
	}
	return infoOf(filepath.Base(r.GetPath()), fi, ""), nil
}

func (x filesService) WriteCompressed(ctx context.Context, r *remenvv1.WriteFileRequest) (*remenvv1.FileInfo, error) {
	zr, err := gzip.NewReader(bytes.NewReader(r.GetData()))
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "the data isn't gzip: "+err.Error())
	}
	data, err := io.ReadAll(io.LimitReader(zr, maxWhole+1))
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "unpacking the data: "+err.Error())
	}
	if len(data) > maxWhole {
		return nil, status.Errorf(codes.InvalidArgument, "unpacked, the data is over %d MiB", maxWhole>>20)
	}
	if at := r.GetAppendAt(); at > 0 {
		return x.appendAt(r.GetPath(), at, data)
	}
	return x.Write(ctx, &remenvv1.WriteFileRequest{Path: r.GetPath(), Data: data, Mode: r.GetMode()})
}

func (x filesService) appendAt(p string, at int64, data []byte) (*remenvv1.FileInfo, error) {
	root, rel, err := x.s.inRoot(p)
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	f, err := root.OpenFile(rel, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return nil, refused(err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, refused(err)
	}
	if !fi.Mode().IsRegular() || fi.Size() != at {
		return nil, status.Errorf(codes.FailedPrecondition, "%s is %d bytes there, not %d", filepath.Base(p), fi.Size(), at)
	}
	if int64(len(data))+at > maxWhole {
		return nil, status.Errorf(codes.InvalidArgument, "with it the file is over %d MiB", maxWhole>>20)
	}
	if _, err := f.Write(data); err != nil {
		return nil, refused(err)
	}
	fi, err = f.Stat()
	if err != nil {
		return nil, refused(err)
	}
	return infoOf(filepath.Base(p), fi, ""), nil
}

func (x filesService) Stat(_ context.Context, r *remenvv1.StatRequest) (*remenvv1.FileInfo, error) {
	root, rel, err := x.s.inRoot(r.GetPath())
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	var fi fs.FileInfo
	link := ""
	if r.GetLstat() {
		fi, err = root.Lstat(rel)
		if err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			link, _ = root.Readlink(rel)
		}
	} else {
		fi, err = root.Stat(rel)
	}
	if err != nil {
		return nil, refused(err)
	}
	return infoOf(filepath.Base(r.GetPath()), fi, link), nil
}

func (x filesService) List(ctx context.Context, r *remenvv1.FilePath) (*remenvv1.FileList, error) {
	out, err := x.list(r)
	if denied(err) && x.s.letAccountRead(ctx, r.GetPath()) {
		out, err = x.list(r)
	}
	return out, err
}

func (x filesService) list(r *remenvv1.FilePath) (*remenvv1.FileList, error) {
	root, rel, err := x.s.inRoot(r.GetPath())
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	d, err := root.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, refused(err)
	}
	defer d.Close()
	entries, err := d.ReadDir(-1)
	if err != nil {
		return nil, refused(err)
	}
	out := &remenvv1.FileList{}
	for _, e := range entries {
		fi, err := e.Info()
		if err != nil {
			continue
		}
		out.Entries = append(out.Entries, infoOf(e.Name(), fi, ""))
	}
	return out, nil
}

func (x filesService) MakeDir(_ context.Context, r *remenvv1.FilePath) (*remenvv1.FileInfo, error) {
	root, rel, err := x.s.inRoot(r.GetPath())
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	if err := root.MkdirAll(rel, 0o755); err != nil {
		return nil, refused(err)
	}
	fi, err := root.Stat(rel)
	if err != nil {
		return nil, refused(err)
	}
	return infoOf(filepath.Base(r.GetPath()), fi, ""), nil
}

func (x filesService) Remove(_ context.Context, r *remenvv1.RemoveFileRequest) (*remenvv1.FilePath, error) {
	root, rel, err := x.s.inRoot(r.GetPath())
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	if rel == "." {
		return nil, refused(errors.New("a root itself isn't removed this way"))
	}
	if r.GetAll() {
		err = root.RemoveAll(rel)
	} else {
		err = root.Remove(rel)
	}
	if err != nil {
		return nil, refused(err)
	}
	return &remenvv1.FilePath{Path: r.GetPath()}, nil
}

func (x filesService) RemoveNoFollow(_ context.Context, r *remenvv1.RemoveNoFollowRequest) (*remenvv1.FilePath, error) {
	if !filepath.IsLocal(r.GetRel()) {
		return nil, refused(fmt.Errorf("%q is not inside %s", r.GetRel(), r.GetDir()))
	}
	p := filepath.Join(r.GetDir(), r.GetRel())
	root, rel, err := x.s.inRoot(p)
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	if err := removeNoFollow(root, rel); err != nil {
		return nil, refused(err)
	}
	return &remenvv1.FilePath{Path: p}, nil
}

func removeNoFollow(root *os.Root, rel string) error {
	steps := strings.Split(filepath.ToSlash(rel), "/")
	cur := root
	for _, step := range steps[:len(steps)-1] {
		fi, err := cur.Lstat(step)
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return fmt.Errorf("%s is a link or not a folder: bento won't delete through it", step)
		}
		next, err := cur.OpenRoot(step)
		if err != nil {
			return err
		}
		if cur != root {
			_ = cur.Close()
		}
		cur = next
		at, err := cur.Stat(".")
		if err != nil {
			_ = cur.Close()
			return err
		}
		if !os.SameFile(at, fi) {
			_ = cur.Close()
			return fmt.Errorf("%s changed while bento opened it: bento won't delete in it", step)
		}
	}
	if cur != root {
		defer cur.Close()
	}
	return cur.RemoveAll(steps[len(steps)-1])
}

func (x filesService) Rename(_ context.Context, r *remenvv1.RenameFileRequest) (*remenvv1.FileInfo, error) {
	if inTrash(r.GetFrom()) || inTrash(r.GetTo()) {
		to, err := x.s.renameAcross(r.GetFrom(), r.GetTo())
		if err != nil {
			return nil, refused(err)
		}
		fi, err := os.Lstat(to)
		if err != nil {
			return nil, refused(err)
		}
		return infoOf(filepath.Base(r.GetTo()), fi, ""), nil
	}
	root, from, err := x.s.inRoot(r.GetFrom())
	if err != nil {
		return nil, refused(err)
	}
	defer root.Close()
	root2, to, err := x.s.inRoot(r.GetTo())
	if err != nil {
		return nil, refused(err)
	}
	same := root2.Name() == root.Name()
	_ = root2.Close()
	if !same {
		return nil, refused(errors.New("a rename stays inside one folder bento's server reaches"))
	}
	if err := root.Rename(from, to); err != nil {
		return nil, refused(err)
	}
	fi, err := root.Stat(to)
	if err != nil {
		return nil, refused(err)
	}
	return infoOf(filepath.Base(r.GetTo()), fi, ""), nil
}

func (x filesService) Fenced(_ context.Context, r *remenvv1.FencedRequest) (*remenvv1.FencedReply, error) {
	dir := filepath.Clean(r.GetDir())
	if !filepath.IsAbs(dir) {
		return nil, refused(errors.New("a path is absolute"))
	}
	root := remenv.RootOf(x.s.Roots(), dir)
	if root == "" {
		return nil, refused(&remenv.OutsideError{Path: dir})
	}
	c := remenv.FencedCall{Dir: dir, Deny: r.GetDeny(), Op: remenv.FencedOp(r.GetOp()), Name: r.GetName(), To: r.GetTo(), Mode: fs.FileMode(r.GetMode()).Perm()}
	if c.Op == remenv.FencedWrite {
		zr, err := gzip.NewReader(bytes.NewReader(r.GetData()))
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "the data isn't gzip: "+err.Error())
		}
		data, err := io.ReadAll(io.LimitReader(zr, maxWhole+1))
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "unpacking the data: "+err.Error())
		}
		if len(data) > maxWhole {
			return nil, status.Errorf(codes.InvalidArgument, "unpacked, the data is over %d MiB", maxWhole>>20)
		}
		c.Data = data
	}
	res, err := remenvfenced.Do(files.OS{}, root, c, maxWhole)
	if err != nil {
		if errors.Is(err, files.ErrTooLarge) {
			return nil, status.Errorf(codes.ResourceExhausted, "%s: bento reads a file of at most %d whole", filepath.Join(dir, c.Name), maxWhole)
		}
		return nil, refused(err)
	}
	out := &remenvv1.FencedReply{Data: res.Data, Link: res.Link}
	if res.Info.Name != "" {
		out.Info = pbInfo(res.Info)
	}
	for _, e := range res.Entries {
		out.Entries = append(out.Entries, pbInfo(e))
	}
	return out, nil
}

func pbInfo(fi remenv.FileInfo) *remenvv1.FileInfo {
	return &remenvv1.FileInfo{Name: fi.Name, Size: fi.Size, Mode: uint32(fi.Mode), MtimeUnixNano: fi.ModTime.UnixNano(), LinkTarget: fi.LinkTarget, Id: fi.ID}
}

const trashName = "bento-trash"

func inTrash(p string) bool {
	return filepath.Base(filepath.Dir(filepath.Clean(p))) == trashName
}

func (s *Server) renameAcross(from, to string) (string, error) {
	realFrom, err := s.realIn(from)
	if err != nil {
		return "", err
	}
	realTo, err := s.realIn(to)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(realTo); err == nil {
		return "", errors.New(to + " is there already")
	}
	return realTo, os.Rename(realFrom, realTo)
}

func (s *Server) realIn(p string) (string, error) {
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		return "", errors.New("a path is absolute")
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(p))
	if err != nil {
		return "", err
	}
	entry := filepath.Join(dir, filepath.Base(p))
	for _, r := range s.Roots() {
		rdir, err := filepath.EvalSymlinks(filepath.Dir(r))
		if err != nil {
			continue
		}
		real := filepath.Join(rdir, filepath.Base(r))
		if entry == real || strings.HasPrefix(entry, real+string(filepath.Separator)) {
			return entry, nil
		}
	}
	return "", &remenv.OutsideError{Path: p}
}

func (x filesService) Roots(context.Context, *remenvv1.RootsRequest) (*remenvv1.RootsReply, error) {
	return &remenvv1.RootsReply{Roots: x.s.Roots()}, nil
}

const maxMany = 4096

func (x filesService) ReadMany(r *remenvv1.ReadManyRequest, out remenvv1.Files_ReadManyServer) error {
	if len(r.GetPaths()) > maxMany {
		return status.Errorf(codes.InvalidArgument, "at most %d files a call", maxMany)
	}
	most := r.GetMaxSize()
	if most <= 0 || most > maxRead {
		most = maxRead
	}
	for _, p := range r.GetPaths() {
		if err := out.Context().Err(); err != nil {
			return err
		}
		if err := out.Send(x.readOne(p, most)); err != nil {
			return err
		}
	}
	return nil
}

func (x filesService) readOne(p string, most int64) *remenvv1.ManyFile {
	failed := func(err error) *remenvv1.ManyFile {
		return &remenvv1.ManyFile{Path: p, Error: err.Error(), NotExist: errors.Is(err, fs.ErrNotExist), NotAllowed: !errors.Is(err, fs.ErrNotExist)}
	}
	root, rel, err := x.s.inRoot(p)
	if err != nil {
		return failed(err)
	}
	defer root.Close()
	if li, err := root.Lstat(rel); err == nil && li.Mode()&fs.ModeSymlink != 0 {
		link, _ := root.Readlink(rel)
		return &remenvv1.ManyFile{Path: p, Info: infoOf(filepath.Base(p), li, link), Error: p + " is a link"}
	}
	fi, err := root.Stat(rel)
	if err != nil {
		return failed(err)
	}
	info := infoOf(filepath.Base(p), fi, "")
	switch {
	case !fi.Mode().IsRegular():
		return &remenvv1.ManyFile{Path: p, Info: info, Error: p + " is no file"}
	case fi.Size() > most:
		return &remenvv1.ManyFile{Path: p, Info: info, TooLarge: true}
	}
	f, err := openNoWait(root, rel)
	if err != nil {
		return failed(err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil {
		return failed(err)
	}
	if int64(len(b)) > most {
		return &remenvv1.ManyFile{Path: p, Info: info, TooLarge: true}
	}
	return &remenvv1.ManyFile{Path: p, Data: b, Info: info}
}
