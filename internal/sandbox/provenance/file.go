package provenance

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

type Content struct {
	Name string
	R    io.ReaderAt
	Size int64
}

func Bytes(name string, b []byte) *Content {
	return &Content{Name: name, R: bytes.NewReader(b), Size: int64(len(b))}
}

const maxScript = 1 << 20

func ReadFile(c Content) (File, error) {
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(c.R, 0, c.Size)); err != nil {
		return File{}, fmt.Errorf("reading %s: %w", c.Name, err)
	}
	f := File{Name: c.Name, Size: c.Size, SHA256: hex.EncodeToString(h.Sum(nil))}

	head := make([]byte, 8)
	n, err := c.R.ReadAt(head, 0)
	if err != nil && err != io.EOF {
		return File{}, fmt.Errorf("reading %s: %w", c.Name, err)
	}
	head = head[:n]

	switch {
	case bytes.HasPrefix(head, []byte(elf.ELFMAG)):
		return readELF(f, c)
	case isMachO(head):
		return readMachO(f, c)
	case bytes.HasPrefix(head, []byte("#!")):
		return readScript(f, c)
	}
	if format := archiveFormat(head, c.Name); format != "" {
		f.Type, f.Format = FileArchive, format
	}
	return f, nil
}

func readELF(f File, c Content) (File, error) {
	e, err := elf.NewFile(c.R)
	if err != nil {
		return File{}, fmt.Errorf("%s starts as an ELF but doesn't read as one: %w", c.Name, err)
	}
	defer e.Close()
	f.Type = FileELF
	f.Arch = elfArch(e.Machine)
	f.Linking = "static"
	for _, p := range e.Progs {
		if p.Type == elf.PT_INTERP {
			b := make([]byte, p.Filesz)
			if _, err := p.ReadAt(b, 0); err != nil && err != io.EOF {
				return File{}, fmt.Errorf("reading %s's loader: %w", c.Name, err)
			}
			f.Interpreter = strings.TrimRight(string(b), "\x00")
			f.Linking = "dynamic"
		}
	}
	return f, nil
}

func elfArch(m elf.Machine) string {
	switch m {
	case elf.EM_AARCH64:
		return "arm64"
	case elf.EM_X86_64:
		return "x86-64"
	case elf.EM_386:
		return "x86"
	case elf.EM_ARM:
		return "arm"
	case elf.EM_RISCV:
		return "riscv"
	}
	return strings.TrimPrefix(m.String(), "EM_")
}

func isMachO(head []byte) bool {
	if len(head) < 4 {
		return false
	}
	le := uint32(head[0]) | uint32(head[1])<<8 | uint32(head[2])<<16 | uint32(head[3])<<24
	be := uint32(head[3]) | uint32(head[2])<<8 | uint32(head[1])<<16 | uint32(head[0])<<24
	switch {
	case le == macho.Magic32 || le == macho.Magic64:
		return true
	case be == macho.Magic32 || be == macho.Magic64 || be == macho.MagicFat:
		return true
	}
	return false
}

func readMachO(f File, c Content) (File, error) {
	f.Type = FileMachO
	if fat, err := macho.NewFatFile(c.R); err == nil {
		defer fat.Close()
		var arches []string
		for _, a := range fat.Arches {
			arches = append(arches, machoArch(a.Cpu))
		}
		f.Arch = strings.Join(arches, "+")
		return f, nil
	}
	m, err := macho.NewFile(c.R)
	if err != nil {
		return File{}, fmt.Errorf("%s starts as a Mach-O but doesn't read as one: %w", c.Name, err)
	}
	defer m.Close()
	f.Arch = machoArch(m.Cpu)
	return f, nil
}

func machoArch(c macho.Cpu) string {
	switch c {
	case macho.CpuArm64:
		return "arm64"
	case macho.CpuAmd64:
		return "x86-64"
	}
	return c.String()
}

func archiveFormat(head []byte, name string) string {
	tar := strings.Contains(strings.ToLower(name), ".tar")
	switch {
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b}):
		if tar || strings.HasSuffix(strings.ToLower(name), ".tgz") {
			return "tar.gz"
		}
		return "gz"
	case bytes.HasPrefix(head, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
		if tar {
			return "tar.xz"
		}
		return "xz"
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		return "zip"
	case bytes.HasPrefix(head, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		if tar {
			return "tar.zst"
		}
		return "zst"
	case bytes.HasPrefix(head, []byte("BZh")):
		if tar {
			return "tar.bz2"
		}
		return "bz2"
	case bytes.HasPrefix(head, []byte("!<arch>\n")):
		return "deb"
	}
	return ""
}

func readScript(f File, c Content) (File, error) {
	n := min(c.Size, maxScript)
	b := make([]byte, n)
	if _, err := c.R.ReadAt(b, 0); err != nil && err != io.EOF {
		return File{}, fmt.Errorf("reading %s: %w", c.Name, err)
	}
	f.Type = FileScript
	s := readScriptText(string(b))
	s.Truncated = c.Size > maxScript
	f.Script = &s
	return f, nil
}
