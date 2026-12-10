package core

import "strings"

type UseAgentSettings struct{ Offer ID }

type AgentSettingsUseRequested struct{ Offer ID }

func (UseAgentSettings) isCommand()        {}
func (AgentSettingsUseRequested) isEvent() {}

const agentSettingsKeyPrefix = "agent-settings."

func AgentSettingsKey(file, key string) string { return agentSettingsKeyPrefix + file + ":" + key }

func IsAgentSettingsKey(k string) bool { return strings.HasPrefix(k, agentSettingsKeyPrefix) }

func (a *applier) applyAgentSettings(cmd Command) error {
	if c, ok := cmd.(UseAgentSettings); ok {
		a.emit(AgentSettingsUseRequested(c))
		return nil
	}
	return ErrUnknownCommand
}
