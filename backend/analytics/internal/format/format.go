package format

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

const ReportName protoreflect.FullName = "bento.reports.v1.Report"

type Format struct {
	Report protoreflect.MessageDescriptor
}

func Parse(b []byte) (*Format, error) {
	var set descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(b, &set); err != nil {
		return nil, fmt.Errorf("reading the descriptor set: %w", err)
	}
	files, err := protodesc.NewFiles(&set)
	if err != nil {
		return nil, fmt.Errorf("resolving the descriptor set: %w", err)
	}
	d, err := files.FindDescriptorByName(ReportName)
	if err != nil {
		return nil, fmt.Errorf("finding %s: %w", ReportName, err)
	}
	report, ok := d.(protoreflect.MessageDescriptor)
	if !ok {
		return nil, fmt.Errorf("%s is not a message", ReportName)
	}
	return &Format{Report: report}, nil
}
