package notifier

import (
	"context"

	"github.com/777genius/agent-notifications/internal/notification"
	"github.com/777genius/agent-notifications/internal/sessionquiet"
)

// SendOption customises a single desktop notification delivery.
type SendOption func(*sendOptions)

type sendOptions struct {
	muteSound                 bool
	noBell                    bool
	noFocus                   bool
	hookPresentation          *HookPresentation
	templateData              *TemplateData
	executionContext          context.Context
	runtimeRoot, nativeHelper string
	terminal                  *notification.TerminalTarget
	sessionGate               func() sessionquiet.Gate
}

// WithInstalledRuntime supplies paths already verified by the installation
// owner under its retained lease. Event/model fields must never supply them.
func WithInstalledRuntime(root, helper string) SendOption {
	return func(o *sendOptions) { o.runtimeRoot, o.nativeHelper = root, helper }
}

// HookPresentation carries literal hook content without the legacy bracket
// envelope. It affects presentation only, never navigation or consent.
type HookPresentation struct {
	SessionName string
	Branch      string
	Folder      string
	Body        string
	Question    string
}

func WithHookPresentation(content HookPresentation) SendOption {
	return func(o *sendOptions) { o.hookPresentation = &content }
}

// WithoutSound delivers the notification without playing the plugin's own audio
// cue. The banner is still sent, so it reaches the desktop's notification
// centre and is visible once the user is available again.
func WithoutSound() SendOption { return withoutSound }

// WithoutSoundOrBell is WithoutSound that also withholds the terminal bell, for
// a session set to Sound off.
func WithoutSoundOrBell() SendOption { return withoutSoundOrBell }

// Package-level values, so callers' tests can tell the two options apart.
var (
	withoutSound       SendOption = func(o *sendOptions) { o.muteSound = true }
	withoutSoundOrBell SendOption = func(o *sendOptions) { o.muteSound, o.noBell = true, true }
)

// WithSessionGate applies a session's quiet level. SendDesktopContext calls read
// after its notify delay, so a level chosen while waiting counts. SendDesktop,
// which has no delay of its own, ignores it.
func WithSessionGate(read func() sessionquiet.Gate) SendOption {
	return func(o *sendOptions) { o.sessionGate = read }
}

// WithoutFocus preserves the banner and sound while suppressing all click
// actions for this particular notification. It never changes global policy.
func WithoutFocus() SendOption {
	return func(o *sendOptions) { o.noFocus = true }
}

// WithTerminalTarget accepts only a trusted composition snapshot. The
// native backend independently checks the config, installation and window.
func WithTerminalTarget(origin *notification.TerminalTarget) SendOption {
	return func(o *sendOptions) {
		if origin != nil {
			snapshot := *origin
			o.terminal = &snapshot
		}
	}
}

// resolveSendOptions folds the variadic options into a value. A nil option is
// ignored rather than panicking, so a caller building an option slice
// conditionally cannot crash the hook.
func resolveSendOptions(opts []SendOption) sendOptions {
	var resolved sendOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&resolved)
		}
	}
	return resolved
}
