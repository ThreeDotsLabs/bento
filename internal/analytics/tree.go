package analytics

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func fill(m protoreflect.Message) {
	fields := m.Descriptor().Fields()
	for i := range fields.Len() {
		switch fd := fields.Get(i); {
		case isMessage(fd):
			fill(m.Mutable(fd).Message())
		case fd.IsMap():
			m.Mutable(fd)
		}
	}
}

func prune(m protoreflect.Message) (empty bool) {
	var hollow []protoreflect.FieldDescriptor
	empty = true
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if isMessage(fd) && prune(v.Message()) {
			hollow = append(hollow, fd)
		} else {
			empty = false
		}
		return true
	})
	for _, fd := range hollow {
		m.Clear(fd)
	}
	return empty
}

func add(dst, src protoreflect.Message) {
	src.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case isMessage(fd):
			add(dst.Mutable(fd).Message(), v.Message())
		case fd.IsMap():
			to := dst.Mutable(fd).Map()
			v.Map().Range(func(k protoreflect.MapKey, v protoreflect.Value) bool {
				switch {
				case fd.MapValue().Kind() == protoreflect.MessageKind:
					add(to.Mutable(k).Message(), v.Message())
				case to.Has(k):
					to.Set(k, sum(fd.MapValue(), to.Get(k), v))
				default:
					to.Set(k, v)
				}
				return true
			})
		case fd.IsList():
			to := dst.Mutable(fd).List()
			for i := range v.List().Len() {
				e := v.List().Get(i)
				if fd.Kind() == protoreflect.MessageKind {
					e = protoreflect.ValueOfMessage(proto.Clone(e.Message().Interface()).ProtoReflect())
				}
				to.Append(e)
			}
		default:
			dst.Set(fd, sum(fd, dst.Get(fd), v))
		}
		return true
	})
}

func sum(fd protoreflect.FieldDescriptor, a, b protoreflect.Value) protoreflect.Value {
	switch fd.Kind() {
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		return protoreflect.ValueOfUint32(uint32(a.Uint()) + uint32(b.Uint()))
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return protoreflect.ValueOfUint64(a.Uint() + b.Uint())
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		return protoreflect.ValueOfInt32(int32(a.Int()) + int32(b.Int()))
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return protoreflect.ValueOfInt64(a.Int() + b.Int())
	}
	return b
}

func isMessage(fd protoreflect.FieldDescriptor) bool {
	return fd.Kind() == protoreflect.MessageKind && !fd.IsList() && !fd.IsMap()
}
