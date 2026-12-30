package core

import "strings"

func RemEnvToolsHead(remEnv, tools string) string {
	return "Tools on " + remEnv + ": " + tools
}

func RemEnvToolsInstalling(remEnv, doing string) []string {
	return []string{
		"  First use there: " + doing + ", a few seconds to a minute each",
		"  Each from its own download site, held to its checksum, into this space's own tools volume on " + remEnv,
		"  Other spaces' tools and the rest of " + remEnv + " stay as they are; Free Up Space in Settings › Remote Environments › " + remEnv + " removes them once no agent uses them",
	}
}

func RemEnvToolsFirstUse(remEnv, doing string) string {
	return "First use on " + remEnv + ": " + doing + ", a few seconds to a minute each"
}

func RemEnvToolsInstalled(tools string) string { return "  Installed " + tools }

const RemEnvToolsThere = "  Every tool is there already"

func RemEnvToolsFailed(remEnv, tool, by, why string) string {
	if tool == "" {
		tool = "The space's tools"
	}
	verb := " didn't install on "
	if by == "go" {
		verb = " didn't build on "
	}
	sentence := tool + verb + remEnv + "."
	if why == "" {
		return sentence
	}
	return sentence + " " + by + " said: " + why
}

func RemEnvToolsLog(remEnv string) string { return "  What mise said on " + remEnv + ":" }

func RemEnvScriptLeftOut(tool, remEnv string) string {
	return "Without " + tool + " on " + remEnv + ": you didn't allow its install script"
}

func RemEnvScriptUnasked(tool, space, remEnv string) string {
	return "Without " + tool + " on " + remEnv + ": its install script waits for your answer in an agent tab of " + space
}

func RemEnvInstallScriptItem(remEnv, tool, script, text string, withGo bool) GrantItem {
	reach := "the lock's download hosts and registry.npmjs.org alone"
	if withGo {
		reach = "the lock's download hosts, registry.npmjs.org and proxy.golang.org alone"
	}
	return GrantItem{Kind: GrantCommand, Value: text,
		Line:   "Runs on " + remEnv + " in the install's container when " + tool + " installs: " + strings.ReplaceAll(script, "\n", "; "),
		Where:  "on " + remEnv + " in the install's container",
		Bounds: reach + "; it writes this space's tools on " + remEnv + ", nothing of another space's; nothing of your Mac, no key or token of yours"}
}

func RemEnvProviderMissing(h RemEnv, p Provider, acc Account, has bool) string {
	why := RemEnvProviderWhy(h, acc, has)
	if why == "" {
		return ""
	}
	return "OpenCode on " + h.Name + " runs no " + p.Display() + " models: " + why
}

func RemEnvProviderWhy(h RemEnv, acc Account, has bool) string {
	if !has || acc.Kind != AccountAPIKey && acc.Kind != AccountGateway {
		return "no API key or gateway of bento's is for them (Settings › Accounts)"
	}
	if !h.HoldsKey(acc.ID) {
		return h.Name + " holds no key of " + acc.Name + ": hand it over on its page, Settings › Remote Environments › " + h.Name
	}
	return ""
}

func (h RemEnv) HoldsKey(id ID) bool {
	for _, k := range h.Keys {
		if k == id {
			return true
		}
	}
	return false
}
