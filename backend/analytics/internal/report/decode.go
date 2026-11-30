package report

import (
	"errors"
	"fmt"
	"strconv"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

type Decoded struct {
	Raw      []byte
	JSON     []byte
	Counters []Counter
	Trigger  string
	OS       string
}

const (
	fieldTrigger protoreflect.FieldNumber = 5
	fieldOS      protoreflect.FieldNumber = 7
)

const (
	MaxEntries  = 256
	MaxCounters = 1024
	MaxJSON     = 32 << 10
)

var ErrTooLarge = errors.New("the report holds more than any bento sends")

func Decode(desc protoreflect.MessageDescriptor, raw []byte) (Decoded, error) {
	m := dynamicpb.NewMessage(desc)
	if err := (proto.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, m); err != nil {
		return Decoded{}, fmt.Errorf("decoding the report: %w", err)
	}
	if err := withinEntries(m); err != nil {
		return Decoded{}, err
	}
	counters := Counters(m)
	if len(counters) > MaxCounters {
		return Decoded{}, fmt.Errorf("%d counters: %w", len(counters), ErrTooLarge)
	}
	js, err := keptJSON(m)
	if err != nil {
		return Decoded{}, err
	}
	if len(js) > MaxJSON {
		return Decoded{}, fmt.Errorf("%d bytes of JSON: %w", len(js), ErrTooLarge)
	}
	known, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		return Decoded{}, fmt.Errorf("marshalling the report again: %w", err)
	}
	return Decoded{
		Raw:      known,
		JSON:     js,
		Counters: counters,
		Trigger:  enumName(m, fieldTrigger),
		OS:       enumName(m, fieldOS),
	}, nil
}

func withinEntries(m protoreflect.Message) error {
	var err error
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsList():
			l := v.List()
			if l.Len() > MaxEntries {
				err = fmt.Errorf("%s holds %d: %w", fd.Name(), l.Len(), ErrTooLarge)
				break
			}
			if fd.Kind() == protoreflect.MessageKind {
				for i := 0; i < l.Len() && err == nil; i++ {
					err = withinEntries(l.Get(i).Message())
				}
			}
		case fd.IsMap():
			mp := v.Map()
			if mp.Len() > MaxEntries {
				err = fmt.Errorf("%s holds %d: %w", fd.Name(), mp.Len(), ErrTooLarge)
				break
			}
			if fd.MapValue().Kind() == protoreflect.MessageKind {
				mp.Range(func(_ protoreflect.MapKey, v protoreflect.Value) bool {
					err = withinEntries(v.Message())
					return err == nil
				})
			}
		case fd.Kind() == protoreflect.MessageKind:
			err = withinEntries(v.Message())
		}
		return err == nil
	})
	return err
}

func keptJSON(m protoreflect.Message) ([]byte, error) {
	kept := m.New()
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.Number() >= FirstKept && fd.Number() < FirstCounter {
			kept.Set(fd, v)
		}
		return true
	})
	if isEmpty(kept) {
		return nil, nil
	}
	js, err := protojson.MarshalOptions{UseProtoNames: true}.Marshal(kept.Interface())
	if err != nil {
		return nil, fmt.Errorf("writing the report's JSON: %w", err)
	}
	return js, nil
}

func isEmpty(m protoreflect.Message) bool {
	empty := true
	m.Range(func(protoreflect.FieldDescriptor, protoreflect.Value) bool {
		empty = false
		return false
	})
	return empty
}

func enumName(m protoreflect.Message, num protoreflect.FieldNumber) string {
	fd := m.Descriptor().Fields().ByNumber(num)
	if fd == nil || fd.Kind() != protoreflect.EnumKind || fd.IsList() {
		return ""
	}
	n := m.Get(fd).Enum()
	if v := fd.Enum().Values().ByNumber(n); v != nil {
		return string(v.Name())
	}
	return strconv.Itoa(int(n))
}
