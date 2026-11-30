package envelope

import (
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	fieldInstallID protowire.Number = 1
	fieldLaunchID  protowire.Number = 2
	fieldPart      protowire.Number = 3
	fieldSentAt    protowire.Number = 4
	fieldTrigger   protowire.Number = 5
	fieldVersion   protowire.Number = 6
	fieldOS        protowire.Number = 7
)

const InstallIDSize = 16

type Envelope struct {
	InstallID [InstallIDSize]byte
	LaunchID  uint64
	Part      uint32
	SentAt    time.Time
	Trigger   int32
	Version   Version
	OS        int32
}

type Version struct {
	Major, Minor, Patch uint32
	Local               bool
}

func (v Version) String() string {
	if v.Local {
		return "local"
	}
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

func (v Version) Plausible() bool {
	return v.Major <= 9 && v.Minor <= 999 && v.Patch <= 999
}

var ErrNoReport = errors.New("the request holds no report")

func Report(request []byte) ([]byte, error) {
	var report []byte
	found := false
	err := eachField(request, func(num protowire.Number, typ protowire.Type, value []byte) error {
		if num != 1 {
			return nil
		}
		if typ != protowire.BytesType {
			return fmt.Errorf("field 1 is wire type %d, want bytes", typ)
		}
		report, found = value, true
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the request: %w", err)
	}
	if !found {
		return nil, ErrNoReport
	}
	return report, nil
}

func Parse(report []byte) (Envelope, error) {
	var e Envelope
	hasInstallID := false
	err := eachField(report, func(num protowire.Number, typ protowire.Type, value []byte) error {
		switch num {
		case fieldInstallID:
			if typ != protowire.BytesType || len(value) != InstallIDSize {
				return fmt.Errorf("the install id is not %d bytes", InstallIDSize)
			}
			copy(e.InstallID[:], value)
			hasInstallID = true
		case fieldLaunchID:
			v, err := fixed64(typ, value)
			if err != nil {
				return fmt.Errorf("launch id: %w", err)
			}
			e.LaunchID = v
		case fieldPart:
			v, err := varint(typ, value)
			if err != nil {
				return fmt.Errorf("part: %w", err)
			}
			e.Part = uint32(v)
		case fieldSentAt:
			t, err := timestamp(typ, value)
			if err != nil {
				return fmt.Errorf("sent at: %w", err)
			}
			e.SentAt = t
		case fieldTrigger:
			v, err := varint(typ, value)
			if err != nil {
				return fmt.Errorf("trigger: %w", err)
			}
			e.Trigger = int32(v)
		case fieldVersion:
			v, err := version(typ, value)
			if err != nil {
				return fmt.Errorf("version: %w", err)
			}
			e.Version = v
		case fieldOS:
			v, err := varint(typ, value)
			if err != nil {
				return fmt.Errorf("os: %w", err)
			}
			e.OS = int32(v)
		}
		return nil
	})
	if err != nil {
		return Envelope{}, fmt.Errorf("reading the report: %w", err)
	}
	if !hasInstallID {
		return Envelope{}, errors.New("the report has no install id")
	}
	return e, nil
}

func eachField(b []byte, f func(protowire.Number, protowire.Type, []byte) error) error {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return protowire.ParseError(n)
		}
		b = b[n:]
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return fmt.Errorf("field %d: %w", num, protowire.ParseError(m))
		}
		value := b[:m]
		if typ == protowire.BytesType {
			v, _ := protowire.ConsumeBytes(value)
			value = v
		}
		if err := f(num, typ, value); err != nil {
			return err
		}
		b = b[m:]
	}
	return nil
}

func varint(typ protowire.Type, b []byte) (uint64, error) {
	if typ != protowire.VarintType {
		return 0, fmt.Errorf("wire type %d, want varint", typ)
	}
	v, _ := protowire.ConsumeVarint(b)
	return v, nil
}

func fixed64(typ protowire.Type, b []byte) (uint64, error) {
	if typ != protowire.Fixed64Type {
		return 0, fmt.Errorf("wire type %d, want fixed64", typ)
	}
	v, _ := protowire.ConsumeFixed64(b)
	return v, nil
}

func timestamp(typ protowire.Type, b []byte) (time.Time, error) {
	if typ != protowire.BytesType {
		return time.Time{}, fmt.Errorf("wire type %d, want a message", typ)
	}
	var seconds, nanos uint64
	err := eachField(b, func(num protowire.Number, typ protowire.Type, value []byte) error {
		var err error
		switch num {
		case 1:
			seconds, err = varint(typ, value)
		case 2:
			nanos, err = varint(typ, value)
		}
		return err
	})
	if err != nil {
		return time.Time{}, err
	}
	return time.Unix(int64(seconds), int64(int32(nanos))).UTC(), nil
}

func version(typ protowire.Type, b []byte) (Version, error) {
	if typ != protowire.BytesType {
		return Version{}, fmt.Errorf("wire type %d, want a message", typ)
	}
	var v Version
	err := eachField(b, func(num protowire.Number, typ protowire.Type, value []byte) error {
		if num < 1 || num > 4 {
			return nil
		}
		n, err := varint(typ, value)
		if err != nil {
			return err
		}
		switch num {
		case 1:
			v.Major = uint32(n)
		case 2:
			v.Minor = uint32(n)
		case 3:
			v.Patch = uint32(n)
		case 4:
			v.Local = n != 0
		}
		return nil
	})
	return v, err
}

var (
	Triggers = map[int32]string{
		1: "TRIGGER_DAILY",
		2: "TRIGGER_QUIT",
		3: "TRIGGER_FAILURE",
		4: "TRIGGER_ONBOARDING_DONE",
		5: "TRIGGER_UNEXPECTED_QUIT",
	}
	Systems = map[int32]string{
		1: "OPERATING_SYSTEM_MACOS",
		2: "OPERATING_SYSTEM_LINUX",
		3: "OPERATING_SYSTEM_WINDOWS",
	}
)
