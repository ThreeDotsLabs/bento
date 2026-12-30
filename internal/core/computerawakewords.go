package core

import (
	"fmt"
	"strings"
	"time"
)

const (
	ComputerAwakeTitle   = "Keep This Mac Awake While Agents Work"
	ComputerAwakeLabel   = "Keep this Mac awake while agents work"
	ComputerDisplayTitle = "Keep the Display On Too"
)

const (
	awakeNotKept   = "Not keeping this Mac awake"
	awakeNotOurs   = "Not kept awake by Bento"
	awakeNobody    = "No agent is working: this Mac sleeps as usual"
	awakeBattery   = "On battery: this Mac sleeps as usual"
	awakeKeeping   = "Keeping this Mac awake"
	awakeNoneWorks = "no agent is working"
	awakeBlocked   = "Blocked in KDE's Power and Battery"
	awakeCantHere  = "Can't here: this desktop takes no request to stay awake."
	awakeCantMac   = "Can't here: macOS takes no request to stay awake."
)

type ComputerAwakeLook int

const (
	ComputerAwakeLookOff ComputerAwakeLook = iota
	ComputerAwakeLookIdle
	ComputerAwakeLookHeld
)

func (s *State) ComputerAwakeLook() ComputerAwakeLook {
	switch {
	case s.ComputerAwake.Held:
		return ComputerAwakeLookHeld
	case s.Settings.ComputerAwake.On:
		return ComputerAwakeLookIdle
	}
	return ComputerAwakeLookOff
}

func (s *State) ComputerAwakeCant() string {
	st := s.ComputerAwake
	switch {
	case !s.Settings.ComputerAwake.On || st.Held:
		return ""
	case st.Blocked:
		return awakeBlocked
	case st.Refused && s.LocalOS == "darwin":
		return awakeCantMac
	case st.Refused:
		return awakeCantHere
	}
	return ""
}

func (s *State) ComputerAwakeHead(now time.Time) (words string, amber bool) {
	st := s.ComputerAwake
	if until := s.awakeUntil(); until != "" {
		return awakeKeeping + until + " · " + awakeNoneWorks, false
	}
	if st.Held {
		return awakeKeeping + " · since " + SinceWords(st.Since, now), false
	}
	if !s.Settings.ComputerAwake.On {
		if len(st.BySelf) > 0 {
			return awakeNotOurs, false
		}
		return awakeNotKept, false
	}
	switch st.Rule.Why {
	case ComputerAwakeNobody:
		return awakeNobody, false
	case ComputerAwakeOnBattery:
		return awakeBattery, true
	case ComputerAwakeBatteryLow:
		return fmt.Sprintf("Battery at %d%%: this Mac sleeps as usual", st.Power.Percent), true
	}
	if cant := s.ComputerAwakeCant(); cant != "" {
		return cant, true
	}
	return awakeNotKept, false
}

func (s *State) awakeUntil() string {
	if st := s.ComputerAwake; st.Held && !st.Rule.Until.IsZero() {
		return " until " + st.Rule.Until.Local().Format("15:04")
	}
	return ""
}

func (s *State) ComputerAwakeTip(now time.Time) string {
	until := s.awakeUntil()
	switch {
	case until != "":
		return awakeKeeping + until + ": " + awakeNoneWorks
	case s.ComputerAwake.Held:
		if n := len(s.ComputerAwake.Rule.Agents); n > 0 {
			return awakeKeeping + ": " + agentsWork(n)
		}
		return awakeKeeping
	case !s.Settings.ComputerAwake.On:
		return awakeNotKept + ": it is off"
	}
	words, _ := s.ComputerAwakeHead(now)
	return words
}

func (s *State) ComputerAwakeBySelf() string {
	if s.ComputerAwake.Held || len(s.ComputerAwake.BySelf) == 0 {
		return ""
	}
	return "Claude Code keeps this Mac awake by itself while it works: " + strings.Join(s.ComputerAwake.BySelf, ", ")
}

func AgentsStopWords(n int, system string) string {
	computer := "this Mac"
	if system == "linux" {
		computer = "this computer"
	}
	switch n {
	case 0:
		return ""
	case 1:
		return "1 agent stops when " + computer + " sleeps"
	}
	return fmt.Sprintf("%d agents stop when %s sleeps", n, computer)
}

func (s *State) ComputerAwakeStops(now time.Time) string {
	if s.Settings.ComputerAwake.On || s.ComputerAwake.Held || s.ComputerAwakeBySelf() != "" {
		return ""
	}
	return AgentsStopWords(len(s.computerAwakeAgents(now)), s.LocalOS)
}

func agentsWork(n int) string {
	if n == 1 {
		return "1 agent is working"
	}
	return fmt.Sprintf("%d agents are working", n)
}

func (s *State) ComputerAwakeNowWords(now time.Time) (words string, amber bool) {
	st, until := s.ComputerAwake, s.awakeUntil()
	switch {
	case until != "":
		return "Awake" + until + " · " + awakeNoneWorks, false
	case st.Held:
		whom := ""
		switch n := len(st.Rule.Agents); n {
		case 0:
		case 1:
			whom = " for 1 agent"
		default:
			whom = fmt.Sprintf(" for %d agents", n)
		}
		return "Awake" + whom + " since " + SinceWords(st.Since, now), false
	case !s.Settings.ComputerAwake.On:
		return "Off", false
	case st.Rule.Why == ComputerAwakeNobody:
		return "No agent is working", false
	case s.ComputerAwakeCant() != "":
		return "Not kept awake", true
	}
	return s.ComputerAwakeHead(now)
}

func (s *State) ComputerAwakeForAgents(now time.Time) string {
	words, _ := s.ComputerAwakeNowWords(now)
	if cant := s.ComputerAwakeCant(); cant != "" && !strings.HasPrefix(words, awakeBattery) {
		words += ". " + strings.TrimSuffix(cant, ".")
	}
	if by := s.ComputerAwakeBySelf(); by != "" {
		words += ". " + by
	}
	if len(s.ComputerAwake.Rule.Agents) == 0 {
		return words
	}
	var who []string
	for _, g := range s.ComputerAwake.Rule.Agents {
		who = append(who, g.Name+" ("+g.Words(now)+")")
	}
	return words + ": " + strings.Join(who, ", ")
}

func (s *State) ComputerAwakeLidLine() (words string, amber, off bool) {
	switch s.ComputerAwake.Lid {
	case ComputerLidOldDaemon:
		return "After Bento's daemon restarts.", false, true
	case ComputerLidRefused:
		return "Can't here.", false, true
	}
	if s.Settings.ComputerAwake.Battery && !s.Settings.ComputerAwake.LidOff && (s.ComputerAwake.Power.Battery || !s.ComputerAwake.Known) {
		return "On battery too. A closed Mac in a bag gets hot.", true, false
	}
	return "On power.", false, false
}
