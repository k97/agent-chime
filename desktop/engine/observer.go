package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/777genius/agent-notifications/internal/agentnotify/portable"
	"github.com/777genius/agent-notifications/internal/copilotvscodeinstall"
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/opencodeinstall"
)

// ObserverState says whether a registered observer agent can be managed.
type ObserverState string

const (
	ObserverManaged   ObserverState = "managed"    // registered and desktop allowed
	ObserverNoConsent ObserverState = "no-consent" // registered, desktop not allowed at setup
	ObserverDamaged   ObserverState = "damaged"    // registered, installation does not check out
)

const (
	noConsentReason = "Desktop notifications weren't allowed when %s was set up. Run its setup again with desktop allowed."
	damagedReason   = "%s is registered but its installation doesn't check out. Run its setup again."
	profilesReason  = "More than one Cursor profile is set up with different settings. Change them through Cursor setup."
)

// Observer is an agent registered in the shared install ledger that only
// reports events. It is not an Install: it has no engine of its own to probe.
type Observer struct {
	Agent  string // "opencode" | "cursor"
	State  ObserverState
	Reason string // plain words; "" when managed

	ControlRoot, RuntimeRoot, Config, Binary string // Binary only for a verified OpenCode engine

	SharedFile bool // set by the app: Config is the shared settings file
}

// Observers lists registered observer agents; an unregistered agent is not listed.
// A missing control root is an empty list; one that is not private is an error.
// Only controlRoot is searched, so a setup with its own --control-root is not shown.
func Observers(ctx context.Context, goos, goarch, controlRoot string) ([]Observer, error) {
	found := []Observer{}
	unreadable := func(err error) ([]Observer, error) {
		return nil, plainError{"The notification setup of other agents could not be read safely.", err}
	}
	// The ledger names a binary the app will run: trust nothing under a root others can write.
	if err := installruntime.CheckPrivateControlRoot(controlRoot); errors.Is(err, os.ErrNotExist) {
		return found, nil
	} else if err != nil {
		return unreadable(err)
	}
	ctx, cancel := context.WithTimeout(ctx, runTimeout) // the install locks require a deadline
	defer cancel()
	snapshot, snapshotErr := installruntime.ReadPolicySnapshot(ctx, controlRoot)
	if ctx.Err() != nil {
		return unreadable(ctx.Err())
	}
	ledger := snapshot.Installation.Ledger
	if snapshotErr != nil {
		// One changed file fails the snapshot; the ledger alone still says what is registered.
		var err error
		if ledger, _, err = installruntime.ReadOwnership(controlRoot); err != nil {
			return unreadable(err)
		}
	}
	if c, ok := ledger.Consumers[desktopinstall.OpenCodeConsumerID]; ok {
		o := Observer{Agent: "opencode", ControlRoot: controlRoot, RuntimeRoot: c.RuntimeRoot,
			Config: filepath.Join(controlRoot, "agent-notifications.json")}
		if snapshotErr == nil && verifiedOpenCode(snapshot, c, goos, goarch) {
			o.Binary = c.Commands[0]
			desktop, _ := opencodeinstall.ChannelsFromSnapshot(snapshot, o.Binary, goos, goarch)
			found = append(found, o.consented("OpenCode", desktop))
		} else {
			found = append(found, o.damaged(fmt.Sprintf(damagedReason, "OpenCode")))
		}
	}
	var profiles []portable.Binding
	for _, key := range slices.Sorted(maps.Keys(ledger.Consumers)) {
		var b portable.Binding
		if strings.HasPrefix(key, "portable:") && json.Unmarshal([]byte(ledger.Consumers[key].Registration), &b) == nil && b.Integration == portable.Cursor {
			profiles = append(profiles, b)
		}
	}
	if len(profiles) > 0 {
		found = append(found, cursorObserver(snapshot, snapshotErr, controlRoot, profiles))
	}
	return found, nil
}

// verifiedOpenCode reports whether the registered engine and plugin are the ones
// setup installed. s must come from a successful read, which has already matched
// the SHA-256 of every owned file, the engine included, against the ledger.
func verifiedOpenCode(s installruntime.PolicySnapshot, c installruntime.Consumer, goos, goarch string) bool {
	if len(c.Commands) == 0 || !filepath.IsAbs(c.Commands[0]) || c.OpenCode == nil {
		return false
	}
	if info, err := os.Lstat(c.Commands[0]); err != nil || !info.Mode().IsRegular() {
		return false
	}
	plugin, ok := installruntime.OwnedFile(s.Installation.Ledger, c.Registration)
	return ok && plugin.SHA256 == c.OpenCode.BundleSHA256 &&
		opencodeinstall.RegisteredFromSnapshot(s, c.Commands[0], goos, goarch)
}

// cursorObserver folds every Cursor profile into one entry. Consent is a single
// policy leaf shared by all profiles, so only their settings files can differ.
func cursorObserver(s installruntime.PolicySnapshot, snapshotErr error, controlRoot string, profiles []portable.Binding) Observer {
	o := Observer{Agent: "cursor", ControlRoot: controlRoot, RuntimeRoot: profiles[0].RuntimeRoot, Config: profiles[0].GlobalConfig}
	var desktop, differ bool
	for _, b := range profiles {
		consent, err := copilotvscodeinstall.ReadCursorConsent(s, b)
		info, statErr := os.Stat(b.GlobalConfig) // the engine follows a linked settings file
		if snapshotErr != nil || err != nil || statErr != nil || !info.Mode().IsRegular() || !sameRoot(b.ControlRoot, controlRoot) {
			return o.damaged(fmt.Sprintf(damagedReason, "Cursor CLI"))
		}
		desktop, _ = consent.Channels()
		differ = differ || b.GlobalConfig != o.Config
	}
	if differ {
		o.Config, o.RuntimeRoot = "", "" // no one file is Cursor's
		return o.damaged(profilesReason)
	}
	return o.consented("Cursor CLI", desktop)
}

func sameRoot(a, b string) bool {
	a, errA := installruntime.CanonicalPath(a)
	b, errB := installruntime.CanonicalPath(b)
	return errA == nil && errB == nil && a == b
}

func (o Observer) consented(name string, desktop bool) Observer {
	o.State = ObserverManaged
	if !desktop {
		o.State, o.Reason = ObserverNoConsent, fmt.Sprintf(noConsentReason, name)
	}
	return o
}

func (o Observer) damaged(reason string) Observer {
	o.State, o.Reason = ObserverDamaged, reason
	return o
}
