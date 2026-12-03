package geminiinstall

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
)

func ownedReceipt(t *testing.T, r Request) receipt {
	t.Helper()
	l, _, err := installruntime.ReadOwnership(r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	owned, _, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	return owned
}

func mustApply(t *testing.T, ctx context.Context, r Request) {
	t.Helper()
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
}

// requireNoQuiet asserts the two-hook shape: no AfterTool hook, no server receipt.
func requireNoQuiet(t *testing.T, ctx context.Context, r Request, settings string) {
	t.Helper()
	if owned := ownedReceipt(t, r); owned.Server != nil || len(owned.Specs) != 2 || len(owned.Owned.Groups) != 2 {
		t.Fatalf("receipt has quiet pieces: %+v", owned)
	}
	data, _ := os.ReadFile(settings)
	if bytes.Contains(data, []byte("agent-notifications-gemini-session-quiet")) {
		t.Fatalf("quiet hook added:\n%s", data)
	}
	if got, err := Inspect(ctx, r); err != nil || got.Status != "installed" {
		t.Fatalf("inspect %+v %v", got, err)
	}
}

// quietInstall installs with chat quiet, then drops the flag as a later run would.
func quietInstall(t *testing.T) (context.Context, Request, string) {
	t.Helper()
	ctx, r, settings := installFixture(t)
	withSettings(t, settings, foreignServers)
	r.Quiet = true
	mustApply(t, ctx, r)
	r.Quiet = false
	return ctx, r, settings
}

func TestInstallWithoutQuietAddsNoServer(t *testing.T) {
	// A foreign entry with our name is none of our business without the flag.
	for name, servers := range map[string]string{
		"other servers":          foreignServers,
		"foreign entry our name": `"mcpServers":{"agent-notify":{"command":"foreign"}},`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, r, settings := installFixture(t)
			withSettings(t, settings, servers)
			before, _ := os.ReadFile(settings)
			mustApply(t, ctx, r)
			requireNoQuiet(t, ctx, r, settings)
			after, _ := os.ReadFile(settings)
			if !equalJSON(parseDoc(t, after)["mcpServers"], parseDoc(t, before)["mcpServers"]) {
				t.Fatalf("mcpServers changed:\n%s", after)
			}
			r.Action = Update
			mustApply(t, ctx, r)
			requireNoQuiet(t, ctx, r, settings)
		})
	}
}

func TestUpdateWithoutFlagKeepsQuiet(t *testing.T) {
	for _, action := range []Action{Install, Update} {
		t.Run(string(action), func(t *testing.T) {
			ctx, r, settings := quietInstall(t)
			before, _ := os.ReadFile(settings)
			source, _ := os.ReadFile(r.BinarySource)
			if err := os.WriteFile(r.BinarySource, append(source, []byte("fixture-v2")...), 0700); err != nil {
				t.Fatal(err)
			}
			r.Action = action
			mustApply(t, ctx, r)
			if after, _ := os.ReadFile(settings); !bytes.Equal(after, before) {
				t.Fatalf("settings changed:\n%s", after)
			}
			if owned := ownedReceipt(t, r); owned.Server == nil || len(owned.Owned.Groups) != 3 {
				t.Fatalf("quiet dropped: %+v", owned)
			}
			// The user deleted our entry but the receipt still owns it: it comes back.
			dropped := userRemoved(t, settings, before, ownedReceipt(t, r).Server)
			if err := os.WriteFile(settings, dropped, 0600); err != nil {
				t.Fatal(err)
			}
			mustApply(t, ctx, r)
			if quietEntry(t, settings) == nil || ownedReceipt(t, r).Server == nil {
				t.Fatal("entry was not restored")
			}
		})
	}
}

func TestLegacyReceiptStaysWithoutQuiet(t *testing.T) {
	ctx, r, settings := installFixture(t)
	legacyInstall(t, ctx, r, settings)
	r.Action = Update
	mustApply(t, ctx, r)
	requireNoQuiet(t, ctx, r, settings)
	if quietEntry(t, settings) != nil {
		t.Fatal("server entry added to a legacy install")
	}
}

func TestEditedEntryIsNeverTouched(t *testing.T) {
	ctx, r, settings := quietInstall(t)
	data, _ := os.ReadFile(settings)
	edited := bytes.Replace(data, []byte(`"mcp-server"`), []byte(`"mcp-server","--edited"`), 1)
	if bytes.Equal(edited, data) {
		t.Fatalf("no entry to edit:\n%s", data)
	}
	if err := os.WriteFile(settings, edited, 0600); err != nil {
		t.Fatal(err)
	}
	r.Action = Update
	for _, quiet := range []bool{false, true} {
		r.Quiet = quiet
		if err := Apply(ctx, r); err == nil || !strings.Contains(err.Error(), "restore or remove it") {
			t.Fatalf("quiet=%t: edited entry not refused: %v", quiet, err)
		}
		if after, _ := os.ReadFile(settings); !bytes.Equal(after, edited) {
			t.Fatalf("quiet=%t: refusal changed settings:\n%s", quiet, after)
		}
	}
	r.Action, r.Quiet = Remove, false
	mustApply(t, ctx, r)
	if !equalJSON(quietEntry(t, settings), entryIn(t, edited)) {
		t.Fatal("removal touched the edited entry")
	}
}

func TestRemoveNoQuietInstall(t *testing.T) {
	ctx, r, settings := installFixture(t)
	withSettings(t, settings, foreignServers)
	mustApply(t, ctx, r)
	var notices []string
	r.Action, r.Notice = Remove, func(s string) { notices = append(notices, s) }
	mustApply(t, ctx, r)
	data, _ := os.ReadFile(settings)
	if bytes.Contains(data, []byte("agent-notifications-gemini-")) || quietEntry(t, settings) != nil ||
		!bytes.Contains(data, []byte(`"x-unknown":{"keep":1}`)) || len(notices) != 0 {
		t.Fatalf("removal %q:\n%s", notices, data)
	}
}
