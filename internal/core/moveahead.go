package core

func MoveLaterLine(later string, n int, agent, to string, fromRemote bool) string {
	who := agent
	if n > 1 {
		who = "them"
	}
	if to == ThisMac {
		return later + " lets " + who + " work on while bento brings the conversation and the commits so far to This Mac."
	}
	if fromRemote {
		return later + " lets " + who + " work on while bento prepares " + to + ", through This Mac."
	}
	return later + " lets " + who + " work on while bento prepares " + to + "."
}
