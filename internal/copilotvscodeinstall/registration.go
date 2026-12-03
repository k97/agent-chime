package copilotvscodeinstall

import (
	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/copilotvscodeevent"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/observerpolicy"
)

func recorded(s installruntime.PolicySnapshot, b portable.Binding) bool {
	return observerpolicy.Recorded(s, b)
}

func consumerBinding(s installruntime.PolicySnapshot, b portable.Binding) copilotvscodeevent.Binding {
	key, _, _, _ := b.Registration()
	product := config.AgentCopilotVSCode
	if b.Integration == portable.Cursor {
		product = config.AgentCursor
	}
	return copilotvscodeevent.Binding{InstallationID: b.InstallationID, BindingID: key,
		ProfileIdentity: b.ScopeID, Product: string(product), Generation: s.Installation.Ledger.Generation}
}
