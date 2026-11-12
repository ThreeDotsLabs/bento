package agent

import (
	"encoding/json"
	"strings"
)

type CodexEffectiveMCP struct {
	Servers map[string]map[string]any `json:"servers"`
	Project map[string]bool           `json:"project"`
	Managed bool                      `json:"managed"`
}

type CodexMCPSetup struct {
	Config string   `json:"config"`
	Ask    []string `json:"ask"`
	Deny   []string `json:"deny"`
}

type codexConfigRead struct {
	Config struct {
		Servers map[string]map[string]any `json:"mcp_servers"`
	} `json:"config"`
	Origins map[string]struct {
		Name struct {
			Type string `json:"type"`
		} `json:"name"`
	} `json:"origins"`
}

func (c codexConfigRead) mcp(aliases map[string]string) CodexEffectiveMCP {
	out := CodexEffectiveMCP{Servers: map[string]map[string]any{}, Project: map[string]bool{}}
	for name, s := range c.Config.Servers {
		if _, ours := aliases[name]; ours {
			continue
		}
		out.Servers[name] = s
		for key, origin := range c.Origins {
			if key != "mcp_servers."+name && !strings.HasPrefix(key, "mcp_servers."+name+".") && key != "mcp_servers."+tomlKey(name) && !strings.HasPrefix(key, "mcp_servers."+tomlKey(name)+".") {
				continue
			}
			switch origin.Name.Type {
			case "project":
				out.Project[name] = true
			case "mdm", "system", "enterpriseManaged", "legacyManagedConfigTomlFromFile", "legacyManagedConfigTomlFromMdm":
				out.Managed = true
			}
		}
	}
	return out
}

func codexMCPEnvelope(config string) map[string]map[string]any {
	var envelope struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	_ = json.Unmarshal([]byte(config), &envelope)
	return envelope.Servers
}
