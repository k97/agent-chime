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
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/observerpolicy"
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
	profilesReason  = "More than one %[1]s profile is set up with different settings. Change them through %[1]s setup."
)

// qoderConsumer is qoderinstall.ConsumerID; that package links the notifier.
const qoderConsumer = "qoder-notifications"

// Observer is an agent registered in the shared install ledger that only
// reports events. It is not an Install: it has no engine of its own to probe.
type Observer struct {
	Agent  string // "opencode" | "cursor" | "pi" | "qoder" | "gemini" | "antigravity"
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
			desktop, _ := observerpolicy.OpenCodeChannels(snapshot, o.Binary, goos, goarch)
			found = append(found, o.consented("OpenCode", desktop))
		} else {
			found = append(found, o.damaged(fmt.Sprintf(damagedReason, "OpenCode")))
		}
	}
	profiles := map[portable.Integration][]portable.Binding{}
	for _, key := range slices.Sorted(maps.Keys(ledger.Consumers)) {
		var b portable.Binding
		if strings.HasPrefix(key, "portable:") && json.Unmarshal([]byte(ledger.Consumers[key].Registration), &b) == nil {
			profiles[b.Integration] = append(profiles[b.Integration], b)
		}
	}
	if p := profiles[portable.Cursor]; len(p) > 0 {
		cursor := func(b portable.Binding) (bool, bool) {
			desktop, _, err := observerpolicy.CursorConsent(snapshot, b)
			info, statErr := os.Stat(b.GlobalConfig) // the engine follows a linked settings file
			return desktop, err == nil && statErr == nil && info.Mode().IsRegular()
		}
		found = append(found, profileObserver("cursor", "Cursor CLI", "Cursor", snapshotErr, controlRoot, p, cursor))
	}
	if p := profiles[portable.Pi]; len(p) > 0 {
		pi := func(b portable.Binding) (bool, bool) {
			desktop, _, _, err := observerpolicy.PiChannels(snapshot.Fields["route"])
			// Pi refuses a linked settings file and runs on its defaults without one.
			info, statErr := os.Lstat(b.GlobalConfig)
			file := errors.Is(statErr, os.ErrNotExist) || statErr == nil && info.Mode().IsRegular()
			return desktop, err == nil && file && observerpolicy.PiRecorded(snapshot, b)
		}
		found = append(found, profileObserver("pi", "Pi", "Pi", snapshotErr, controlRoot, p, pi))
	}
	if c, ok := ledger.Consumers[qoderConsumer]; ok {
		// Qoder reads the shared settings file, so Config stays empty. Its own
		// receipt, file and UAP checks are not repeated here.
		o := Observer{Agent: "qoder", ControlRoot: controlRoot, RuntimeRoot: c.RuntimeRoot}
		desktop, _, err := observerpolicy.RouteChannels(snapshot.Fields["route"], "qoderNotifications")
		if snapshotErr != nil || err != nil || snapshot.Installation.Recovery || ledger.Owner != "existing-installer" || len(c.Commands) != 2 {
			found = append(found, o.damaged(fmt.Sprintf(damagedReason, "Qoder")))
		} else {
			found = append(found, o.consented("Qoder", desktop))
		}
	}
	if c, ok := ledger.Consumers[desktopinstall.GeminiConsumerID]; ok {
		// Gemini's engine reads the shared settings file, so Config stays empty.
		// Its receipt, binary and native hook checks are not repeated here.
		o := Observer{Agent: "gemini", ControlRoot: controlRoot, RuntimeRoot: c.RuntimeRoot}
		if snapshotErr != nil || snapshot.Installation.Recovery || ledger.Owner != "existing-installer" || len(c.Commands) == 0 || c.RuntimeRoot == "" {
			found = append(found, o.damaged(fmt.Sprintf(damagedReason, "Gemini CLI")))
		} else {
			found = append(found, o.consented("Gemini CLI", geminiDesktop(snapshot.Fields["route"])))
		}
	}
	if c, ok := ledger.Consumers[desktopinstall.AntigravityConsumerID]; ok {
		// Antigravity's engine reads the shared settings file, so Config stays empty.
		// Its receipt, binary and hook-file checks are not repeated here.
		o := Observer{Agent: "antigravity", ControlRoot: controlRoot, RuntimeRoot: c.RuntimeRoot}
		desktop, _, err := observerpolicy.RouteChannels(snapshot.Fields["route"], "antigravityNotifications")
		if snapshotErr != nil || err != nil || snapshot.Installation.Recovery || ledger.Owner != "existing-installer" || len(c.Commands) == 0 || c.RuntimeRoot == "" {
			found = append(found, o.damaged(fmt.Sprintf(damagedReason, "Antigravity")))
		} else {
			found = append(found, o.consented("Antigravity", desktop))
		}
	}
	return found, nil
}

// geminiDesktop reads desktop consent as internal/geminiinstall does: the route is
// decoded by struct tags, so any capitalisation matches, and an entry missing
// either field, or any route that does not decode, allows nothing.
func geminiDesktop(route json.RawMessage) bool {
	var policy struct {
		Gemini *struct{ Desktop, Webhook *bool } `json:"geminiNotifications"`
	}
	if len(route) == 0 || json.Unmarshal(route, &policy) != nil || policy.Gemini == nil {
		return false
	}
	return policy.Gemini.Desktop != nil && policy.Gemini.Webhook != nil && *policy.Gemini.Desktop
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
		observerpolicy.OpenCodeRegistered(s, c.Commands[0], goos, goarch)
}

// profileObserver folds every profile of one integration into one entry.
// Consent is a single policy leaf shared by all profiles, so only their settings
// files can differ. check reads a profile's consent and whether it checks out.
func profileObserver(agent, name, product string, snapshotErr error, controlRoot string, profiles []portable.Binding, check func(portable.Binding) (desktop, ok bool)) Observer {
	o := Observer{Agent: agent, ControlRoot: controlRoot, RuntimeRoot: profiles[0].RuntimeRoot, Config: profiles[0].GlobalConfig}
	var desktop, differ bool
	for _, b := range profiles {
		allowed, ok := check(b)
		if snapshotErr != nil || !ok || !sameRoot(b.ControlRoot, controlRoot) {
			return o.damaged(fmt.Sprintf(damagedReason, name))
		}
		desktop = allowed
		differ = differ || b.GlobalConfig != o.Config
	}
	if differ {
		o.Config, o.RuntimeRoot = "", "" // no one file is the agent's
		return o.damaged(fmt.Sprintf(profilesReason, product))
	}
	return o.consented(name, desktop)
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
