package bq_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"cloud.google.com/go/bigquery/storage/managedwriter/adapt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/rowpb"
)

func TestRows_HaveTheColumnsOfTheSchema(t *testing.T) {
	for table, row := range map[string]proto.Message{
		"reports": &rowpb.ReportRow{},
		"paths":   &rowpb.PathRow{},
	} {
		t.Run(table, func(t *testing.T) {
			d, err := adapt.NormalizeDescriptor(row.ProtoReflect().Descriptor())
			require.NoError(t, err)

			assertColumns(t, schemaOf(t, table), d)
		})
	}
}

type column struct {
	Name   string   `json:"name"`
	Type   string   `json:"type"`
	Mode   string   `json:"mode"`
	Fields []column `json:"fields"`
}

func schemaOf(t *testing.T, table string) []column {
	t.Helper()
	data, err := os.ReadFile("../../deploy/schema/" + table + ".json")
	require.NoError(t, err)
	var cols []column
	require.NoError(t, json.Unmarshal(data, &cols))
	require.NotEmpty(t, cols)
	return cols
}

var writeType = map[string]descriptorpb.FieldDescriptorProto_Type{
	"DATE":      descriptorpb.FieldDescriptorProto_TYPE_INT32,
	"TIMESTAMP": descriptorpb.FieldDescriptorProto_TYPE_INT64,
	"INT64":     descriptorpb.FieldDescriptorProto_TYPE_INT64,
	"STRING":    descriptorpb.FieldDescriptorProto_TYPE_STRING,
	"JSON":      descriptorpb.FieldDescriptorProto_TYPE_STRING,
	"BYTES":     descriptorpb.FieldDescriptorProto_TYPE_BYTES,
	"RECORD":    descriptorpb.FieldDescriptorProto_TYPE_MESSAGE,
}

func assertColumns(t *testing.T, cols []column, d *descriptorpb.DescriptorProto) {
	t.Helper()
	var want, got []string
	for _, c := range cols {
		want = append(want, c.Name)
	}
	for _, f := range d.GetField() {
		got = append(got, f.GetName())
	}
	require.Equal(t, want, got, "the row's fields are the table's columns, in order")
	for i, c := range cols {
		f := d.GetField()[i]
		wt, ok := writeType[c.Type]
		require.True(t, ok, "column %s: a %s the test doesn't know", c.Name, c.Type)
		assert.Equal(t, wt, f.GetType(), "column %s is a %s", c.Name, c.Type)
		assert.Equal(t, c.Mode == "REPEATED", f.GetLabel() == descriptorpb.FieldDescriptorProto_LABEL_REPEATED, "column %s's mode %q", c.Name, c.Mode)
		if c.Type == "RECORD" {
			nested := slices.IndexFunc(d.GetNestedType(), func(n *descriptorpb.DescriptorProto) bool {
				return n.GetName() == f.GetTypeName()
			})
			require.GreaterOrEqual(t, nested, 0, "column %s's message", c.Name)
			assertColumns(t, c.Fields, d.GetNestedType()[nested])
		}
	}
}
