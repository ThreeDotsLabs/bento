package shipview

func SendBackLabel(callee string) string { return "Send Back to " + callee + "…" }

func SendBackTip(callee string) string {
	return callee + " gets your note now and changes this card. Nothing runs until you approve."
}
