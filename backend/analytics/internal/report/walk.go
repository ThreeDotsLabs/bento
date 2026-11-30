package report

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	FirstKept    protoreflect.FieldNumber = 8
	FirstCounter protoreflect.FieldNumber = 20
)

type Counter struct {
	Actor string
	Path  string
	N     uint32
}

func Counters(report protoreflect.Message) []Counter {
	var out []Counter
	report.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Number() < FirstCounter {
			return true
		}
		actor, path := top(fd)
		walkValue(fd, v, path, func(path string, n uint32) {
			if n > 0 {
				out = append(out, Counter{Actor: actor, Path: path, N: n})
			}
		})
		return true
	})
	slices.SortFunc(out, func(a, b Counter) int {
		if c := strings.Compare(a.Actor, b.Actor); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return out
}

const MaxPaths = 50_000

var ErrTooManyPaths = errors.New("the format has more counter paths than any bento's")

func Paths(report protoreflect.MessageDescriptor) ([]string, error) {
	var out []string
	emit := func(path string) bool {
		out = append(out, path)
		return len(out) <= MaxPaths
	}
	fields := report.Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if fd.Number() < FirstCounter {
			continue
		}
		_, path := top(fd)
		if !walkDescriptor(fd, path, map[protoreflect.FullName]bool{}, emit) {
			return nil, ErrTooManyPaths
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func top(fd protoreflect.FieldDescriptor) (actor, path string) {
	if a, ok := strings.CutPrefix(string(fd.Name()), "by_"); ok {
		return a, ""
	}
	return "", string(fd.Name())
}

type kind int

const (
	other kind = iota
	leaf
	pair
	keyed
	numbers
	message
)

func kindOf(fd protoreflect.FieldDescriptor) kind {
	switch {
	case fd.IsMap():
		if isNumber(fd.MapKey()) && fd.MapValue().Kind() == protoreflect.Uint32Kind {
			return keyed
		}
		return other
	case fd.IsList():
		if fd.Kind() == protoreflect.MessageKind && isPair(fd.Message()) {
			return pair
		}
		if fd.Kind() == protoreflect.Uint32Kind {
			return numbers
		}
		return other
	case fd.Kind() == protoreflect.Uint32Kind:
		return leaf
	case fd.Kind() == protoreflect.MessageKind:
		return message
	}
	return other
}

const MaxKey = 1000

func isMapKeyInRange(key protoreflect.Value) bool {
	switch key.Interface().(type) {
	case int32, int64:
		return key.Int() >= 0 && key.Int() < MaxKey
	case uint32, uint64:
		return key.Uint() < MaxKey
	}
	return false
}

func isNumber(fd protoreflect.FieldDescriptor) bool {
	switch fd.Kind() {
	case protoreflect.Uint32Kind, protoreflect.Uint64Kind, protoreflect.Int32Kind, protoreflect.Int64Kind,
		protoreflect.Sint32Kind, protoreflect.Sint64Kind, protoreflect.Fixed32Kind, protoreflect.Fixed64Kind,
		protoreflect.Sfixed32Kind, protoreflect.Sfixed64Kind:
		return true
	}
	return false
}

func isPair(md protoreflect.MessageDescriptor) bool {
	_, _, ok := pairFields(md)
	return ok
}

func pairFields(md protoreflect.MessageDescriptor) (name, count protoreflect.FieldDescriptor, ok bool) {
	fields := md.Fields()
	if fields.Len() != 2 {
		return nil, nil, false
	}
	for i := range 2 {
		fd := fields.Get(i)
		switch {
		case fd.Cardinality() == protoreflect.Repeated:
		case fd.Kind() == protoreflect.EnumKind:
			name = fd
		case fd.Kind() == protoreflect.Uint32Kind:
			count = fd
		}
	}
	return name, count, name != nil && count != nil
}

func walkValue(fd protoreflect.FieldDescriptor, v protoreflect.Value, path string, emit func(string, uint32)) {
	switch kindOf(fd) {
	case leaf:
		emit(path, uint32(v.Uint()))
	case pair:
		name, count, _ := pairFields(fd.Message())
		list := v.List()
		for i := range list.Len() {
			m := list.Get(i).Message()
			n := m.Get(name).Enum()
			if name.Enum().Values().ByNumber(n) == nil {
				continue
			}
			emit(join(path, ValueName(name.Enum(), n)), uint32(m.Get(count).Uint()))
		}
	case keyed:
		v.Map().Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
			if key := k.Value(); isMapKeyInRange(key) {
				emit(join(path, k.String()), uint32(v.Uint()))
			}
			return true
		})
	case numbers:
		list := v.List()
		n := map[uint64]uint32{}
		for i := range list.Len() {
			if x := list.Get(i); isMapKeyInRange(x) {
				n[x.Uint()]++
			}
		}
		for x, c := range n {
			emit(join(path, strconv.FormatUint(x, 10)), c)
		}
	case message:
		v.Message().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
			walkValue(fd, v, join(path, string(fd.Name())), emit)
			return true
		})
	}
}

func walkDescriptor(fd protoreflect.FieldDescriptor, path string, seen map[protoreflect.FullName]bool, emit func(string) bool) bool {
	switch kindOf(fd) {
	case leaf:
		return emit(path)
	case pair:
		name, _, _ := pairFields(fd.Message())
		values := name.Enum().Values()
		for i := range values.Len() {
			if n := values.Get(i).Number(); n != 0 && !emit(join(path, ValueName(name.Enum(), n))) {
				return false
			}
		}
	case message:
		md := fd.Message()
		if seen[md.FullName()] {
			return true
		}
		seen[md.FullName()] = true
		defer delete(seen, md.FullName())
		fields := md.Fields()
		for i := range fields.Len() {
			child := fields.Get(i)
			if !walkDescriptor(child, join(path, string(child.Name())), seen, emit) {
				return false
			}
		}
	}
	return true
}

func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

func ValueName(enum protoreflect.EnumDescriptor, n protoreflect.EnumNumber) string {
	v := enum.Values().ByNumber(n)
	if v == nil {
		return strconv.Itoa(int(n))
	}
	name := string(v.Name())
	if short, ok := strings.CutPrefix(name, UpperSnake(string(enum.Name()))+"_"); ok && short != "" {
		return short
	}
	return name
}

func UpperSnake(name string) string {
	r := []rune(strings.Trim(name, "_"))
	var out []rune
	for i, c := range r {
		if i > 0 && isUpper(c) && out[len(out)-1] != '_' {
			lowerNext := i+1 < len(r) && isLower(r[i+1])
			if lowerNext || isLower(r[i-1]) {
				out = append(out, '_')
			}
		}
		out = append(out, unicode.ToUpper(c))
	}
	return string(out)
}

func isUpper(c rune) bool { return 'A' <= c && c <= 'Z' }
func isLower(c rune) bool { return 'a' <= c && c <= 'z' }
