package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/777genius/agent-notifications/internal/antigravityinstall"
	"github.com/777genius/agent-notifications/internal/antigravitysource"
	"github.com/777genius/agent-notifications/internal/config"
	"github.com/777genius/agent-notifications/internal/geminievent"
	"github.com/777genius/agent-notifications/internal/geminisource"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/notifier"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
	"github.com/777genius/agent-notifications/internal/webhook"
)

type antigravityEventArgs struct{ ControlRoot, Binding string }

// Installer-owned argv only: two flags, each exactly once.
func parseAntigravityEventArgs(args []string) (antigravityEventArgs, bool) {
	var a antigravityEventArgs
	if len(args) != 4 || args[0] == args[2] {
		return a, false
	}
	f := flag.NewFlagSet("antigravity-event", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&a.ControlRoot, "control-root", "", "managed control root")
	f.StringVar(&a.Binding, "binding", "", "installed binding")
	for i := 0; i < 4; i += 2 {
		if args[i] != "--control-root" && args[i] != "--binding" {
			return a, false
		}
	}
	if f.Parse(args) != nil || f.NArg() != 0 || !filepath.IsAbs(a.ControlRoot) || a.Binding == "" || len(a.Binding) > 128 {
		return a, false
	}
	return a, true
}

type antigravityGate struct {
	args       antigravityEventArgs
	executable string
	expected   installruntime.PolicySnapshot
}

// antigravityGateFor builds the gate from the installer-given root and binding
// only; the environment of the calling agent never picks the control root.
func antigravityGateFor(root, binding, executable string, expected installruntime.PolicySnapshot) antigravityGate {
	return antigravityGate{args: antigravityEventArgs{ControlRoot: root, Binding: binding}, executable: executable, expected: expected}
}

func (g antigravityGate) Channels(ctx context.Context, binding geminievent.Binding) geminievent.Channels {
	l := g.expected.Installation.Ledger
	if ctx.Err() != nil || binding.InstallationID != l.ID || binding.Generation != l.Generation || !antigravityinstall.SnapshotCurrent(g.args.ControlRoot, g.expected) {
		return geminievent.Channels{}
	}
	d, w := antigravityinstall.ChannelsFromSnapshot(g.expected, g.args.ControlRoot, g.executable, g.args.Binding, runtime.GOOS, runtime.GOARCH)
	return geminievent.Channels{Desktop: d, Webhook: w}
}
func (g antigravityGate) Recheck(ctx context.Context, binding geminievent.Binding, channel geminievent.Channel) bool {
	c := g.Channels(ctx, binding)
	return (channel == geminievent.DesktopChannel && c.Desktop) || (channel == geminievent.WebhookChannel && c.Webhook)
}
func (g antigravityGate) binding() geminievent.Binding {
	l := g.expected.Installation.Ledger
	return geminievent.Binding{InstallationID: l.ID, Generation: l.Generation}
}
func (g antigravityGate) acquire(ctx context.Context, channel geminievent.Channel) (func(), error) {
	_, release, err := installruntime.AcquirePolicyLease(ctx, g.args.ControlRoot, g.expected)
	if err != nil {
		return nil, err
	}
	if !g.Recheck(ctx, g.binding(), channel) {
		release()
		return nil, errors.New("antigravity channel revoked")
	}
	return release, nil
}

type antigravityLeasedDesktop struct {
	gate antigravityGate
	port notification.DeliveryPort
}

func (p antigravityLeasedDesktop) Deliver(ctx context.Context, req notification.Request) notification.Receipt {
	release, err := p.gate.acquire(ctx, geminievent.DesktopChannel)
	if err != nil {
		return notification.Receipt{CorrelationID: req.CorrelationID, Status: "suppressed", Reason: "revoked"}
	}
	defer release()
	return p.port.Deliver(ctx, req)
}

// runAntigravityEvent always answers {} and exits 0; agy must never be blocked.
func runAntigravityEvent(args []string, input io.ReadCloser, output io.Writer) int {
	return runAntigravityEventWith(args, input, output, antigravityWork)
}

// Only this outer function writes {}, after the work finished or the admission
// budget ended, so a consumer that outlives the budget cannot hold agy.
func runAntigravityEventWith(args []string, input io.ReadCloser, output io.Writer,
	work func(context.Context, antigravityEventArgs, []byte, notification.Deadline, notifier.SystemBootClock)) int {
	defer func() {
		_ = recover()
		_, _ = io.WriteString(output, "{}\n")
	}()
	clock := notifier.SystemBootClock{}
	ctx, deadline, cancel, err := geminievent.Admission(context.Background(), clock)
	if err != nil {
		return 0
	}
	defer cancel()
	a, ok := parseAntigravityEventArgs(args)
	if !ok {
		return 0
	}
	payload, ok := readGeminiPayload(ctx, input)
	if !ok {
		return 0
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
		work(ctx, a, payload, deadline, clock)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return 0
}

func antigravityWork(ctx context.Context, a antigravityEventArgs, payload []byte, deadline notification.Deadline, clock notifier.SystemBootClock) {
	facts, err := antigravitysource.Decode(payload)
	if err != nil {
		return
	}
	executable, err := os.Executable()
	if err != nil {
		return
	}
	snapshot, err := installruntime.ReadPolicySnapshot(ctx, a.ControlRoot)
	if err != nil {
		return
	}
	gate := antigravityGateFor(a.ControlRoot, a.Binding, executable, snapshot)
	channels := gate.Channels(ctx, gate.binding())
	if !channels.Desktop && !channels.Webhook {
		return
	}
	cfg, err := config.LoadForAgentQuiet(filepath.Dir(gate.executable), config.AgentAntigravity)
	if err != nil {
		return
	}
	binding := gate.binding()
	origin := notifier.CaptureLocalTerminal(ctx, cfg, config.AgentAntigravity, a.ControlRoot, binding.InstallationID, binding.Generation)
	consumer := geminievent.Consumer{Gate: gate, Binding: binding, Config: cfg, Clock: clock,
		Sessions: sessionquiet.New(a.ControlRoot),
		Cache:    &geminievent.RecentCache{Root: filepath.Join(a.ControlRoot, "antigravity-observations"), Clock: clock},
		Desktop:  newAntigravityDesktopPort(gate), TerminalClick: origin,
		Agent: config.AgentAntigravity, Product: "Antigravity", Body: "Antigravity completed a task"}
	consumer.SendWebhook = func(ctx context.Context, cfg *config.Config, message webhook.SendContext) error {
		release, err := gate.acquire(ctx, geminievent.WebhookChannel)
		if err != nil {
			return err
		}
		defer release()
		sender := webhook.NewWithContext(ctx, cfg)
		defer func() { _ = sender.Shutdown(50 * time.Millisecond) }()
		return sender.SendWithContext(message)
	}
	// FullyIdle is deliberately not consulted: the owner decided an alert fires even when agy is not fully idle.
	consumer.Consume(ctx, geminisource.Facts{SessionID: facts.RootConversationID, Timestamp: time.Now().UTC().Format(time.RFC3339),
		Event: geminisource.AfterAgent, StopHookActive: facts.ContinuationActive}, deadline)
}
