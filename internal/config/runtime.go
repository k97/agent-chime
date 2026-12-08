package config

import (
	"os"
	"path/filepath"
)

// ConsumerVersion is this build's release version. The CLI reports it.
var ConsumerVersion = "2.0.0"

// ConsumerContext keeps resource discovery separate from canonical selection.
// A bundle is historical evidence, never a runtime fallback.
func ConsumerContext(pluginRoot string) (AssetContext, LegacyContext) {
	assets := AssetContext{PluginRoot: pluginRoot, LookupEnv: os.LookupEnv}
	legacy := LegacyContext{}
	seen := map[string]bool{}
	add := func(p string) {
		if !filepath.IsAbs(p) || seen[p] {
			return
		}
		seen[p] = true
		legacy.Candidates = append(legacy.Candidates, HistoricalCandidate{Path: p})
	}
	if pluginRoot != "" {
		add(filepath.Join(pluginRoot, "config", "config.json"))
	}
	for _, key := range []string{"CLAUDE_CONFIG_DIR", "CLAUDE_HOME"} {
		if root := os.Getenv(key); root != "" {
			add(filepath.Join(root, "claude-notifications-go", "config.json"))
		}
	}
	return assets, legacy
}

// ConsumerDiagnostics reports legacy metadata conflicts by names only.
func ConsumerDiagnostics() []Diagnostic {
	a, b := os.Getenv("CLAUDE_CONFIG_DIR"), os.Getenv("CLAUDE_HOME")
	if a != "" && b != "" && a != b {
		return []Diagnostic{{Code: ConfigEnvConflict}}
	}
	return nil
}

// ValidationAssets validates storage structure without requiring the invoking
// shell to possess runtime credentials. The effective value is discarded; raw
// placeholders stay in the document. Hook reads still use ConsumerContext.
func ValidationAssets(pluginRoot string) AssetContext {
	return AssetContext{PluginRoot: pluginRoot, LookupEnv: func(string) (string, bool) { return "CONFIG_ENV_PLACEHOLDER", true }}
}
