package qoderinstall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/777genius/agent-notifications/internal/installruntime"
	"github.com/777genius/agent-notifications/internal/qoderpackage"
)

// buildOldPackage builds the package shape shipped before the quiet tool:
// no mcp.json and no PostToolUse group.
func buildOldPackage(req qoderpackage.BuildRequest) (qoderpackage.Package, error) {
	p, err := qoderpackage.Build(req)
	if err != nil {
		return p, err
	}
	if err = os.Remove(filepath.Join(p.Root, "mcp.json")); err != nil && !os.IsNotExist(err) {
		return p, err
	}
	path := filepath.Join(p.Root, "hooks", "hooks.json")
	var doc map[string]map[string]any
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &doc)
	}
	if err != nil {
		return p, err
	}
	delete(doc["hooks"], "PostToolUse")
	data, _ = json.MarshalIndent(doc, "", "  ")
	return p, os.WriteFile(path, append(data, '\n'), 0600)
}

func installedQuietShape(t *testing.T, r Request) (mcp []byte, quietHook bool) {
	t.Helper()
	l, _, err := installruntime.ReadOwnership(r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	mcp, err = os.ReadFile(filepath.Join(rec.PackageRoot, ".mcp.json"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	hooks, err := os.ReadFile(filepath.Join(rec.PackageRoot, "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Hooks map[string]json.RawMessage }
	if err = json.Unmarshal(hooks, &doc); err != nil {
		t.Fatal(err)
	}
	_, quietHook = doc.Hooks["PostToolUse"]
	return mcp, quietHook
}

// An install made before the quiet tool still inspects and delivers; running
// setup again moves it to the package with the MCP server, which UAP delivers
// verbatim, and removal still leaves the foreign profile alone.
func TestQoderOldInstallMovesToQuietPackage(t *testing.T) {
	r, ctx := fixture(t)
	buildPackage = buildOldPackage
	t.Cleanup(func() { buildPackage = qoderpackage.Build })
	mustApply(t, ctx, r)
	if mcp, quietHook := installedQuietShape(t, r); mcp != nil || quietHook {
		t.Fatal("fixture did not install the old package shape")
	}
	status, err := Inspect(ctx, r)
	if err != nil || status.Status != "installed" || !status.Webhook {
		t.Fatalf("old install inspection: %+v %v", status, err)
	}

	buildPackage = qoderpackage.Build
	r.Action, r.Quiet = Update, true
	mustApply(t, ctx, r)
	mcp, quietHook := installedQuietShape(t, r)
	var doc struct {
		MCPServers map[string]struct {
			Command string
			Args    []string
		}
	}
	if err = json.Unmarshal(mcp, &doc); err != nil || !quietHook {
		t.Fatalf("update did not deliver the quiet package: %s %v", mcp, err)
	}
	l, _, _ := installruntime.ReadOwnership(r.ControlRoot)
	rec, _ := readReceipt(r.ControlRoot, l)
	// UAP points the server at its delivered copy of the bundled binary.
	server := doc.MCPServers[qoderpackage.QuietServer]
	if len(doc.MCPServers) != 1 || server.Command != filepath.Join(rec.ManagedRoot, "bin", "claude-notifications") || !reflect.DeepEqual(server.Args, []string{"mcp-server", "--integration", "qoder"}) {
		t.Fatalf("delivered MCP server differs: %s", mcp)
	}
	if _, err = os.Stat(server.Command); err != nil {
		t.Fatalf("MCP server command missing after update: %v", err)
	}
	manifest, err := os.ReadFile(filepath.Join(rec.PackageRoot, ".qoder-plugin", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := object(manifest); compact(m["mcpServers"]) != `"./.mcp.json"` {
		t.Fatalf("native manifest does not declare the server: %s", manifest)
	}
	snapshot, err := installruntime.ReadPolicySnapshot(ctx, r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, webhook := ChannelsFromSnapshot(snapshot, r.ControlRoot, rec.Executable, rec.Binding); !webhook {
		t.Fatal("updated receipt does not admit delivery")
	}
	status, err = Inspect(ctx, r)
	if err != nil || status.Status != "installed" {
		t.Fatalf("updated inspection: %+v %v", status, err)
	}

	r.Action = Remove
	mustApply(t, ctx, r)
	data, err := os.ReadFile(filepath.Join(r.ConfigRoot, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	settings, _ := object(data)
	enabled, _ := object(settings["enabledPlugins"])
	if compact(settings["editor"]) != `{"keep":true}` || compact(enabled["foreign@local"]) != "false" || len(enabled[PluginID]) != 0 {
		t.Fatalf("foreign settings lost: %s", data)
	}
	if _, err = os.Stat(rec.PackageRoot); !os.IsNotExist(err) {
		t.Fatal("native package survived removal")
	}
}

// An old install updated to a package without the quiet pieces, the shape the
// Windows package keeps, still verifies, delivers and removes. It runs the host
// binary, so it does not prove that the Windows build leaves the pieces out.
func TestQoderOldInstallUpdatesToPackageWithoutQuiet(t *testing.T) {
	r, ctx := fixture(t)
	buildPackage = buildOldPackage
	t.Cleanup(func() { buildPackage = qoderpackage.Build })
	mustApply(t, ctx, r)
	r.Action = Update
	mustApply(t, ctx, r)
	if mcp, quietHook := installedQuietShape(t, r); mcp != nil || quietHook {
		t.Fatalf("package without quiet gained the quiet pieces: %s %v", mcp, quietHook)
	}
	l, _, err := installruntime.ReadOwnership(r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := readReceipt(r.ControlRoot, l)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := installruntime.ReadPolicySnapshot(ctx, r.ControlRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, webhook := ChannelsFromSnapshot(snapshot, r.ControlRoot, rec.Executable, rec.Binding); !webhook {
		t.Fatal("updated receipt does not admit delivery")
	}
	if status, err := Inspect(ctx, r); err != nil || status.Status != "installed" || !status.Webhook {
		t.Fatalf("updated inspection: %+v %v", status, err)
	}
	r.Action = Remove
	mustApply(t, ctx, r)
	if _, err = os.Stat(rec.PackageRoot); !os.IsNotExist(err) {
		t.Fatal("native package survived removal")
	}
}
