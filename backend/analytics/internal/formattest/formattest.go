package formattest

import (
	_ "embed"
	"testing"

	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/format"
)

//go:embed testdata/format.binpb
var Binary []byte

func Format(t testing.TB) *format.Format {
	t.Helper()
	f, err := format.Parse(Binary)
	if err != nil {
		t.Fatalf("parsing testdata/format.binpb: %v", err)
	}
	return f
}

func Report(t testing.TB, text string) []byte {
	t.Helper()
	m := dynamicpb.NewMessage(Format(t).Report)
	if err := prototext.Unmarshal([]byte(text), m); err != nil {
		t.Fatalf("reading the report's text: %v", err)
	}
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		t.Fatalf("marshalling the report: %v", err)
	}
	return b
}

func Request(report []byte) []byte {
	b := protowire.AppendTag(nil, 1, protowire.BytesType)
	return protowire.AppendBytes(b, report)
}

const InstallID = `install_id: "\x00\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a\x0b\x0c\x0d\x0e\x0f"`

const InstallIDHex = "000102030405060708090a0b0c0d0e0f"
