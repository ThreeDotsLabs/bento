package perf

import (
	"io"
	"runtime/trace"
	"time"
)

const (
	flightAge   = 10 * time.Second
	flightBytes = 32 << 20
)

func StartFlightRecorder() (write func(io.Writer) error, stop func()) {
	fr := trace.NewFlightRecorder(trace.FlightRecorderConfig{MinAge: flightAge, MaxBytes: flightBytes})
	if err := fr.Start(); err != nil {
		return nil, func() {}
	}
	return func(w io.Writer) error {
		_, err := fr.WriteTo(w)
		return err
	}, fr.Stop
}
