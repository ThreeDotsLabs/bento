package bq

import (
	"context"
	"errors"
	"fmt"

	"cloud.google.com/go/bigquery/storage/managedwriter"
	"cloud.google.com/go/bigquery/storage/managedwriter/adapt"
	"google.golang.org/protobuf/proto"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/rowpb"
)

const (
	ReportsTable = "reports"
	PathsTable   = "paths"
)

type Writer struct {
	client  *managedwriter.Client
	reports *managedwriter.ManagedStream
	paths   *managedwriter.ManagedStream
}

func New(ctx context.Context, project, dataset string) (*Writer, error) {
	client, err := managedwriter.NewClient(ctx, project)
	if err != nil {
		return nil, fmt.Errorf("connecting to BigQuery: %w", err)
	}
	reports, err := stream(ctx, client, project, dataset, ReportsTable, &rowpb.ReportRow{})
	if err != nil {
		client.Close()
		return nil, err
	}
	paths, err := stream(ctx, client, project, dataset, PathsTable, &rowpb.PathRow{})
	if err != nil {
		reports.Close()
		client.Close()
		return nil, err
	}
	return &Writer{client: client, reports: reports, paths: paths}, nil
}

func stream(ctx context.Context, client *managedwriter.Client, project, dataset, table string, row proto.Message) (*managedwriter.ManagedStream, error) {
	schema, err := adapt.NormalizeDescriptor(row.ProtoReflect().Descriptor())
	if err != nil {
		return nil, fmt.Errorf("describing the rows of %s: %w", table, err)
	}
	s, err := client.NewManagedStream(ctx,
		managedwriter.WithDestinationTable(managedwriter.TableParentFromParts(project, dataset, table)),
		managedwriter.WithType(managedwriter.DefaultStream),
		managedwriter.WithSchemaDescriptor(schema),
		managedwriter.EnableWriteRetries(true),
	)
	if err != nil {
		return nil, fmt.Errorf("opening the stream of %s: %w", table, err)
	}
	return s, nil
}

func (w *Writer) WriteReport(ctx context.Context, row *rowpb.ReportRow) error {
	return appendRows(ctx, w.reports, []*rowpb.ReportRow{row})
}

func (w *Writer) WritePaths(ctx context.Context, rows []*rowpb.PathRow) error {
	return appendRows(ctx, w.paths, rows)
}

func appendRows[M proto.Message](ctx context.Context, s *managedwriter.ManagedStream, rows []M) error {
	data := make([][]byte, len(rows))
	for i, r := range rows {
		b, err := proto.Marshal(r)
		if err != nil {
			return fmt.Errorf("marshalling a row: %w", err)
		}
		data[i] = b
	}
	result, err := s.AppendRows(ctx, data)
	if err != nil {
		return fmt.Errorf("appending to %s: %w", s.StreamName(), err)
	}
	if _, err := result.GetResult(ctx); err != nil {
		return fmt.Errorf("appending to %s: %w", s.StreamName(), err)
	}
	return nil
}

func (w *Writer) Close() error {
	return errors.Join(w.reports.Close(), w.paths.Close(), w.client.Close())
}
