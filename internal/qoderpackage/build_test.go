package qoderpackage

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	soundassets "github.com/777genius/agent-notifications/sounds"
)

func TestNativeBundleContract(t *testing.T) {
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "final binary")
			body := []byte("exact final platform bytes")
			if err := os.WriteFile(source, body, 0700); err != nil {
				t.Fatal(err)
			}
			req := BuildRequest{Version: "1.49.5", GOOS: goos, GOARCH: "amd64", Executable: source, OutputRoot: filepath.Join(dir, "package with spaces"), Archive: filepath.Join(dir, "bundle.zip")}
			got, err := Build(req)
			if err != nil {
				t.Fatal(err)
			}
			for _, rel := range []string{"plugin.json", ".qoder-plugin/plugin.json"} {
				raw, err := os.ReadFile(filepath.Join(got.Root, rel))
				if err != nil {
					t.Fatal(err)
				}
				var manifest map[string]string
				if err := json.Unmarshal(raw, &manifest); err != nil {
					t.Fatal(err)
				}
				if manifest["name"] != "agent-notifications-qoder" || manifest["version"] != req.Version {
					t.Fatalf("incorrect manifest identity: %v", manifest)
				}
				if rel == "plugin.json" && manifest["$schema"] != "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json" {
					t.Fatalf("standard schema missing: %v", manifest)
				}
				if rel != "plugin.json" && manifest["$schema"] != "" {
					t.Fatal("native manifest must not claim standard schema")
				}
			}
			var hooks struct {
				Hooks map[string][]struct {
					Matcher string
					Async   *bool
					Hooks   []struct {
						Type, Command, Name string
						Args                []string
						Timeout             int
					}
				}
			}
			raw, err := os.ReadFile(filepath.Join(got.Root, "hooks/hooks.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(raw, &hooks); err != nil {
				t.Fatal(err)
			}
			binary := "claude-notifications"
			if goos == "windows" {
				binary += ".exe"
			}
			wantEvents := []struct{ event, matcher string }{
				{"Stop", ""}, {"StopFailure", ""}, {"Notification", ""}, {"PermissionRequest", ""}, {"SubagentStop", ""}, {"TeammateIdle", ""}, {"PreToolUse", "ExitPlanMode|AskUserQuestion"},
			}
			if len(hooks.Hooks) != len(wantEvents) {
				t.Fatalf("unexpected native hook set: %s", raw)
			}
			for _, want := range wantEvents {
				groups := hooks.Hooks[want.event]
				if len(groups) != 1 || groups[0].Async != nil || groups[0].Matcher != want.matcher || len(groups[0].Hooks) != 1 {
					t.Fatalf("unexpected native hook for %s: %s", want.event, raw)
				}
				hook := groups[0].Hooks[0]
				if hook.Timeout < 35 || hook.Type != "command" || hook.Command != "${QODER_PLUGIN_ROOT}/bin/"+binary || hook.Name != "agent-notifications-qoder-"+strings.ToLower(want.event) || !reflect.DeepEqual(hook.Args, []string{"handle-hook", want.event, "--product", "qoder"}) {
					t.Fatalf("unsafe/incorrect command contract for %s: %+v", want.event, hook)
				}
			}
			// Native Qoder substitutes its root in the executable field. Arguments stay
			// separate, so a path with spaces must never acquire shell quotes.
			resolved := strings.ReplaceAll(hooks.Hooks["Stop"][0].Hooks[0].Command, "${QODER_PLUGIN_ROOT}", got.Root)
			actual, err := os.ReadFile(resolved)
			if err != nil || string(actual) != string(body) {
				t.Fatalf("binary substitution: %q %v", actual, err)
			}
			archive, err := zip.OpenReader(got.Archive)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := archive.Close(); err != nil {
					t.Error(err)
				}
			}()
			seen := map[string]bool{}
			for _, file := range archive.File {
				if !file.FileInfo().IsDir() {
					seen[file.Name] = true
				}
				if file.Name == "bin/"+binary && file.Mode().Perm()&0100 == 0 {
					t.Fatal("lost executable permission")
				}
			}
			for _, name := range []string{"plugin.json", ".qoder-plugin/plugin.json", "hooks/hooks.json", "README.md", "THIRD_PARTY_NOTICES.txt", "bin/" + binary} {
				if !seen[name] {
					t.Fatalf("missing %s", name)
				}
			}
			for _, name := range []string{"task-complete.mp3", "review-complete.mp3", "question.mp3", "plan-ready.mp3", "error.mp3"} {
				rel := "sounds/" + name
				builtin, err := soundassets.Builtins.ReadFile(name)
				if err != nil || len(builtin) == 0 {
					t.Fatalf("built-in audio source %s: %v", name, err)
				}
				actual, err := os.ReadFile(filepath.Join(got.Root, "sounds", name))
				if err != nil || !bytes.Equal(actual, builtin) {
					t.Fatalf("native sound payload %s differs from reviewed source: %v", name, err)
				}
				if !seen[rel] {
					t.Fatalf("native archive missing %s", rel)
				}
				var zipped []byte
				for _, entry := range archive.File {
					if entry.Name != rel {
						continue
					}
					reader, err := entry.Open()
					if err != nil {
						t.Fatal(err)
					}
					zipped, err = io.ReadAll(reader)
					closeErr := reader.Close()
					if err != nil || closeErr != nil {
						t.Fatalf("archive sound %s: %v / %v", rel, err, closeErr)
					}
					break
				}
				if !bytes.Equal(zipped, builtin) {
					t.Fatalf("archive sound %s differs from package source", rel)
				}
			}
			if len(seen) != 11 {
				t.Fatalf("unexpected extra runtime/observer: %v", seen)
			}
			if _, err := Build(req); err == nil {
				t.Fatal("overwrote existing package")
			}
		})
	}
}

// Refuse before writing a package: an archive in its own source directory
// would otherwise be walked and copied back into itself.
func TestRejectArchiveInsideOutputRoot(t *testing.T) {
	for _, suffix := range []string{".", "bundle.zip", "nested/bundle.zip"} {
		t.Run(suffix, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "package")
			_, err := Build(BuildRequest{Version: "1.49.5", GOOS: "linux", GOARCH: "amd64", Executable: filepath.Join(base, "unused"), OutputRoot: root, Archive: filepath.Join(root, filepath.FromSlash(suffix))})
			if err == nil || !strings.Contains(err.Error(), "archive must be outside output root") {
				t.Fatalf("inside archive accepted: %v", err)
			}
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Fatalf("package created before refusal: %v", err)
			}
		})
	}
}

func TestRejectArchiveCaseAlias(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case aliases are refused on Darwin and Windows")
	}
	base := t.TempDir()
	root := filepath.Join(base, "package")
	_, err := Build(BuildRequest{Version: "1.49.5", GOOS: "linux", GOARCH: "amd64", Executable: filepath.Join(base, "unused"), OutputRoot: root, Archive: filepath.Join(base, "PACKAGE", "bundle.zip")})
	if err == nil || !strings.Contains(err.Error(), "archive must be outside output root") {
		t.Fatalf("case-alias archive accepted: %v", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("package created before refusal: %v", err)
	}
}

func TestManagedHooksUseExactOwnedRuntimeEntrypoint(t *testing.T) {
	// Chat quiet is not shipped on Windows: a server running inside the UAP tree
	// could leave update or removal half done (docs/QODER.md).
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			quiet := goos != "windows"
			root := t.TempDir()
			source := filepath.Join(root, "verified binary")
			if err := os.WriteFile(source, []byte("TEST final executable"), 0700); err != nil {
				t.Fatal(err)
			}
			control := filepath.Join(root, "shared control")
			executable := filepath.Join(root, "shared runtime", "claude-notifications-"+goos+"-amd64")
			got, err := Build(BuildRequest{Version: "1.49.6", GOOS: goos, GOARCH: "amd64", Executable: source, OutputRoot: filepath.Join(root, "native package"), ManagedControlRoot: control, Binding: "TEST-owned-binding", ManagedExecutable: executable, Quiet: true})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(got.Root, "hooks", "hooks.json"))
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Hooks map[string][]struct {
					Matcher string
					Hooks   []struct {
						Command string
						Args    []string
					}
				}
			}
			if err = json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			events := 7
			if quiet {
				events = 8
			}
			if _, ok := doc.Hooks["PostToolUse"]; ok != quiet || len(doc.Hooks) != events {
				t.Fatalf("managed event set differs: %s", raw)
			}
			for event, groups := range doc.Hooks {
				if len(groups) != 1 || len(groups[0].Hooks) != 1 {
					t.Fatalf("ambiguous managed hook: %s", event)
				}
				hook := groups[0].Hooks[0]
				want := []string{"qoder-event", event, "--control-root", control, "--binding", "TEST-owned-binding"}
				if event == "PostToolUse" {
					want = []string{"qoder-quiet-hook", "--control-root", control, "--binding", "TEST-owned-binding"}
					if groups[0].Matcher != QuietMatcher {
						t.Fatalf("quiet hook matcher: %q", groups[0].Matcher)
					}
				}
				if hook.Command != executable || !reflect.DeepEqual(hook.Args, want) {
					t.Fatalf("managed hook bypassed exact runtime receipt: %+v", hook)
				}
			}
			if !quiet {
				// The BASE (b0f42ec2) Windows inventory and README, byte for byte.
				var files []string
				if err := filepath.WalkDir(got.Root, func(path string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						rel, _ := filepath.Rel(got.Root, path)
						files = append(files, filepath.ToSlash(rel))
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
				sort.Strings(files)
				wantFiles := []string{".qoder-plugin/plugin.json", "README.md", "THIRD_PARTY_NOTICES.txt", "bin/claude-notifications.exe", "hooks/hooks.json", "plugin.json", "sounds/error.mp3", "sounds/plan-ready.mp3", "sounds/question.mp3", "sounds/review-complete.mp3", "sounds/task-complete.mp3"}
				if !reflect.DeepEqual(files, wantFiles) {
					t.Fatalf("windows managed inventory differs from BASE: %v", files)
				}
				readme, err := os.ReadFile(filepath.Join(got.Root, "README.md"))
				if err != nil || string(readme) != "# Agent Chime for Qoder\n\nNative hook notifications: task completion (Stop), unexpected errors (StopFailure),\nquestions (Notification), permission requests (PermissionRequest),\nsubagent completion (SubagentStop), idle teammates (TeammateIdle),\nand plan/question tools (PreToolUse).\nNo MCP observer is installed.\nSee the source docs/QODER.md for configuration and qualification scope.\n" {
					t.Fatalf("windows README differs from BASE: %q %v", readme, err)
				}
				return
			}
			// The portable declaration UAP projects; its command must be bundled.
			raw, err = os.ReadFile(filepath.Join(got.Root, "mcp.json"))
			if err != nil {
				t.Fatal(err)
			}
			var mcp struct {
				Schema     string `json:"$schema"`
				MCPServers map[string]struct {
					Type, Command string
					Args          []string
				}
			}
			if err = json.Unmarshal(raw, &mcp); err != nil {
				t.Fatal(err)
			}
			bundled := "./bin/claude-notifications"
			server, ok := mcp.MCPServers[QuietServer]
			if mcp.Schema != "https://agent-plugins.org/schemas/1.0.0/mcp.schema.json" || len(mcp.MCPServers) != 1 || !ok || server.Type != "stdio" || server.Command != bundled || !reflect.DeepEqual(server.Args, []string{"mcp-server", "--integration", "qoder"}) {
				t.Fatalf("managed MCP server differs: %s", raw)
			}
		})
	}
}

// A managed package gets the quiet pieces only when asked.
func TestBuildWithoutQuietHasNoServer(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "verified binary")
			if err := os.WriteFile(source, []byte("TEST final executable"), 0700); err != nil {
				t.Fatal(err)
			}
			got, err := Build(BuildRequest{Version: "1.49.6", GOOS: goos, GOARCH: "amd64", Executable: source, OutputRoot: filepath.Join(root, "native package"), ManagedControlRoot: filepath.Join(root, "control"), Binding: "TEST-owned-binding", ManagedExecutable: filepath.Join(root, "runtime")})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(got.Root, "hooks", "hooks.json"))
			if err != nil {
				t.Fatal(err)
			}
			var doc struct{ Hooks map[string]json.RawMessage }
			if err = json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			if _, ok := doc.Hooks["PostToolUse"]; ok || len(doc.Hooks) != 7 {
				t.Fatalf("unasked quiet hook: %s", raw)
			}
			if _, err = os.Stat(filepath.Join(got.Root, "mcp.json")); !os.IsNotExist(err) {
				t.Fatalf("unasked MCP server: %v", err)
			}
			readme, err := os.ReadFile(filepath.Join(got.Root, "README.md"))
			if err != nil || !strings.Contains(string(readme), "No MCP observer is installed.") {
				t.Fatalf("README: %q %v", readme, err)
			}
		})
	}
}
