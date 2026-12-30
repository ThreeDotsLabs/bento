package localcmd

var (
	asides = set("please pls hey hi ok okay so and then also well just dobra dobrze więc wiec a")
	asks   = set(`how why what when where which who whether if is are was were did does do am jak kiedy dlaczego czemu co gdzie ile czy
		mogę moge powinienem powinnam`)
	modals        = set("can could should may might shall must will would do did am")
	we            = set("i we")
	czyYou        = set("możesz mozesz mógłbyś moglbys mogłabyś moglabys")
	questionWords = set(`how why what when where should may might shall must will do does did i we to jak kiedy dlaczego czemu czy mogę moge powinienem powinnam`)

	tellVerbs     = set("tell remind notify inform ping nudge message powiedz przekaż przekaz każ kaz napisz wyślij wyslij przypomnij")
	askVerbs      = set("ask poproś popros zapytaj spytaj")
	tellsAlways   = set("tell ask powiedz każ kaz poproś popros zapytaj spytaj przypomnij remind")
	freshWords    = set("a an new another some fresh nowy nowego nowemu nowym nową nowa nowej")
	theWords      = set("the this that these those my our all every each both tego tej tych temu mojego mojemu moich wszystkich wszystkim")
	spokenTo      = set("agentowi agentom agentami sesji sesjom")
	spokenAgents  = set("agent agents session sessions agenta agentów agentow agentem sesję sesje")
	spokenProgram = set("claude claude'owi claudowi claude'a codex codexowi codexa opencode opencode'owi")
	tellEnds      = set("to that about if whether when : , . ! ? żeby zeby aby by że ze niech o czy")
)

func (x *words) asksAboutOwn() bool {
	i := 0
	for asides[x.word(i)] {
		i++
	}
	switch word := x.word(i); {
	case word == "czy":
		return !czyYou[x.word(i+1)]
	case word == "do" && !we[x.word(i+1)]:
		return false
	case modals[word] && we[x.word(i+1)]:
		return true
	default:
		return asks[word]
	}
}

func tellsAgents(w World, s string) bool {
	x := cutWords(w, s)
	i := 0
	if setPlaceWords[x.word(0)] {
		for i < 6 && i < len(x.toks) && !tellVerbs[x.word(i)] && !askVerbs[x.word(i)] {
			if spokenAgents[x.word(i)] || agentNouns[x.word(i)] {
				return false
			}
			i++
		}
		if !tellVerbs[x.word(i)] && !askVerbs[x.word(i)] {
			return false
		}
	}
	for hostOpeners[x.word(i)] || refusals[x.word(i)] || czyYou[x.word(i)] || x.word(i) == "czy" {
		i++
	}
	verb := x.word(i)
	if verb == "daj" && (x.word(i+1) == "znać" || x.word(i+1) == "znac") {
		i++
	}
	tells := tellVerbs[verb] || verb == "daj" || verb == "send" || (verb == "write" || verb == "reply") && x.word(i+1) == "to"
	if !tells && !askVerbs[verb] {
		return false
	}
	if next := x.word(i + 1); next == "for" || next == "about" || meWords[next] {
		return false
	}
	the := false
	for end := i + 6; i+1 < min(end, len(x.toks)) && !x.quoted[i+1]; {
		i++
		word := unPossessive(x.word(i))
		switch {
		case word == "to" && (verb == "write" || verb == "reply" || verb == "send") && !the, word == "do" && x.word(i-1) == verb:
			the = true
		case freshWords[word] && !(word == "a" && the):
			return false
		case spokenTo[word]:
			return true
		case spokenAgents[word]:
			if next := x.word(i + 1); !tellsAlways[verb] && next != "" && !tellEnds[next] && !setPlaceWords[next] && !articles[next] {
				return false
			}
			return the || verb != "ask" && verb != "send" && verb != "write" && verb != "reply" && verb != "daj" && verb != "napisz" || word == "agents" || word == "sessions"
		case spokenProgram[word]:
			return the || tellVerbs[verb] && verb != "napisz"
		case theWords[word]:
			the = the || verb != "napisz"
		case tellEnds[word]:
			return false
		}
	}
	return false
}
