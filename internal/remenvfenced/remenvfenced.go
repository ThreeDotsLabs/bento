package remenvfenced

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func Do(fsys files.FS, root string, c remenv.FencedCall, most int64) (remenv.FencedResult, error) {
	for _, d := range c.Deny {
		if !filepath.IsAbs(d) {
			return remenv.FencedResult{}, fmt.Errorf("%q: a folder kept out is absolute: %w", d, fs.ErrInvalid)
		}
	}
	name := filepath.Clean(c.Name)
	if !filepath.IsLocal(name) && name != "." {
		return remenv.FencedResult{}, &fs.PathError{Op: string(c.Op), Path: c.Name, Err: files.ErrLeadsOut}
	}
	r, err := files.OpenFencedBelow(fsys, root, c.Dir, c.Deny...)
	if err != nil {
		return remenv.FencedResult{}, err
	}
	defer r.Close()
	var out remenv.FencedResult
	switch c.Op {
	case remenv.FencedRead:
		f, err := files.OpenPlain(r, name)
		if err != nil {
			return out, err
		}
		defer f.Close()
		if out.Data, err = files.ReadAllMax(f, name, most); err != nil {
			return out, err
		}
		fi, err := f.Stat()
		if err != nil {
			return out, err
		}
		out.Info = infoOf(filepath.Base(name), fi, "")
		return out, nil
	case remenv.FencedWrite:
		if int64(len(c.Data)) > most {
			return out, &fs.PathError{Op: "write", Path: name, Err: files.ErrTooLarge}
		}
		mode := c.Mode.Perm()
		if mode == 0 {
			mode = 0o644
			if fi, err := r.Lstat(name); err == nil && fi.Mode().IsRegular() {
				mode = fi.Mode().Perm()
			}
		}
		if err := files.Replace(r, name, c.Data, mode); err != nil {
			return out, err
		}
		return lstat(r, name)
	case remenv.FencedLstat:
		return lstat(r, name)
	case remenv.FencedList:
		es, err := files.ReadDirIn(r, name)
		if err != nil {
			return out, err
		}
		for _, e := range es {
			fi, err := e.Info()
			if err != nil {
				continue
			}
			out.Entries = append(out.Entries, infoOf(e.Name(), fi, ""))
		}
		return out, nil
	case remenv.FencedMkdir:
		if err := r.MkdirAll(name, 0o755); err != nil {
			return out, err
		}
		return lstat(r, name)
	case remenv.FencedRename:
		to := filepath.Clean(c.To)
		if !filepath.IsLocal(to) {
			return out, &fs.PathError{Op: "rename", Path: c.To, Err: files.ErrLeadsOut}
		}
		if err := r.Rename(name, to); err != nil {
			return out, err
		}
		return lstat(r, to)
	case remenv.FencedRemove:
		return out, r.Remove(name)
	case remenv.FencedRemoveAll:
		if name == "." {
			return out, &fs.PathError{Op: "remove", Path: c.Dir, Err: errors.New("the folder held isn't removed this way")}
		}
		return out, files.RemoveAllIn(r, name)
	case remenv.FencedSymlink:
		return out, r.Symlink(c.To, name)
	case remenv.FencedReadlink:
		out.Link, err = files.ReadlinkIn(r, name)
		return out, err
	}
	return out, fmt.Errorf("%q: no such fenced call: %w", c.Op, errors.ErrUnsupported)
}

func lstat(r files.Root, name string) (remenv.FencedResult, error) {
	fi, err := r.Lstat(name)
	if err != nil {
		return remenv.FencedResult{}, err
	}
	link := ""
	if fi.Mode()&fs.ModeSymlink != 0 {
		link, _ = files.ReadlinkIn(r, name)
	}
	return remenv.FencedResult{Info: infoOf(filepath.Base(name), fi, link), Link: link}, nil
}

func infoOf(name string, fi fs.FileInfo, link string) remenv.FileInfo {
	return remenv.FileInfo{Name: name, Size: fi.Size(), Mode: fi.Mode(), ModTime: fi.ModTime(), LinkTarget: link, ID: files.IDOf(fi)}
}
