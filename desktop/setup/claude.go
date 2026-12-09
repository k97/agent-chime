package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/777genius/agent-notifications/desktop/engine"
	"github.com/777genius/agent-notifications/internal/desktopinstall"
	"github.com/777genius/agent-notifications/internal/installruntime"
)

// The record's names for Claude Code's hooks (the original's own name, reused)
// and for the runtime prepared before Claude Code's first setup.
const (
	ClaudeConsumerID      = "claude-hooks"
	PreparationConsumerID = "agent-chime-runtime-preparation"
)

const (
	// Pinned to the branch moved to each release: the repository's main branch holds the original's plugin.
	marketplaceSource = "k97/agent-chime#claude-marketplace"
	marketplace       = "agent-chime"
	claudePlugin      = "claude-notifications-go@" + marketplace
	claudeTimeout     = 120 * time.Second
	installTimeout    = 300 * time.Second // install.sh downloads the engine and helper
	lsregister        = "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
)

// ClaudeEnv says where Claude Code's setup reads and writes. Claude is the
// absolute path of the claude command; ControlRoot "" means the real default.
type ClaudeEnv struct {
	Claude, ClaudeDir, Bundle, Engine, ControlRoot, Home string
}

// ErrClaudeNotFound is FindClaude's answer when no claude command is found.
var ErrClaudeNotFound = errors.New("Claude Code's command was not found. Open Claude Code once from Terminal, then press Set up again.")

// FindClaude looks for claude on the app's own PATH, then where its installers
// put it; never through a login shell. The runner is not used.
func FindClaude(_ engine.Runner, home string, exists func(string) bool) (string, error) {
	dirs := append(filepath.SplitList(os.Getenv("PATH")), filepath.Join(home, ".local", "bin"), filepath.Join(home, ".claude", "local"), "/opt/homebrew/bin", "/usr/local/bin")
	for _, dir := range dirs {
		if path := filepath.Join(dir, "claude"); filepath.IsAbs(dir) && exists(path) {
			return path, nil
		}
	}
	return "", ErrClaudeNotFound
}

// Claude sets up or repairs Claude Code the way the original installs it: our
// marketplace, claude plugin install, then the bundled engine puts the engine
// and helper in the plugin's folder. Every program runs from the home folder.
func Claude(ctx context.Context, run engine.Runner, e ClaudeEnv) (Report, error) {
	root, err := controlRoot(Env{ControlRoot: e.ControlRoot})
	if err != nil {
		return Report{}, err
	}
	// Claude Code's own hooks could make the record's first commit once its
	// plugin is in, and Claude deletes that folder.
	if err := prepareRuntime(ctx, run, e.Bundle, e.Engine, root); err != nil {
		return Report{}, err
	}
	stage, entry := filepath.Join(e.Bundle, "bin"), filepath.Base(e.Engine)
	claude := claudeRunner(run, e)
	if out, err := claude(ctx, "plugin", "marketplace", "add", marketplaceSource); err != nil {
		if !strings.Contains(strings.ToLower(out), "already") {
			return Report{}, err
		}
		_, _ = claude(ctx, "plugin", "marketplace", "update", marketplace) // fails when already current, as the original's installer allows
	}
	verb := "install"
	if engine.OurClaudePlugin(e.ClaudeDir) != "" {
		verb = "update"
	}
	if _, err := claude(ctx, "plugin", verb, claudePlugin); err != nil {
		return Report{}, err
	}
	plugin := engine.OurClaudePlugin(e.ClaudeDir)
	if !filepath.IsAbs(plugin) {
		return Report{}, errors.New("Claude Code did not install Agent Chime's plugin.")
	}
	// The bundle holds the engine of its own version only; any other version is downloaded by the plugin's installer.
	if v := engine.PluginVersion(plugin); v != "" && v == engine.PluginVersion(e.Bundle) {
		out, err := runEngine(ctx, run, e.Engine, "internal-install-runtime", "--stage", stage, "--target", filepath.Join(plugin, "bin"), "--entry", entry,
			"--require-native", "--relocate-versioned-cache", "--print-native-path", "--control-root", root)
		if err != nil {
			return Report{}, err
		}
		if native := strings.TrimSpace(out); native != "" {
			_, _ = runPlain(ctx, run, claudeTimeout, "macOS", lsregister, nil, "-f", native) // not fatal, as in install.sh
		}
	} else if _, err := runPlain(ctx, run, installTimeout, "The engine download", "/bin/bash", append(claudePATH(e.Claude), "CN_PRODUCT=claude"),
		filepath.Join(plugin, "bin", "install.sh")); err != nil {
		return Report{}, err
	}
	r := Report{SettingsProblem: initSettings(ctx, run, e.Engine)}
	if enabled, _ := engine.ClaudeRegistration(e.ClaudeDir); !enabled {
		return r, errors.New("Agent Chime's plugin is installed but not enabled in Claude Code.")
	}
	if out, err := runEngine(ctx, run, filepath.Join(plugin, "bin", "claude-notifications"), "test-notification", "--probe"); err != nil || strings.TrimSpace(out) != engine.ProbeReply {
		return r, errors.New("Agent Chime's engine in Claude Code's plugin folder did not answer.")
	}
	retirePreparation(ctx, run, e.Engine, root, ClaudeConsumerID)
	return r, nil
}

// prepareRuntime names <control root>/runtime, holding the bundled engine bin,
// as the record's runtime root when it names none yet. The record's first
// commit names its root for good, and every later agent runs its engine from
// there; Codex and Claude Code would name their own folders, which removing
// them, or the agent itself, can delete. So it runs before their first setup.
// Removing the last agent deletes the runtime's files but keeps its root named,
// so an empty record with that root is prepared again.
func prepareRuntime(ctx context.Context, run engine.Runner, bundle, bin, root string) error {
	l, _, err := installruntime.ReadOwnership(root)
	if err != nil {
		return err
	}
	target := filepath.Join(root, "runtime", "bin")
	if shared, err := installruntime.CanonicalPath(filepath.Dir(target)); err != nil {
		return err
	} else if l.RuntimeRoot != "" && (len(l.Consumers) != 0 || l.RuntimeRoot != shared) {
		return nil
	}
	_, err = runEngine(ctx, run, bin, "internal-install-runtime", "--stage", filepath.Join(bundle, "bin"), "--target", target,
		"--entry", filepath.Base(bin), "--consumer", PreparationConsumerID, "--control-root", root)
	return err
}

// retirePreparation removes the preparation entry once consumer is recorded
// beside it: removing the last consumer deletes the runtime. A failure leaves
// an entry that does no harm; the next Set up retires it.
func retirePreparation(ctx context.Context, run engine.Runner, bin, root, consumer string) {
	if l, _, err := installruntime.ReadOwnership(root); err == nil && hasConsumers(l, PreparationConsumerID, consumer) {
		_, _ = runEngine(ctx, run, bin, "internal-install-runtime", "--remove", "--consumer", PreparationConsumerID, "--target", filepath.Join(root, "runtime", "bin"), "--control-root", root)
	}
}

// RemoveClaude removes Agent Chime's own Claude Code setup: its record entry,
// its plugin and its marketplace, never the original's. If the runtime
// removal fails, nothing else runs. Without a claude command only the runtime
// entry is removed.
func RemoveClaude(ctx context.Context, run engine.Runner, e ClaudeEnv) error {
	root, err := controlRoot(Env{ControlRoot: e.ControlRoot})
	if err != nil {
		return err
	}
	l, _, err := installruntime.ReadOwnership(root)
	if err != nil {
		return err
	}
	// The record's own root: a plugin updated inside Claude Code must not block the removal.
	if c, ok := l.Consumers[ClaudeConsumerID]; ok && OurClaudeRoot(c.RuntimeRoot, e.ClaudeDir) {
		if _, err := runEngine(ctx, run, e.Engine, "internal-install-runtime", "--remove", "--consumer", ClaudeConsumerID,
			"--target", filepath.Join(c.RuntimeRoot, "bin"), "--control-root", root); err != nil {
			return err
		}
	}
	if e.Claude == "" { // Claude Code is gone: nothing left to uninstall
		return nil
	}
	claude := claudeRunner(run, e)
	for _, args := range [][]string{{"plugin", "uninstall", claudePlugin}, {"plugin", "marketplace", "remove", marketplace}} {
		out, err := claude(ctx, args...)
		answer := strings.ToLower(out)
		if err != nil && !strings.Contains(answer, "not installed") && !strings.Contains(answer, "not found") {
			return err
		}
	}
	return nil
}

// OurClaudeRoot reports whether a Claude Code runtime root is inside Agent
// Chime's marketplace folder of Claude Code's plugin cache.
func OurClaudeRoot(root, claudeDir string) bool {
	return within(filepath.Join(claudeDir, "plugins", "cache", marketplace), root)
}

// The fail-safe's refusals: OpenCode, Gemini CLI or Antigravity run from Claude Code's
// plugin cache (a Mac set up the old way), or only the record's root is there
// (our plugin installed from Terminal first). Set up from Terminal, Claude
// Code is removed last (RemoveOthersFirst): once it is gone the engine
// forgets that root, and Codex, OpenCode, Gemini CLI and Antigravity wait until then.
const (
	SharedEngine      = "OpenCode, Gemini CLI or Antigravity still use Claude Code's engine. Remove them first."
	SetUpFromTerminal = "Claude Code was set up from Terminal. Remove Claude Code in Agent Chime first, then set these up."
	RemoveOthersFirst = "Claude Code was set up from Terminal. Remove the other agents first, then remove Claude Code."
)

// ClaudeEngineRefusal says why setting up OpenCode, Gemini CLI or Antigravity is refused:
// the record's runtime root, or any of their engines, is inside
// Claude Code's plugin cache, which Claude deletes. "" when nothing is refused.
func ClaudeEngineRefusal(l installruntime.Ledger, claudeDir string) string {
	cache := filepath.Join(claudeDir, "plugins", "cache")
	for _, id := range []string{desktopinstall.OpenCodeConsumerID, desktopinstall.GeminiConsumerID, desktopinstall.AntigravityConsumerID} {
		c := l.Consumers[id]
		if within(cache, c.RuntimeRoot) || len(c.Commands) > 0 && within(cache, c.Commands[0]) {
			return SharedEngine
		}
	}
	if within(cache, l.RuntimeRoot) {
		return SetUpFromTerminal
	}
	return ""
}

// within reports whether path is inside dir, both read with links resolved,
// as the record keeps its paths.
func within(dir, path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	dir, err := installruntime.CanonicalPath(dir)
	if err != nil {
		return false
	}
	if path, err = installruntime.CanonicalPath(path); err != nil {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func hasConsumers(l installruntime.Ledger, ids ...string) bool {
	for _, id := range ids {
		if _, ok := l.Consumers[id]; !ok {
			return false
		}
	}
	return true
}

// claudeRunner runs claude with the app's PATH extended to it, in plain words.
func claudeRunner(run engine.Runner, e ClaudeEnv) func(context.Context, ...string) (string, error) {
	env := claudePATH(e.Claude)
	return func(ctx context.Context, args ...string) (string, error) {
		return runPlain(ctx, run, claudeTimeout, "Claude Code", e.Claude, env, args...)
	}
}

// claudePATH is the app's PATH plus the folders of claude and of what it
// links to: an npm claude starts with #!/usr/bin/env node. An app opened from
// Finder has a short PATH. No entry is empty, which would mean the working folder.
func claudePATH(claude string) []string {
	dirs := []string{os.Getenv("PATH"), filepath.Dir(claude)}
	if real, err := filepath.EvalSymlinks(claude); err == nil {
		dirs = append(dirs, filepath.Dir(real))
	}
	return []string{"PATH=" + strings.Join(slices.DeleteFunc(dirs, func(d string) bool { return d == "" }), string(os.PathListSeparator))}
}
