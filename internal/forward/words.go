package forward

import "strconv"

const NothingToForward = "servers in this sandbox listen on this Mac directly: nothing to forward"

const NoDockerSandbox = "No Docker sandbox runs in this tab"

const NotForwardedWords = "not forwarded"

func StandingLine(other bool) string {
	s := "Any program on this Mac reaches a forwarded port at its localhost address. No other device does"
	if other {
		return s + ", except where a row names another address."
	}
	return s + "."
}

func ReachWords(address string) string {
	switch address {
	case "", Localhost:
		return "Any program on this Mac reaches it. No other device does."
	case Every:
		return "Any device that reaches this Mac at any of its addresses reaches it"
	}
	return "Any device that reaches this Mac at " + address + " reaches it"
}

func IsLocal(address string) bool { return address == "" || address == Localhost }

func AddressName(address string, known []Interface) string {
	switch address {
	case "", Localhost:
		return Localhost
	case Every:
		return "Every address of this Mac"
	}
	for _, i := range known {
		if i.Address == address {
			return i.Name + " · " + address
		}
	}
	return address
}

func CantWords(c CantWhy, holder string) string {
	at := AddressWords(c.Address, c.MacPort)
	switch c.Why {
	case Taken:
		switch {
		case c.ByPane != "" && holder != "":
			return at + " is taken on this Mac: forwarded from " + holder
		case c.ByProgram != "":
			return at + " is taken on this Mac by " + c.ByProgram
		}
		return at + " is taken on this Mac"
	case Privileged:
		return "This Mac opens ports under 1024 to an administrator only"
	case BadPort:
		return "A port is a number from 1 to 65535"
	case NoAddress:
		return "This Mac has no address " + c.Address + " now"
	case OldSandbox:
		return "This sandbox started before bento could forward its ports: start its agent again"
	case NoSandbox:
		return NoDockerSandbox
	case OwnPort:
		return OwnPortWords(c.Port)
	}
	return at + " didn't open on this Mac: " + c.Detail
}

const RestoredWords = "it was forwarded there before bento restarted"

func StoppedWords(listed bool) string {
	if listed {
		return "You stopped it: space.yml forwards it again only in a new tab"
	}
	return "You stopped it: the rule forwards it again only in a new tab"
}

func NothingListensWords(port int) string {
	return "nothing listens on " + strconv.Itoa(port) + " now"
}

func LinkDownWords(machine string) string {
	return "can't reach " + machine + ": forwards come back when it answers"
}

const PublishedWords = "published when the sandbox started: ends with it"

const AsleepWords = "the sandbox is asleep: forwards come back when it wakes"

func OwnPortWords(port int) string {
	return "port " + strconv.Itoa(port) + " is bento's own in this sandbox: it isn't forwarded"
}

type FieldHint struct {
	Words   string
	Refused bool
	Offer   int
}

type FieldCheck struct {
	Unknown   bool
	Free      bool
	ByProgram string
	Holder    string
}

func HintOf(text string, port int, address string, s Suggestion, listens bool, check func(macPort int) FieldCheck) FieldHint {
	n, why, offer, ok := CheckMacPort(text)
	switch {
	case !ok && why == Privileged:
		return FieldHint{Words: "This Mac opens ports under 1024 to an administrator only", Refused: true, Offer: offer}
	case !ok && isNumber(text):
		return FieldHint{Words: "Ports end at " + strconv.Itoa(MaxPort), Refused: true}
	case !ok:
		return FieldHint{Words: "Not a port number", Refused: true}
	}
	c := check(n)
	if !c.Free && !c.Unknown {
		return FieldHint{Refused: true, Words: CantWords(CantWhy{Why: Taken, Address: address, MacPort: n, ByPane: c.Holder, ByProgram: c.ByProgram}, c.Holder)}
	}
	var h FieldHint
	switch {
	case c.Unknown && IsLocal(address):
		if !listens {
			return FieldHint{Words: "nothing listens on " + strconv.Itoa(port) + " in the sandbox yet"}
		}
		return FieldHint{}
	case !IsLocal(address):
		return FieldHint{Words: ReachWords(address)}
	case n == s.MacPort && s.Taken != 0:
		c := check(s.Taken)
		h.Words = strconv.Itoa(s.Taken) + " is taken on this Mac"
		switch {
		case c.Holder != "":
			h.Words += ": forwarded from " + c.Holder
		case c.ByProgram != "":
			h.Words += " by " + c.ByProgram
		}
	case n == s.MacPort && s.Last && n != port:
		h.Words = strconv.Itoa(n) + " was the Mac's port for " + strconv.Itoa(port) + " here last time"
	case n == s.MacPort && n != port && port < FirstOpenPort:
		h.Words = "This Mac opens ports under 1024 to an administrator only: " + strconv.Itoa(port) + " here becomes " + strconv.Itoa(n)
	default:
		h.Words = strconv.Itoa(n) + " is free on this Mac"
	}
	if !listens {
		h.Words += " · nothing listens on " + strconv.Itoa(port) + " in the sandbox yet"
	}
	return h
}

func isNumber(text string) bool {
	_, err := strconv.Atoi(text)
	return err == nil
}

func HistoryForwarded(port int, whose string) string {
	return "Forwarded port " + strconv.Itoa(port) + " of " + whose
}

func HistoryStopped(port int, whose string) string {
	return "Stopped forwarding port " + strconv.Itoa(port) + " of " + whose
}

func HistoryRule(port int, space string) string {
	return "Always forward " + strconv.Itoa(port) + " in " + space
}

func InPanelOf(agent string) string {
	return "in " + PanelName + " on " + agent + "'s tab"
}

func ForwardedWords(port int, address string, macPort int) string {
	return "Forwarded: port " + strconv.Itoa(port) + " of this sandbox is at " + AddressWords(address, macPort) + " on the Mac"
}

func StoppedForwardingWords(address string, macPort int) string {
	return "Stopped: " + AddressWords(address, macPort) + " on the Mac is closed. The server still runs here."
}

func RowWords(r Row, holder string) string {
	s := strconv.Itoa(r.Port)
	if r.Program != "" {
		s += " " + r.Program
	}
	switch {
	case r.IsForwarded() && r.State == LinkDown:
		return s + " · forwarded to " + AddressWords(r.Address, r.MacPort) + ", the link to its machine is down: it comes back with it"
	case r.IsForwarded() && r.State == Asleep:
		return s + " · forwarded to " + AddressWords(r.Address, r.MacPort) + ", " + AsleepWords
	case r.IsForwarded() && r.State == NothingListens:
		return s + " · forwarded to " + AddressWords(r.Address, r.MacPort) + ", " + NothingListensWords(r.Port)
	case r.IsForwarded():
		return s + " · forwarded to " + AddressWords(r.Address, r.MacPort)
	case r.State == Stopped:
		return s + " · not forwarded: the user stopped it in this tab"
	case r.Cant != nil && r.Waits:
		return s + " · not forwarded yet: " + CantWords(*r.Cant, holder) + "; it is forwarded once that port is free"
	case r.Cant != nil:
		return s + " · not forwarded: " + CantWords(*r.Cant, holder)
	}
	return s + " · " + NotForwardedWords
}
