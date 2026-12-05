#!/bin/sh
# Builds the engine bundle the app carries as Contents/Resources/engine (macOS only).
#   engine-bundle.sh <out-dir> <ClaudeNotifier.app>
# <out-dir> must be empty or missing. <ClaudeNotifier.app>.managed-runtime.json must sit
# beside the helper, as swift-notifier/scripts/build-app.sh leaves it.
set -eu
[ $# -eq 2 ] || { echo "usage: engine-bundle.sh <out-dir> <ClaudeNotifier.app>" >&2; exit 2; }
[ -d "$2" ] && [ -f "$2.managed-runtime.json" ] || {
	echo "engine-bundle: need the helper $2 and $2.managed-runtime.json" >&2; exit 1
}
repo=$(cd "$(dirname "$0")/../../.." && pwd)
app=$(cd "$2" && pwd)
mkdir -p "$1"
out=$(cd "$1" && pwd)
[ -z "$(ls -A "$out")" ] || { echo "engine-bundle: $out is not empty" >&2; exit 1; }
cd "$repo"

mkdir -p "$out/.claude-plugin" "$out/bin" "$out/config" "$out/skills/agent-notifications" "$out/scripts"
for file in .claude-plugin/plugin.json bin/hook-wrapper.sh bin/codex-hook-wrapper.sh bin/install.sh \
	config/config.json skills/agent-notifications/SKILL.md scripts/iterm2-select-tab.py claude_icon.png LICENSE; do
	cp "$file" "$out/$file"
done
cp -R sounds portable-package "$out/"
ditto "$app" "$out/bin/ClaudeNotifier.app"
cp "$app.managed-runtime.json" "$out/bin/ClaudeNotifier.app.managed-runtime.json"

# cgo is off by default when cross-compiling, and without a target it requires the build host's macOS.
for arch in arm64 amd64; do
	GOOS=darwin GOARCH=$arch CGO_ENABLED=1 MACOSX_DEPLOYMENT_TARGET=12.0 \
		CGO_CFLAGS=-mmacosx-version-min=12.0 CGO_LDFLAGS=-mmacosx-version-min=12.0 \
		go build -trimpath -ldflags="-s -w" -o "$out/bin/claude-notifications-darwin-$arch" ./cmd/claude-notifications
done

# The engine refuses a managed file over 32 MiB (internal/installruntime/path.go).
big=$(find "$out" -type f -size +33554432c)
[ -z "$big" ] || { printf 'engine-bundle: over the 32 MiB limit for a managed file:\n%s\n' "$big" >&2; exit 1; }
echo "Built $out"
