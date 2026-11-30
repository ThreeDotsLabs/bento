package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/format"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/views"
)

func main() {
	dataset := flag.String("dataset", "bento_reports", "the dataset of the reports table and the views")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: bento-views [-dataset name] [report-format.binpb]\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(flag.Arg(0), *dataset); err != nil {
		fmt.Fprintln(os.Stderr, "bento-views:", err)
		os.Exit(1)
	}
}

func run(path, dataset string) error {
	var b []byte
	var err error
	if path == "" || path == "-" {
		b, err = io.ReadAll(os.Stdin)
	} else {
		b, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}
	f, err := format.Parse(b)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(os.Stdout)
	if err := views.Write(w, f.Report, dataset); err != nil {
		return err
	}
	return w.Flush()
}
