package core

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const (
	RemEnvUpdateKind      = "remote-environment-update"
	RemEnvUpdateOfferKind = "remote-environment-update-offer"
)

const (
	RemEnvUpdateSend  = "send"
	RemEnvUpdateCheck = "check"
	RemEnvUpdateHand  = "hand-over"
)

type RemEnvUpdateRun struct {
	RemEnvID        ID
	Name            string
	From, To        uint64
	OtherBuild      bool
	Agents          int
	HandsOver       bool
	Streaming       []string
	StreamingOthers int
	Waits           bool
	said            string
	Started         time.Time
	Steps           []ProgressStep
	sendRate        *CountRate
}

func NewRemEnvUpdateRun(remEnvID ID, name string, from, to uint64, otherBuild bool, agents int, handsOver bool, now time.Time) RemEnvUpdateRun {
	r := RemEnvUpdateRun{RemEnvID: remEnvID, Name: name, From: from, To: to, OtherBuild: otherBuild, Agents: agents, HandsOver: handsOver, Started: now}
	r.Steps = []ProgressStep{{Kind: RemEnvUpdateSend}, {Kind: RemEnvUpdateCheck}, {Kind: RemEnvUpdateHand}}
	for i := range r.Steps {
		r.name(i)
	}
	r.begin(RemEnvUpdateSend, now)
	return r
}

func (r *RemEnvUpdateRun) Sent(s remenv.Sent, at time.Time) {
	switch {
	case s.SettingUp:
		r.begin(RemEnvUpdateHand, at)
	case s.Checking:
		r.begin(RemEnvUpdateCheck, at)
	default:
		i := r.step(RemEnvUpdateSend)
		if i < 0 || r.Steps[i].State != StepNow || s.Total <= 0 {
			return
		}
		r.Steps[i].Sub = remenv.MBOf(s.Sent, s.Total)
		r.Steps[i].Percent = int(s.Sent * 100 / s.Total)
		if r.sendRate == nil {
			r.sendRate = &CountRate{}
		}
		r.sendRate.Count(&r.Steps[i].Count, s.Sent, s.Total, WaitBytes, at)
		r.Steps[i].Spoke = at
		r.name(i)
	}
}

func (r *RemEnvUpdateRun) SetUsual(usual UsualOf) {
	for i := range r.Steps {
		r.Steps[i].Typical, r.Steps[i].Forecast = usual(r.Steps[i].Kind)
	}
}

func (r RemEnvUpdateRun) Took() map[string]time.Duration { return stepsTook(r.Steps) }

func (r RemEnvUpdateRun) Live() remenv.Chore {
	for _, s := range r.Steps {
		if s.State != StepNow {
			continue
		}
		out := remenv.Chore{Since: s.Start, Typical: s.Typical, Forecast: s.Forecast}
		switch s.Kind {
		case RemEnvUpdateSend:
			out.Who = "This Mac is sending bento's server to " + r.Name + " over ssh"
			out.Done, out.Total, out.Rate, out.Moved = s.Count.Done, s.Count.Total, s.Count.Rate, s.Count.Moved
		case RemEnvUpdateCheck:
			out.Who = r.Name + " is checking its SHA-256"
		case RemEnvUpdateHand:
			out.Who, out.Line = r.Name+" is starting "+r.what(), s.Sub
			if r.HandsOver {
				out.Who = "bento's server on " + r.Name + " is handing over to " + r.what()
			}
		}
		return out
	}
	return remenv.Chore{}
}

func (r *RemEnvUpdateRun) begin(kind string, at time.Time) {
	i := r.step(kind)
	if i < 0 || r.Steps[i].State != StepTodo {
		return
	}
	for j := 0; j < i; j++ {
		if r.Steps[j].State == StepNow || r.Steps[j].State == StepTodo {
			r.end(j, StepDone, at)
		}
	}
	r.Steps[i].State, r.Steps[i].Start, r.Steps[i].Spoke = StepNow, at, at
	r.name(i)
}

func (r *RemEnvUpdateRun) end(i int, state StepState, at time.Time) {
	r.Steps[i].State, r.Steps[i].End, r.Steps[i].Percent = state, at, 0
	if r.Steps[i].Start.IsZero() {
		r.Steps[i].Start = at
	}
	r.name(i)
}

func (r *RemEnvUpdateRun) step(kind string) int {
	for i, s := range r.Steps {
		if s.Kind == kind {
			return i
		}
	}
	return -1
}

func (r RemEnvUpdateRun) what() string {
	if r.OtherBuild {
		return fmt.Sprintf("the other build of revision %d", r.To)
	}
	return fmt.Sprintf("revision %d", r.To)
}

func (r *RemEnvUpdateRun) name(i int) {
	s := &r.Steps[i]
	done := s.State == StepDone
	switch s.Kind {
	case RemEnvUpdateSend:
		s.Name = "Sending bento's server to " + r.Name
		if done {
			s.Name = "Sent bento's server to " + r.Name
		}
	case RemEnvUpdateCheck:
		s.Name = "Checking its SHA-256 on " + r.Name
		if done {
			s.Name = "Checked its SHA-256 on " + r.Name
		}
	case RemEnvUpdateHand:
		if r.Waits && !done {
			s.Name, s.Sub = "Waiting to hand over to "+r.what(), ""
			s.Typical, s.Forecast = 0, 0
			return
		}
		switch {
		case r.HandsOver && done:
			s.Name = "Handed over to " + r.what()
		case r.HandsOver:
			s.Name = "Handing over to " + r.what()
		case done:
			s.Name = "Started " + r.what()
		default:
			s.Name = "Starting " + r.what()
		}
		s.Sub = r.agentsWords(done)
		if r.HandsOver && s.State == StepNow {
			wait := fmt.Sprintf("waits up to %d s for the answers coming in now", int(remenv.HandOverAnswerWait/time.Second))
			s.Sub = strings.TrimSuffix(wait+" · "+s.Sub, " · ")
		}
	}
}

func (r RemEnvUpdateRun) agentsWords(done bool) string {
	if r.Agents == 0 {
		return ""
	}
	n := fmt.Sprintf("%d agents", r.Agents)
	if r.Agents == 1 {
		n = "1 agent"
	}
	switch {
	case r.HandsOver && done:
		return n + " kept working"
	case r.HandsOver && r.Agents == 1:
		return n + " keeps working"
	case r.HandsOver:
		return n + " keep working"
	case done:
		return n + " started again"
	case r.Agents == 1:
		return n + " starts again"
	}
	return n + " start again"
}

const RemEnvUpdateWaitFor = 30 * time.Minute

func (r *RemEnvUpdateRun) Waiting(refused error, at time.Time) Notice {
	r.begin(RemEnvUpdateHand, at)
	r.Waits, r.said = true, refused.Error()
	r.name(r.step(RemEnvUpdateHand))
	n := r.Running()
	n.Body = "Waiting for " + r.waitedFor() + " to finish their answers, then it hands over. Up to " + roundedTook(RemEnvUpdateWaitFor) + "; revision " + fmt.Sprint(r.From) + " serves on meanwhile."
	n.Progress.Output = r.said
	n.Progress.Cancel = StopRemEnvUpdateWait{ID: r.RemEnvID}
	n.Progress.CancelLabel = "Stop Waiting"
	n.Progress.BodyWhileRunning = true
	return n
}

func (r *RemEnvUpdateRun) StillWaiting(at time.Time) Notice {
	return r.Waiting(errors.New(r.said), at)
}

func (r *RemEnvUpdateRun) WaitedOut(at time.Time) Notice {
	n := r.endWait(at)
	n.Body = r.waitedFor() + " worked through " + roundedTook(RemEnvUpdateWaitFor) + "; revision " + fmt.Sprint(r.From) + " serves on."
	return n
}

func (r *RemEnvUpdateRun) SleptThrough(at time.Time) Notice {
	n := r.endWait(at)
	n.Body = "This Mac slept while it waited for the agents; revision " + fmt.Sprint(r.From) + " serves on."
	return n
}

func (r *RemEnvUpdateRun) endWait(at time.Time) Notice {
	r.Waits = false
	n := r.Failed(errors.New(cmp.Or(r.said, "the agents were still getting answers")), false, at)
	return n
}

func (r RemEnvUpdateRun) waitedFor() string {
	if len(r.Streaming) == 0 {
		return fmt.Sprintf("%d agents", r.StreamingOthers)
	}
	return joinAnd(r.streamingNames())
}

func (r RemEnvUpdateRun) streamingNames() []string {
	var names []string
	shown := min(len(r.Streaming), sentenceNames)
	for _, t := range r.Streaming[:shown] {
		names = append(names, "“"+t+"”")
	}
	if more := len(r.Streaming) - shown + r.StreamingOthers; more > 0 {
		names = append(names, fmt.Sprintf("%d more", more))
	}
	return names
}

func joinAnd(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (r RemEnvUpdateRun) Doing() string {
	if r.Waits {
		return "Waiting for " + r.waitedFor() + " to finish their answers…"
	}
	for _, s := range r.Steps {
		if s.State == StepNow {
			if s.Sub != "" {
				return s.Name + "… " + s.Sub
			}
			return s.Name + "…"
		}
	}
	return ""
}

func (r RemEnvUpdateRun) Running() Notice {
	return Notice{
		Kind: RemEnvUpdateKind, RemEnvID: r.RemEnvID, RemEnvName: r.Name, RemEnvAgents: r.Agents, Info: true,
		Title:    "Updating bento's server on " + r.Name,
		Progress: &NoticeProgress{Running: true, Steps: append([]ProgressStep(nil), r.Steps...), Started: r.Started},
	}
}

func (r *RemEnvUpdateRun) Done(handed bool, at time.Time) Notice {
	r.HandsOver = handed
	r.finish(StepDone, at)
	body := fmt.Sprintf("Revision %d runs there now", r.To)
	if r.OtherBuild {
		body = fmt.Sprintf("The other build of revision %d runs there now", r.To)
	}
	body += ", updated in " + roundedTook(at.Sub(r.Started)) + "."
	if w := r.agentsWords(true); w != "" {
		body += " " + upperFirst(w) + "."
	}
	return Notice{
		Kind: RemEnvUpdateKind, RemEnvID: r.RemEnvID, RemEnvName: r.Name, RemEnvAgents: r.Agents, Info: true,
		Title:    "bento's server on " + r.Name + " is updated",
		Body:     body,
		Progress: &NoticeProgress{Steps: append([]ProgressStep(nil), r.Steps...), Started: r.Started, Ended: at},
	}
}

func (r *RemEnvUpdateRun) Failed(err error, again bool, at time.Time) Notice {
	failed := r.current()
	r.finish(StepFailed, at)
	output := err.Error()
	var ce *remenv.ConnectError
	if errors.As(err, &ce) && ce.Output != "" {
		output = ce.Output
	}
	n := Notice{
		Kind: RemEnvUpdateKind, RemEnvID: r.RemEnvID, RemEnvName: r.Name, RemEnvAgents: r.Agents,
		Title:        "bento's server on " + r.Name + " wasn't updated",
		Body:         r.FailedWhy(failed, err, again),
		Open:         OpenRemEnv{ID: r.RemEnvID},
		OpenLabel:    "Open " + r.Name + "'s Page",
		Progress:     &NoticeProgress{Steps: append([]ProgressStep(nil), r.Steps...), Started: r.Started, Ended: at, Output: output},
		ActionsFirst: true,
	}
	if !again {
		n.Retry = UpdateRemEnv{ID: r.RemEnvID}
	}
	return n
}

func (r RemEnvUpdateRun) FailedWhy(step string, err error, again bool) string {
	if again {
		return "An agent is starting there. Update again in a minute."
	}
	var streaming *remenv.RefusedStreaming
	if errors.As(err, &streaming) {
		return r.streamingWhy(len(streaming.Terms))
	}
	if line := r.UnsentSaid(step, err); line != "" {
		return r.unsentWhy(line, err)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	line := strings.TrimSuffix(remenv.Line(first, remenv.MaxDetail), ".")
	switch step {
	case RemEnvUpdateSend:
		return "The upload stopped: " + line + ". Revision " + fmt.Sprint(r.From) + " serves on; nothing changed there."
	case RemEnvUpdateCheck:
		return "It didn't arrive whole: " + line + ". Revision " + fmt.Sprint(r.From) + " serves on; nothing changed there."
	}
	return "The hand-over stopped: " + line + "."
}

const pipeHolds = 128 << 10

func (r RemEnvUpdateRun) UnsentSaid(step string, err error) string {
	i := r.step(RemEnvUpdateSend)
	if step != RemEnvUpdateSend || i < 0 || r.Steps[i].Count.Done > pipeHolds {
		return ""
	}
	line, _ := remenv.NeverConnected(err)
	return line
}

func (r RemEnvUpdateRun) unsentWhy(line string, err error) string {
	why := remenv.SSHClause(line, r.Name)
	if _, refused := remenv.ReachWhy(err); refused {
		why = ReachRefusedTitle(r.Name)
	}
	tail := ". Revision " + fmt.Sprint(r.From) + " still runs there."
	if why == "" {
		return "ssh couldn't connect to " + r.Name + ", so nothing was sent: " + line + tail
	}
	return why + ", so nothing was sent" + tail
}

func (r RemEnvUpdateRun) streamingWhy(n int) string {
	names := r.streamingNames()
	n = max(n, len(r.Streaming)+r.StreamingOthers)
	wait := fmt.Sprintf(" after %d s", int(remenv.HandOverAnswerWait/time.Second))
	tail := ". Nothing was cut; revision " + fmt.Sprint(r.From) + " serves on."
	switch {
	case n == 1 && len(r.Streaming) == 1:
		return names[0] + " was still getting an answer" + wait + tail
	case n == 1:
		return "An agent was still getting an answer" + wait + tail
	case len(names) == 0:
		return fmt.Sprintf("%d agents were still getting an answer", n) + wait + tail
	}
	return fmt.Sprintf("%d agents were still getting an answer", n) + wait + ": " + joinAnd(names) + tail
}

func (r RemEnvUpdateRun) current() string {
	for _, s := range r.Steps {
		if s.State == StepNow {
			return s.Kind
		}
	}
	return ""
}

func (r *RemEnvUpdateRun) finish(state StepState, at time.Time) {
	last := len(r.Steps) - 1
	if state != StepDone {
		last = max(r.step(r.current()), 0)
	}
	for i := 0; i <= last; i++ {
		switch {
		case i == last:
			r.end(i, state, at)
		case r.Steps[i].State != StepDone:
			r.end(i, StepDone, at)
		}
	}
}

func roundedTook(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%d s", max(int(d/time.Second), 1))
	}
	m, s := int(d/time.Minute), int(d%time.Minute/time.Second)
	if s == 0 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d min %d s", m, s)
}

func UpdateRemEnvLabel(name string) string { return "Update bento's Server on " + name + "…" }

func PageWords(why string) string {
	if why == "" {
		return ""
	}
	switch first, _, _ := strings.Cut(why, " "); first {
	case "An", "It", "Nothing", "Something", "The", "This":
		why = strings.ToLower(why[:1]) + why[1:]
	}
	return "Not updated: " + why
}
