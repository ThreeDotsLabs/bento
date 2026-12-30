package analytics

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	idFile               = "id"
	firstFile            = "first"
	onboardingFile       = "onboarding"
	demoFile             = "demo"
	timesPullRequestFile = "times-first-pull-request"
	dailyFile            = "daily"
	pendingFile          = "pending"
	queueDir             = "queue"
	recordDir            = "reports"
)

const keepFor = 7 * 24 * time.Hour

type store struct {
	fs  files.FS
	dir string
}

func (s store) path(name ...string) string {
	return filepath.Join(append([]string{s.dir}, name...)...)
}

func (s store) write(name string, data []byte) error {
	p := s.path(name)
	if err := s.fs.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".new"
	if err := s.fs.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return s.fs.Rename(tmp, p)
}

func (s store) read(name string) (data []byte, ok bool, err error) {
	data, err = s.fs.ReadFile(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return data, err == nil, err
}

func (s store) remove(name string) error {
	err := s.fs.Remove(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (s store) removeAll() error {
	return s.fs.RemoveAll(s.dir)
}

type keptState struct {
	id               []byte
	first            time.Time
	firstNow         bool
	ever             *reportpb.Onboarding
	demo             time.Duration
	timesPullRequest bool
	recent           []Made
}

func (s store) kept(now time.Time) (keptState, error) {
	k := keptState{ever: &reportpb.Onboarding{}}
	var err error
	if k.id, err = s.id(); err != nil {
		return k, err
	}
	if k.first, err = s.firstDay(now); err != nil {
		return k, err
	}
	k.firstNow = k.first.Equal(now)
	if err := s.message(onboardingFile, k.ever); err != nil {
		return k, err
	}
	if k.demo, err = s.demoTime(); err != nil {
		return k, err
	}
	if _, k.timesPullRequest, err = s.read(timesPullRequestFile); err != nil {
		return k, err
	}
	k.recent, err = s.recorded(recentKept)
	return k, err
}

func (s store) firstDay(now time.Time) (time.Time, error) {
	first, ok, err := s.timeIn(firstFile)
	if err != nil || ok {
		return first, err
	}
	return now, s.setTime(firstFile, now)
}

func (s store) demoTime() (time.Duration, error) {
	data, ok, err := s.read(demoFile)
	if err != nil || !ok {
		return 0, err
	}
	d, err := time.ParseDuration(strings.TrimSpace(string(data)))
	if err != nil {
		return 0, fmt.Errorf("%s: %w", s.path(demoFile), err)
	}
	return d, nil
}

func (s store) id() ([]byte, error) {
	data, ok, err := s.read(idFile)
	if err != nil {
		return nil, err
	}
	if ok && len(data) == 16 {
		return data, nil
	}
	data = make([]byte, 16)
	rand.Read(data)
	data[6] = data[6]&0x0f | 0x40
	data[8] = data[8]&0x3f | 0x80
	return data, s.write(idFile, data)
}

func (s store) timeIn(name string) (time.Time, bool, error) {
	data, ok, err := s.read(name)
	if err != nil || !ok {
		return time.Time{}, false, err
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	if err != nil {
		return time.Time{}, false, fmt.Errorf("%s: %w", s.path(name), err)
	}
	return t, true, nil
}

func (s store) setTime(name string, t time.Time) error {
	return s.write(name, []byte(t.UTC().Format(time.RFC3339)+"\n"))
}

func (s store) message(name string, m proto.Message) error {
	data, ok, err := s.read(name)
	if err != nil || !ok {
		return err
	}
	if err := proto.Unmarshal(data, m); err != nil {
		return fmt.Errorf("%s: %w", s.path(name), err)
	}
	return nil
}

func (s store) setMessage(name string, m proto.Message) error {
	data, err := proto.Marshal(m)
	if err != nil {
		return err
	}
	return s.write(name, data)
}

func queued(rep *reportpb.Report) string {
	return fmt.Sprintf("%020d-%016x-%d"+sentExt, rep.GetSentAt().AsTime().UnixNano(), rep.GetLaunchId(), rep.GetPart())
}

func (s store) queue() ([]string, error) {
	entries, err := s.fs.ReadDir(s.path(queueDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), sentExt) {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names, nil
}

const claimExt = ".sending"

const claimStale = 10 * time.Minute

func (s store) claim(name string, now time.Time) (claimed string, ok bool) {
	claimed = filepath.Join(queueDir, name+"~"+strconv.FormatInt(now.UnixNano(), 10)+claimExt)
	if err := s.fs.Rename(s.path(queueDir, name), s.path(claimed)); err != nil {
		return "", false
	}
	return claimed, true
}

func (s store) unclaim(claimed, name string) error {
	return s.fs.Rename(s.path(claimed), s.path(queueDir, name))
}

func (s store) requeueStale(now time.Time) error {
	entries, err := s.fs.ReadDir(s.path(queueDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		rest, ok := strings.CutSuffix(e.Name(), claimExt)
		if !ok {
			continue
		}
		i := strings.LastIndex(rest, "~")
		if i < 0 {
			continue
		}
		nanos, err := strconv.ParseInt(rest[i+1:], 10, 64)
		if err != nil || now.Sub(time.Unix(0, nanos)) < claimStale {
			continue
		}
		_ = s.unclaim(filepath.Join(queueDir, e.Name()), rest[:i])
	}
	return nil
}

func queuedAt(name string) time.Time {
	nanos, _, _ := strings.Cut(name, "-")
	n, err := strconv.ParseInt(nanos, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(0, n)
}

func (s store) record(rep *reportpb.Report, text string) error {
	at := rep.GetSentAt().AsTime().UTC()
	name := filepath.Join(recordDir, at.Format(time.DateOnly), fmt.Sprintf("%s-%016x-%d", at.Format("150405"), rep.GetLaunchId(), rep.GetPart()))
	if err := s.setMessage(name+sentExt, rep); err != nil {
		return err
	}
	return s.write(name+".txt", []byte(text))
}

const sentExt = ".binpb"

func (s store) forget(now time.Time) error {
	days, err := s.fs.ReadDir(s.path(recordDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range days {
		day, err := time.Parse(time.DateOnly, d.Name())
		if err == nil && now.Sub(day) > keepFor+24*time.Hour {
			if err := s.fs.RemoveAll(s.path(recordDir, d.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s store) recorded(n int) ([]Made, error) {
	days, err := s.fs.ReadDir(s.path(recordDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Made
	for _, d := range slices.Backward(days) {
		reports, err := s.fs.ReadDir(s.path(recordDir, d.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range slices.Backward(reports) {
			if !strings.HasSuffix(f.Name(), sentExt) {
				continue
			}
			data, err := s.fs.ReadFile(s.path(recordDir, d.Name(), f.Name()))
			if err != nil {
				return nil, err
			}
			var rep reportpb.Report
			if err := proto.Unmarshal(data, &rep); err != nil {
				continue
			}
			out = append(out, made(&rep))
			if len(out) == n {
				return out, nil
			}
		}
	}
	return out, nil
}
