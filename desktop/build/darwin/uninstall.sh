#!/usr/bin/env bash
# Uninstalls Agent Chime: takes its hooks out through the engine, unregisters
# its apps, and moves its folders to the Trash (mv into ~/.Trash, never rm).
usage() {
	cat <<'USAGE'
usage: uninstall.sh [--yes] [--wait-pid <pid>] [--app <bundle>] [--claude <path>] [--help]
  --yes            do not ask for confirmation
  --wait-pid <pid> wait for this process (the app) to exit first, up to 30 s
  --app <bundle>   the app bundle to remove (default /Applications/agent-chime.app)
  --claude <path>  the claude command (default: PATH and the usual install places)
  --help           print this and change nothing
USAGE
}
set -euo pipefail

YES=0 WAIT_PID="" CLAUDE="" APP="${AGENT_CHIME_APP:-/Applications/agent-chime.app}"
while [ $# -gt 0 ]; do
	case "$1" in
	--yes) YES=1 ;;
	--wait-pid) WAIT_PID="${2:?--wait-pid needs a pid}"; shift ;;
	--app) APP="${2:?--app needs a path}"; shift ;;
	--claude) CLAUDE="${2:?--claude needs a path}"; shift ;;
	--help) usage; exit 0 ;;
	*) usage >&2; exit 2 ;;
	esac
	shift
done

# A seam without a home would move the real folders into a test's place.
if [ -z "${AGENT_CHIME_HOME:-}" ] && [ -n "${AGENT_CHIME_TRASH:-}${AGENT_CHIME_LSREGISTER:-}${AGENT_CHIME_APP:-}" ]; then
	echo "uninstall: refusing: a test seam is set but AGENT_CHIME_HOME is not" >&2
	exit 2
fi
H="${AGENT_CHIME_HOME:-$HOME}"
ROOT="$H/Library/Application Support/agent-notifications"
LSREGISTER="${AGENT_CHIME_LSREGISTER:-/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister}"
CLAUDE_CACHE="$H/.claude/plugins/cache/agent-chime"
PLUGIN="claude-notifications-go@agent-chime"
case "$(uname -m)" in x86_64) ARCH=amd64 ;; *) ARCH=arm64 ;; esac
ENGINE_NAME="claude-notifications-darwin-$ARCH"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT # only the engine copy made below

ENGINE="" ORIGINAL=0 KEEP_CLAUDE_CACHE=0 TRASH_FAILED=0
REMOVED=() SKIPPED=() LEFT=() TRASHED=()
note() { printf '%s\n' "$*"; }

pids() { # processes of the app and of the helpers under native/
	pgrep -f "$APP/Contents/MacOS/agent-chime( |\$)" || true
	pgrep -f "$ROOT/native/.*\.app/Contents/MacOS/" || true
}

wait_gone() { # wait_gone <seconds>: until no app or helper process is left
	local i
	for ((i = 0; i < $1 * 5; i++)); do
		[ -z "$(pids)" ] && return 0
		sleep 0.2
	done
	[ -z "$(pids)" ]
}

find_claude() {
	[ -n "$CLAUDE" ] && return 0
	local d dirs
	IFS=: read -ra dirs <<<"$PATH:$H/.local/bin:$H/.claude/local:/opt/homebrew/bin:/usr/local/bin"
	for d in "${dirs[@]}"; do
		case "$d" in /*) [ -x "$d/claude" ] && { CLAUDE="$d/claude"; return 0; } ;; esac
	done
	return 0
}

claude_plugins() { (cd "$H" && "$CLAUDE" plugin list 2>&1) || true; }

# The original is here when its Claude plugin is installed or its Codex plugin is enabled.
detect_original() {
	local list codex="$H/.codex/config.toml"
	[ -n "$CLAUDE" ] && list=$(claude_plugins) || list=""
	if printf '%s\n' "$list" | grep 'claude-notifications-go@' | grep -qv "@agent-chime"; then ORIGINAL=1; fi
	if [ -f "$codex" ] && awk '/^\[/ { in_p = ($0 ~ /^\[plugins\.["'\'']claude-notifications-go@claude-notifications-go["'\'']\]/) }
		in_p && /^[ \t]*enabled[ \t]*=[ \t]*true/ { found = 1 } END { exit !found }' "$codex"; then ORIGINAL=1; fi
}

plan() {
	note "Agent Chime will be uninstalled:"
	note "  - stop the app and its helpers"
	if [ "$ORIGINAL" = 1 ]; then
		note "  - the original installation is also here: only Agent Chime's own pieces are removed"
		note "    (its app, WebKit and Caches folders, and $PLUGIN with its cache);"
		note "    the shared folder, native/ and other agents' hooks stay"
	else
		note "  - remove its hooks from Claude Code, Codex, Gemini CLI and OpenCode"
		note "  - move the app, its folders and the control root to the Trash"
	fi
}

confirm() {
	[ "$YES" = 1 ] && return 0
	if [ ! -t 0 ]; then
		echo "uninstall: not a terminal and no --yes: nothing changed" >&2
		exit 1
	fi
	read -r -p "Continue? [y/N] " answer
	case "$answer" in [yY]*) ;; *) echo "Cancelled."; exit 1 ;; esac
}

# Step 1
stop_app() {
	local i
	if [ -n "$WAIT_PID" ]; then
		for ((i = 0; i < 150; i++)); do kill -0 "$WAIT_PID" 2>/dev/null || break; sleep 0.2; done
	fi
	[ -z "$(pids)" ] && return 0
	pids | xargs kill -TERM 2>/dev/null || true
	if ! wait_gone 10; then
		pids | xargs kill -KILL 2>/dev/null || true
		wait_gone 2 || { echo "uninstall: Agent Chime is still running; nothing was moved" >&2; exit 1; }
	fi
	REMOVED+=("stopped running processes")
}

# Step 2: copied away first, because removing the last agent or Claude's plugin can delete the original file.
find_engine() {
	local src="$APP/Contents/Resources/engine/bin/$ENGINE_NAME" rr
	if [ ! -x "$src" ]; then
		rr=$(plutil -extract RuntimeRoot raw "$ROOT/ownership.json" 2>/dev/null || true)
		src="$rr/bin/$ENGINE_NAME"
	fi
	if [ -x "$src" ] && [ -f "$src" ]; then
		cp "$src" "$WORK/engine" && ENGINE="$WORK/engine"
	fi
	[ -n "$ENGINE" ] || SKIPPED+=("agents: no engine found, so no hooks were taken out")
}

engine() { "$ENGINE" "$@" --control-root "$ROOT"; }

remove_simple() { # remove_simple <label> <engine args...>
	local label="$1" out
	shift
	if out=$(engine "$@" 2>&1); then REMOVED+=("$label"); else SKIPPED+=("$label: failed, left in place ($(printf '%s' "$out" | head -n 1))"); fi
}

remove_codex() {
	local out
	if out=$(engine setup-codex --remove 2>&1); then
		REMOVED+=("Codex hooks")
	elif printf '%s' "$out" | grep -q 'unknown option: --remove'; then
		SKIPPED+=("Codex: open /hooks in Codex and remove the Agent Chime entries.")
	else
		SKIPPED+=("Codex: failed, left in place ($(printf '%s' "$out" | head -n 1))")
	fi
}

# The runtime first, then the plugin and marketplace, as the app does. The runtime
# folder is Claude's cache, so Claude's own removal must come after it.
remove_claude() {
	local cr listed="" prep="$ROOT/runtime/bin"
	if [ -n "$ENGINE" ]; then
		cr=$(plutil -extract Consumers.claude-hooks.RuntimeRoot raw "$ROOT/ownership.json" 2>/dev/null || true)
		case "$cr" in
		"$CLAUDE_CACHE"/*) remove_simple "Claude Code runtime" internal-install-runtime --remove --consumer claude-hooks --target "$cr/bin" ;;
		esac
		if [ -f "$ROOT/ownership.json" ]; then
			engine internal-install-runtime --remove --consumer agent-chime-runtime-preparation --target "$prep" >/dev/null 2>&1 || true
		fi
	fi
	if [ -z "$CLAUDE" ]; then
		KEEP_CLAUDE_CACHE=1
		SKIPPED+=("Claude Code: claude not found, so its plugin was not checked")
		return 0
	fi
	listed=$(claude_plugins | grep -c "$PLUGIN" || true)
	if [ "$listed" -eq 0 ]; then return 0; fi
	if (cd "$H" && "$CLAUDE" plugin uninstall "$PLUGIN" >/dev/null 2>&1); then
		REMOVED+=("Claude Code plugin $PLUGIN")
		(cd "$H" && "$CLAUDE" plugin marketplace remove agent-chime >/dev/null 2>&1) || SKIPPED+=("Claude Code: marketplace agent-chime not removed")
	else
		KEEP_CLAUDE_CACHE=1
		SKIPPED+=("Claude Code: plugin uninstall failed, its cache was kept")
	fi
}

# Step 3
remove_agents() {
	if [ "$ORIGINAL" = 0 ] && [ -n "$ENGINE" ]; then
		remove_simple "OpenCode hooks" setup-opencode remove
		remove_simple "Gemini CLI hooks" setup-gemini remove
		remove_codex
	elif [ "$ORIGINAL" = 1 ]; then
		LEFT+=("Codex, Gemini CLI and OpenCode hooks (shared with the original)")
	fi
	remove_claude
}

# Step 4
unregister() {
	local app
	[ -x "$LSREGISTER" ] || return 0
	for app in "$ROOT"/native/*.app "$APP"; do
		[ "$ORIGINAL" = 1 ] && [ "$app" != "$APP" ] && continue
		[ -e "$app" ] && "$LSREGISTER" -u "$app" >/dev/null 2>&1 || true
	done
}

trash_one() { # moves one path to the Trash under a unique name
	local src="$1" dest
	if [ -n "${AGENT_CHIME_TRASH:-}" ]; then "$AGENT_CHIME_TRASH" "$src"; return; fi
	mkdir -p "$H/.Trash"
	dest="$H/.Trash/$(basename "$src")"
	[ -e "$dest" ] || [ -L "$dest" ] && dest="$dest.$(date +%s).$$"
	mv "$src" "$dest"
}

trash_all() { # trash_all <label>
	local p
	for p in "${TRASHED[@]}"; do
		if [ -e "$p" ] || [ -L "$p" ]; then
			if trash_one "$p"; then REMOVED+=("$1 $p"); else TRASH_FAILED=1; SKIPPED+=("could not move to the Trash: $p"); fi
		fi
	done
}

# Step 5
trash_paths() {
	TRASHED=("$APP" "$H/Library/WebKit/io.github.k97.agent-chime" "$H/Library/Caches/io.github.k97.agent-chime"
		"$H/Library/Caches/agent-chime" "$H/Library/Application Support/agent-chime")
	[ "$ORIGINAL" = 1 ] || TRASHED+=("$ROOT")
	[ "$KEEP_CLAUDE_CACHE" = 1 ] || TRASHED+=("$CLAUDE_CACHE")
	trash_all "trashed"
}

# Step 6: the app may have written something back
recheck_and_report() {
	local p
	for p in "${TRASHED[@]}"; do
		[ -e "$p" ] || [ -L "$p" ] || continue
		if trash_one "$p"; then REMOVED+=("trashed again (came back): $p"); else TRASH_FAILED=1; SKIPPED+=("came back and could not be moved: $p"); fi
	done
	if [ "$ORIGINAL" = 1 ]; then LEFT+=("$ROOT and its native/ helpers (shared with the original)"); fi
	[ -e "$H/.codex/claude-notifications-go" ] && LEFT+=("$H/.codex/claude-notifications-go (Codex's install copy; remove it yourself if it is Agent Chime's)")
	report
	[ "$TRASH_FAILED" = 0 ]
}

report() {
	local x
	echo
	if [ ${#REMOVED[@]} -eq 0 ]; then echo "Removed: nothing was found."; else echo "Removed:"; for x in "${REMOVED[@]}"; do echo "  $x"; done; fi
	if [ ${#SKIPPED[@]} -gt 0 ]; then echo "Skipped:"; for x in "${SKIPPED[@]}"; do echo "  $x"; done; fi
	if [ ${#LEFT[@]} -gt 0 ]; then echo "Left:"; for x in "${LEFT[@]}"; do echo "  $x"; done; fi
}

main() {
	find_claude
	detect_original
	plan
	confirm
	stop_app
	find_engine
	remove_agents
	unregister
	trash_paths
	recheck_and_report
}
main
