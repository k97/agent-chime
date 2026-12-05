package geminiinstall

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/plugin-kit-ai/install/integrationctl/agentplugins/adapters/nativeconfig"
	"github.com/777genius/plugin-kit-ai/install/integrationctl/agentplugins/geminihooks"
)

// Foreign MCP servers, with fields Agent Chime never writes, must survive every step.
const foreignServers = `"mcpServers":{
  // foreign server comment
  "other":{"httpUrl":"https://example.invalid/mcp","trust":true,"x-unknown":{"keep":1}}
 },`

func withSettings(t *testing.T, settings, extra string) {
	t.Helper()
	data := strings.Replace(fixtureSettings, `"foreign":{"reserved":"keep"},`, `"foreign":{"reserved":"keep"},`+"\n "+extra, 1)
	if err := os.WriteFile(settings, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func settingsDoc(t *testing.T, settings string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	return parseDoc(t, data)
}

func parseDoc(t *testing.T, data []byte) map[string]any {
	t.Helper()
	standard, err := nativeconfig.StandardizeCommentedJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(standard, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func quietEntry(t *testing.T, settings string) any {
	t.Helper()
	data, _ := os.ReadFile(settings)
	return entryIn(t, data)
}

func entryIn(t *testing.T, data []byte) any {
	t.Helper()
	servers, _ := parseDoc(t, data)["mcpServers"].(map[string]any)
	return servers["agent-chime"]
}

func installedBinary(t *testing.T, r Request) string {
	name, _ := binaryName(r.GOOS, r.GOARCH)
	return filepath.Join(r.RuntimeRoot, name)
}

func TestInstallAddsQuietServerAndHook(t *testing.T) {
	ctx, r, settings := installFixture(t)
	r.Quiet = true
	withSettings(t, settings, foreignServers)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	binary := installedBinary(t, r)
	want := map[string]any{"command": binary, "args": []any{"mcp-server", "--integration", "gemini"}}
	if got := quietEntry(t, settings); !equalJSON(got, want) {
		t.Fatalf("server entry %v", got)
	}
	data, _ := os.ReadFile(settings)
	if !bytes.Contains(data, []byte(foreignServers[len(`"mcpServers":{`):len(foreignServers)-len("\n },")])) {
		t.Fatalf("foreign server changed:\n%s", data)
	}
	hooks := settingsDoc(t, settings)["hooks"].(map[string]any)["AfterTool"].([]any)
	group := hooks[0].(map[string]any)
	if len(hooks) != 1 || group["matcher"] != "^mcp_agent-chime_set_session_quiet$" ||
		!strings.Contains(group["hooks"].([]any)[0].(map[string]any)["command"].(string), "AfterTool") {
		t.Fatalf("AfterTool hook %v", hooks)
	}
	l, _, err := installruntime.ReadOwnership(r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	owned, _, err := readReceipt(r.ControlRoot, l)
	if err != nil || owned.Server == nil || len(owned.Owned.Groups) != 3 {
		t.Fatalf("receipt %+v %v", owned, err)
	}
	// Repeat is a no-op, including the server entry bytes.
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(settings); !bytes.Equal(again, data) {
		t.Fatalf("repeat changed settings:\n%s", again)
	}
	if repeated, _, _ := installruntime.ReadOwnership(r.ControlRoot); repeated.Generation != l.Generation {
		t.Fatal("repeat was not a no-op")
	}
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	if quietEntry(t, settings) != nil {
		t.Fatal("server entry survived removal")
	}
	data, _ = os.ReadFile(settings)
	if bytes.Contains(data, []byte("agent-notifications-gemini-")) || !bytes.Contains(data, []byte(`"x-unknown":{"keep":1}`)) || !bytes.Contains(data, []byte("foreign server comment")) {
		t.Fatalf("removal kept ours or lost foreign settings:\n%s", data)
	}
}

func TestInstallRefusesForeignQuietServer(t *testing.T) {
	ctx, r, settings := installFixture(t)
	r.Quiet = true
	withSettings(t, settings, `"mcpServers":{"agent-chime":{"command":"foreign"}},`)
	before, _ := os.ReadFile(settings)
	err := Apply(ctx, r)
	if err == nil || !strings.Contains(err.Error(), settings) || !strings.Contains(err.Error(), "mcpServers.agent-chime") {
		t.Fatalf("foreign entry not refused clearly: %v", err)
	}
	if after, _ := os.ReadFile(settings); !bytes.Equal(after, before) {
		t.Fatal("refusal changed settings")
	}
	if l, _, _ := installruntime.ReadOwnership(r.ControlRoot); l.Consumers[consumerID].Registration != "" {
		t.Fatal("refusal registered Gemini")
	}
}

// legacyInstall turns a fresh install into what the previous release wrote:
// two hooks, no server entry, and a receipt without a server.
func legacyInstall(t *testing.T, ctx context.Context, r Request, settings string) {
	t.Helper()
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	l, _, err := installruntime.ReadOwnership(r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	current, _, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	binary := installedBinary(t, r)
	specs := hookSpecs(binary, r.ControlRoot, current.Binding)[:2]
	withSettings(t, settings, foreignServers)
	original, _ := os.ReadFile(settings)
	plan, err := geminihooks.Plan(geminihooks.Request{Settings: original, Shell: current.Shell, Operation: geminihooks.Install, Hooks: specs})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, plan.Desired, 0600); err != nil {
		t.Fatal(err)
	}
	legacy, err := receiptBytes(receipt{Version: 1, SettingsPath: current.SettingsPath, Binding: current.Binding, Shell: current.Shell, Specs: specs, Owned: plan.Receipt})
	if err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(r.ControlRoot, receiptName)
	beforeReceipt, _ := installruntime.Fingerprint(receiptPath)
	beforeBinary, _ := installruntime.Fingerprint(binary)
	binaryData, _ := os.ReadFile(binary)
	gen := l.Generation
	if _, err := installruntime.Commit(ctx, installruntime.Request{ControlRoot: r.ControlRoot, RuntimeRoot: r.RuntimeRoot, Owner: "existing-installer",
		ConsumerID: consumerID, Consumer: installruntime.Consumer{Registration: receiptPath, Commands: command(binary, r.ControlRoot, current.Binding)},
		ExpectedGeneration: &gen, Files: []installruntime.File{{Path: binary, Before: beforeBinary, Data: binaryData, Mode: 0700},
			{Path: receiptPath, Before: beforeReceipt, Data: legacy, Mode: 0600}}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(legacy), `"specs"`) || strings.Contains(string(legacy), `"server"`) {
		t.Fatalf("not a legacy receipt: %s", legacy)
	}
}

func TestLegacyReceiptInspectAndRemove(t *testing.T) {
	ctx, r, settings := installFixture(t)
	legacyInstall(t, ctx, r, settings)
	if got, err := Inspect(ctx, r); err != nil || got.Status != "installed" || !got.Webhook {
		t.Fatalf("legacy inspect %+v %v", got, err)
	}
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(settings)
	if bytes.Contains(data, []byte("agent-notifications-gemini-")) || quietEntry(t, settings) != nil || !bytes.Contains(data, []byte(`"x-unknown":{"keep":1}`)) {
		t.Fatalf("legacy removal:\n%s", data)
	}
}

func TestLegacyReceiptMigratesOnSetup(t *testing.T) {
	ctx, r, settings := installFixture(t)
	legacyInstall(t, ctx, r, settings)
	r.Quiet = true
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	l, _, _ := installruntime.ReadOwnership(r.ControlRoot)
	migrated, _, err := readReceipt(r.ControlRoot, l)
	if err != nil || migrated.Server == nil || len(migrated.Owned.Groups) != 3 || quietEntry(t, settings) == nil {
		t.Fatalf("migration %+v %v", migrated, err)
	}
	if got, err := Inspect(ctx, r); err != nil || got.Status != "installed" {
		t.Fatalf("migrated inspect %+v %v", got, err)
	}
}

func TestLegacyMigrationRefusesForeignQuietServer(t *testing.T) {
	ctx, r, settings := installFixture(t)
	legacyInstall(t, ctx, r, settings)
	r.Quiet = true
	data, _ := os.ReadFile(settings)
	foreign := bytes.Replace(data, []byte(`"other":`), []byte(`"agent-chime":{"command":"foreign"},"other":`), 1)
	if err := os.WriteFile(settings, foreign, 0600); err != nil {
		t.Fatal(err)
	}
	receiptBefore, _ := os.ReadFile(filepath.Join(r.ControlRoot, receiptName))
	if err := Apply(ctx, r); err == nil || !strings.Contains(err.Error(), "mcpServers.agent-chime") {
		t.Fatalf("migration over a foreign entry: %v", err)
	}
	receiptAfter, _ := os.ReadFile(filepath.Join(r.ControlRoot, receiptName))
	if after, _ := os.ReadFile(settings); !bytes.Equal(after, foreign) || !bytes.Equal(receiptAfter, receiptBefore) {
		t.Fatal("refused migration changed settings or receipt")
	}
	if got, err := Inspect(ctx, r); err != nil || got.Status != "installed" {
		t.Fatalf("legacy install stopped working: %+v %v", got, err)
	}
}

// Windows writes the same contract through PowerShell hook commands.
func TestPowerShellPlanInstallRefreshRemove(t *testing.T) {
	const binary = `C:\T\claude-notifications-windows-amd64.exe`
	path := filepath.Join(t.TempDir(), "settings.json")
	start := []byte(strings.Replace(fixtureSettings, `"foreign":{"reserved":"keep"},`, `"foreign":{"reserved":"keep"},`+foreignServers, 1))
	specs := hookSpecs(binary, `C:\T\control`, "b")
	legacyPlan, err := geminihooks.Plan(geminihooks.Request{Settings: start, Shell: geminihooks.PowerShell, Operation: geminihooks.Install, Hooks: specs[:2]})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		settings []byte
		previous *receipt
	}{
		"fresh":   {start, nil},
		"upgrade": {legacyPlan.Desired, &receipt{Owned: legacyPlan.Receipt}},
	} {
		t.Run(name, func(t *testing.T) {
			installed, owned, server, err := planSettings(c.settings, path, geminihooks.PowerShell, geminihooks.Update, specs, c.previous, binary, true)
			if c.previous == nil {
				installed, owned, server, err = planSettings(c.settings, path, geminihooks.PowerShell, geminihooks.Install, specs, nil, binary, true)
			}
			if err != nil || server == nil || len(owned.Groups) != 3 || !equalJSON(entryIn(t, installed), map[string]any{"command": binary, "args": []any{"mcp-server", "--integration", "gemini"}}) ||
				!bytes.Contains(installed, []byte(`& 'C:\\T\\claude-notifications-windows-amd64.exe' 'gemini-event'`)) {
				t.Fatalf("install %v:\n%s", err, installed)
			}
			refreshed, _, again, err := planSettings(installed, path, geminihooks.PowerShell, geminihooks.Update, specs, &receipt{Owned: owned, Server: server}, binary, true)
			if err != nil || !bytes.Equal(refreshed, installed) || *again != *server {
				t.Fatalf("refresh %v:\n%s", err, refreshed)
			}
			removed, _, gone, err := planSettings(installed, path, geminihooks.PowerShell, geminihooks.Remove, nil, &receipt{Owned: owned, Server: server}, binary, false)
			if err != nil || gone != nil || bytes.Contains(removed, []byte("agent-chime\"")) || bytes.Contains(removed, []byte("agent-notifications-gemini-")) ||
				!bytes.Contains(removed, []byte(`"x-unknown":{"keep":1}`)) {
				t.Fatalf("remove %v:\n%s", err, removed)
			}
		})
	}
}

func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// installedPlan installs hooks and the quiet entry for binary into the foreign fixture.
func installedPlan(t *testing.T, path, binary string) ([]byte, *receipt) {
	t.Helper()
	start := []byte(strings.Replace(fixtureSettings, `"foreign":{"reserved":"keep"},`, `"foreign":{"reserved":"keep"},`+foreignServers, 1))
	installed, owned, server, err := planSettings(start, path, geminihooks.Bash, geminihooks.Install, hookSpecs(binary, "/T/control", "b"), nil, binary, true)
	if err != nil || server == nil {
		t.Fatalf("install %v", err)
	}
	return installed, &receipt{Owned: owned, Server: server}
}

// A new binary path (an amd64 build, then arm64) must move the entry with the hooks.
func TestRefreshWithNewBinaryMovesQuietServer(t *testing.T) {
	const oldBinary, newBinary = "/T/claude-notifications-darwin-amd64", "/T/claude-notifications-darwin-arm64"
	path := filepath.Join(t.TempDir(), "settings.json")
	installed, previous := installedPlan(t, path, oldBinary)
	refreshed, _, server, err := planSettings(installed, path, geminihooks.Bash, geminihooks.Update, hookSpecs(newBinary, "/T/control", "b"), previous, newBinary, true)
	want, wantErr := nativeconfig.DesiredReceipt(path, nativeconfig.CodecGemini, "agent-chime", quietServer(newBinary), nativeconfig.Placeholders{})
	if err != nil || wantErr != nil || server == nil || *server != want ||
		!equalJSON(entryIn(t, refreshed), map[string]any{"command": newBinary, "args": []any{"mcp-server", "--integration", "gemini"}}) {
		t.Fatalf("refresh %v %v:\n%s", err, wantErr, refreshed)
	}
}

// userRemoved deletes our entry the way `gemini mcp remove agent-chime` would.
func userRemoved(t *testing.T, path string, installed []byte, owned *nativeconfig.Receipt) []byte {
	t.Helper()
	file := &memorySettings{path: path, data: installed}
	if _, err := nativeconfig.NewWithFileIO(file).Apply(nativeconfig.Request{Action: nativeconfig.ActionRemove, Paths: nativeconfig.Paths{JSON: path},
		Codec: nativeconfig.CodecGemini, Name: "agent-chime", Owned: owned}); err != nil {
		t.Fatal(err)
	}
	return file.data
}

// Removal still removes our hooks after the user dropped our entry themselves.
func TestRemoveAfterUserRemovedQuietServer(t *testing.T) {
	const binary = "/T/claude-notifications-darwin-arm64"
	path := filepath.Join(t.TempDir(), "settings.json")
	installed, previous := installedPlan(t, path, binary)
	removed, _, gone, err := planSettings(userRemoved(t, path, installed, previous.Server), path, geminihooks.Bash, geminihooks.Remove, nil, previous, binary, false)
	if err != nil || gone != nil || bytes.Contains(removed, []byte("agent-notifications-gemini-")) || !bytes.Contains(removed, []byte(`"x-unknown":{"keep":1}`)) {
		t.Fatalf("remove %v:\n%s", err, removed)
	}
}

// Setup adds the entry back after the user dropped it themselves.
func TestRefreshAfterUserRemovedQuietServer(t *testing.T) {
	const binary = "/T/claude-notifications-darwin-arm64"
	path := filepath.Join(t.TempDir(), "settings.json")
	installed, previous := installedPlan(t, path, binary)
	refreshed, _, server, err := planSettings(userRemoved(t, path, installed, previous.Server), path, geminihooks.Bash, geminihooks.Update, hookSpecs(binary, "/T/control", "b"), previous, binary, true)
	if err != nil || server == nil || *server != *previous.Server || !equalJSON(entryIn(t, refreshed), entryIn(t, installed)) ||
		!bytes.Contains(refreshed, []byte(`"x-unknown":{"keep":1}`)) {
		t.Fatalf("refresh %v:\n%s", err, refreshed)
	}
}

// An entry the user changed is never overwritten or removed: setup refuses it
// clearly, and removal still removes our hooks and says the entry was kept.
func TestUserEditedQuietServerIsLeftAlone(t *testing.T) {
	ctx, r, settings := installFixture(t)
	r.Quiet = true
	withSettings(t, settings, foreignServers)
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(settings)
	edited := bytes.Replace(data, []byte(`"mcp-server"`), []byte(`"mcp-server","--edited"`), 1)
	if bytes.Equal(edited, data) {
		t.Fatalf("no entry to edit:\n%s", data)
	}
	if err := os.WriteFile(settings, edited, 0600); err != nil {
		t.Fatal(err)
	}
	r.Action = Update
	err := Apply(ctx, r)
	if err == nil || !strings.Contains(err.Error(), settings) || !strings.Contains(err.Error(), "mcpServers.agent-chime") || errors.Is(err, nativeconfig.ErrNotOwned) {
		t.Fatalf("edited entry not refused clearly: %v", err)
	}
	if after, _ := os.ReadFile(settings); !bytes.Equal(after, edited) {
		t.Fatal("refusal changed settings")
	}
	var notices []string
	r.Action, r.Notice = Remove, func(s string) { notices = append(notices, s) }
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(settings)
	if bytes.Contains(after, []byte("agent-notifications-gemini-")) || !bytes.Contains(after, []byte(`"mcp-server","--edited"`)) {
		t.Fatalf("removal kept our hooks or touched the edited entry:\n%s", after)
	}
	if len(notices) != 1 || !strings.Contains(notices[0], settings) || !strings.Contains(notices[0], "mcpServers.agent-chime") {
		t.Fatalf("notices %q", notices)
	}
}

// oldNameInstall turns a fresh install into what setup wrote before the server
// rename: the quiet entry and hook matcher name agent-notify, and so does the receipt.
func oldNameInstall(t *testing.T, ctx context.Context, r Request, settings string) {
	t.Helper()
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	l, _, err := installruntime.ReadOwnership(r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	current, _, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	binary := installedBinary(t, r)
	specs := hookSpecs(binary, r.ControlRoot, current.Binding)
	specs[2].Matcher = "^mcp_agent-notify_set_session_quiet$"
	withSettings(t, settings, foreignServers)
	original, _ := os.ReadFile(settings)
	plan, err := geminihooks.Plan(geminihooks.Request{Settings: original, Shell: current.Shell, Operation: geminihooks.Install, Hooks: specs})
	if err != nil {
		t.Fatal(err)
	}
	file := &memorySettings{path: settings, data: plan.Desired}
	server, err := nativeconfig.NewWithFileIO(file).Apply(nativeconfig.Request{Action: nativeconfig.ActionAdd, Paths: nativeconfig.Paths{JSON: settings},
		Codec: nativeconfig.CodecGemini, Name: "agent-notify", Server: quietServer(binary)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, file.data, 0600); err != nil {
		t.Fatal(err)
	}
	old, err := receiptBytes(receipt{Version: 1, SettingsPath: current.SettingsPath, Binding: current.Binding, Shell: current.Shell, Specs: specs, Owned: plan.Receipt, Server: &server})
	if err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(r.ControlRoot, receiptName)
	beforeReceipt, _ := installruntime.Fingerprint(receiptPath)
	gen := l.Generation
	if _, err := installruntime.Commit(ctx, installruntime.Request{ControlRoot: r.ControlRoot, RuntimeRoot: r.RuntimeRoot, Owner: "existing-installer",
		ConsumerID: consumerID, Consumer: installruntime.Consumer{Registration: receiptPath, Commands: command(binary, r.ControlRoot, current.Binding)},
		ExpectedGeneration: &gen, Files: []installruntime.File{{Path: receiptPath, Before: beforeReceipt, Data: old, Mode: 0600}}}); err != nil {
		t.Fatal(err)
	}
}

func oldEntry(t *testing.T, settings string) any {
	t.Helper()
	data, _ := os.ReadFile(settings)
	servers, _ := parseDoc(t, data)["mcpServers"].(map[string]any)
	return servers["agent-notify"]
}

// Setup over an install from before the rename moves the entry and the hook
// matcher to agent-chime, leaving one server and foreign settings untouched.
func TestOldServerNameMigratesOnSetup(t *testing.T) {
	for _, action := range []Action{Install, Update} {
		t.Run(string(action), func(t *testing.T) {
			ctx, r, settings := installFixture(t)
			oldNameInstall(t, ctx, r, settings)
			if got, err := Inspect(ctx, r); err != nil || got.Status != "installed" {
				t.Fatalf("old-name inspect %+v %v", got, err)
			}
			r.Action = action
			if err := Apply(ctx, r); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(settings)
			if oldEntry(t, settings) != nil || quietEntry(t, settings) == nil || bytes.Contains(data, []byte("mcp_agent-notify_")) ||
				!bytes.Contains(data, []byte("^mcp_agent-chime_set_session_quiet$")) || !bytes.Contains(data, []byte(`"x-unknown":{"keep":1}`)) {
				t.Fatalf("migration:\n%s", data)
			}
			l, _, _ := installruntime.ReadOwnership(r.ControlRoot)
			migrated, _, err := readReceipt(r.ControlRoot, l)
			if err != nil || migrated.Server == nil || migrated.Server.Name != "agent-chime" || len(migrated.Owned.Groups) != 3 {
				t.Fatalf("receipt %+v %v", migrated, err)
			}
		})
	}
}

// Removing an install from before the rename removes the old entry and hooks.
func TestOldServerNameRemove(t *testing.T) {
	ctx, r, settings := installFixture(t)
	oldNameInstall(t, ctx, r, settings)
	r.Action = Remove
	if err := Apply(ctx, r); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(settings)
	if oldEntry(t, settings) != nil || quietEntry(t, settings) != nil || bytes.Contains(data, []byte("agent-notifications-gemini-")) ||
		!bytes.Contains(data, []byte(`"x-unknown":{"keep":1}`)) {
		t.Fatalf("old-name removal:\n%s", data)
	}
}

// A user-edited old entry, or a foreign agent-chime entry, stops the move
// without changing anything.
func TestOldServerNameMigrationRefusals(t *testing.T) {
	for name, c := range map[string]struct{ edit, wantName string }{
		"edited old entry":    {`"mcp-server"`, "mcpServers.agent-notify"},
		"foreign agent-chime": {`"other":`, "mcpServers.agent-chime"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, r, settings := installFixture(t)
			oldNameInstall(t, ctx, r, settings)
			data, _ := os.ReadFile(settings)
			replacement := `"mcp-server","--edited"`
			if c.edit == `"other":` {
				replacement = `"agent-chime":{"command":"foreign"},"other":`
			}
			changed := bytes.Replace(data, []byte(c.edit), []byte(replacement), 1)
			if bytes.Equal(changed, data) {
				t.Fatal("nothing to change")
			}
			if err := os.WriteFile(settings, changed, 0600); err != nil {
				t.Fatal(err)
			}
			receiptBefore, _ := os.ReadFile(filepath.Join(r.ControlRoot, receiptName))
			r.Action = Update
			if err := Apply(ctx, r); err == nil || !strings.Contains(err.Error(), c.wantName) {
				t.Fatalf("not refused clearly: %v", err)
			}
			receiptAfter, _ := os.ReadFile(filepath.Join(r.ControlRoot, receiptName))
			if after, _ := os.ReadFile(settings); !bytes.Equal(after, changed) || !bytes.Equal(receiptAfter, receiptBefore) {
				t.Fatal("refusal changed settings or receipt")
			}
		})
	}
}
