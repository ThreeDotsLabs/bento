package docker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

var _ sandbox.Monitor = (*Client)(nil)

func (d *Client) Stats(ctx context.Context, id string, each func(sandbox.ContainerStats)) error {
	res, err := d.c.ContainerStats(ctx, id, client.ContainerStatsOptions{Stream: true})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	dec := json.NewDecoder(res.Body)
	for {
		var s container.StatsResponse
		if err := dec.Decode(&s); err != nil {
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		}
		each(statsOf(s))
	}
}

func statsOf(s container.StatsResponse) sandbox.ContainerStats {
	out := sandbox.ContainerStats{
		Read:        s.Read,
		CPU:         time.Duration(s.CPUStats.CPUUsage.TotalUsage),
		Memory:      s.MemoryStats.Usage,
		MemoryLimit: s.MemoryStats.Limit,
		Pids:        s.PidsStats.Current,
		PidsLimit:   s.PidsStats.Limit,
		Periods:     s.CPUStats.ThrottlingData.Periods,
		Throttled:   s.CPUStats.ThrottlingData.ThrottledPeriods,
	}
	if own := OwnMemory(s.MemoryStats.Usage, s.MemoryStats.Stats); own > 0 {
		out.Memory = uint64(own)
	}
	for _, n := range s.Networks {
		out.NetRx += n.RxBytes
		out.NetTx += n.TxBytes
	}
	for _, e := range s.BlkioStats.IoServiceBytesRecursive {
		switch strings.ToLower(e.Op) {
		case "read":
			out.DiskRead += e.Value
		case "write":
			out.DiskWrite += e.Value
		}
	}
	return out
}

func (d *Client) Top(ctx context.Context, id string) ([]sandbox.Proc, error) {
	res, err := d.c.ContainerTop(ctx, id, client.ContainerTopOptions{Arguments: []string{"-eo", "pid,ppid,rss,time,comm"}})
	if err != nil {
		return nil, err
	}
	col := map[string]int{}
	for i, t := range res.Titles {
		col[strings.ToUpper(t)] = i
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			return row[i]
		}
		return ""
	}
	out := make([]sandbox.Proc, 0, len(res.Processes))
	for _, row := range res.Processes {
		p := sandbox.Proc{Name: get(row, "COMMAND")}
		p.Pid, _ = strconv.Atoi(get(row, "PID"))
		p.Parent, _ = strconv.Atoi(get(row, "PPID"))
		if kb, err := strconv.ParseUint(get(row, "RSS"), 10, 64); err == nil {
			p.RSS = kb << 10
		}
		p.CPU = psTime(get(row, "TIME"))
		out = append(out, p)
	}
	return out, nil
}

var _ sandbox.ProcessLister = (*Client)(nil)

func (d *Client) Running(ctx context.Context, id string) ([]sandbox.RunningProc, error) {
	res, err := d.c.ContainerTop(ctx, id, client.ContainerTopOptions{Arguments: []string{"-eo", "pid,ppid,etime,args"}})
	if err != nil {
		return nil, err
	}
	return runningRows(res.Titles, res.Processes, time.Now()), nil
}

func runningRows(titles []string, rows [][]string, now time.Time) []sandbox.RunningProc {
	col := map[string]int{}
	for i, t := range titles {
		col[strings.ToUpper(t)] = i
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			return row[i]
		}
		return ""
	}
	args := "COMMAND"
	if _, ok := col["ARGS"]; ok {
		args = "ARGS"
	}
	out := make([]sandbox.RunningProc, 0, len(rows))
	for _, row := range rows {
		p := sandbox.RunningProc{Args: get(row, args)}
		p.Pid, _ = strconv.Atoi(get(row, "PID"))
		p.Parent, _ = strconv.Atoi(get(row, "PPID"))
		p.Started = now.Add(-psTime(get(row, "ELAPSED")))
		out = append(out, p)
	}
	return out
}

func psTime(s string) time.Duration {
	days := 0
	if d, rest, ok := strings.Cut(s, "-"); ok {
		days, _ = strconv.Atoi(d)
		s = rest
	}
	parts := strings.Split(s, ":")
	var total time.Duration
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0
		}
		total = total*60 + time.Duration(n)
	}
	return (total + time.Duration(days)*24*3600) * time.Second
}

func (d *Client) Events(ctx context.Context, labels map[string]string, each func(sandbox.ContainerEvent)) error {
	f := client.Filters{}
	f.Add("type", "container")
	for k, v := range labels {
		f.Add("label", k+"="+v)
	}
	res := d.c.Events(ctx, client.EventsListOptions{Filters: f})
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-res.Err:
			if errors.Is(err, io.EOF) || ctx.Err() != nil {
				return nil
			}
			return err
		case m := <-res.Messages:
			ev := sandbox.ContainerEvent{
				At: time.Unix(0, m.TimeNano), Action: string(m.Action), ID: m.Actor.ID,
				Labels: m.Actor.Attributes, ExitCode: m.Actor.Attributes["exitCode"],
			}
			each(ev)
		}
	}
}

func (d *Client) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	_, err := d.c.Ping(ctx, client.PingOptions{})
	return time.Since(start), err
}
