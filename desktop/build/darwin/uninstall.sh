#!/usr/bin/env bash
# Uninstalls Agent Chime: takes its hooks out through the engine, unregisters
# its apps, and moves its folders to the Trash (mv into ~/.Trash, never rm).
usage() {
	cat <<'USAGE'
usage: uninstall.sh [--yes] [--original] [--wait-pid <pid>] [--app <bundle>] [--claude <path>] [--help]
  --yes            do not ask for confirmation
  --original       the app says the original installation is here: keep what it shares
  --wait-pid <pid> wait for this process (the app) to exit first, up to 30 s
  --app <bundle>   the app bundle to remove (default /Applications/Agent Chime.app, else
                   /Applications/agent-chime.app, where in-app updates keep older installs)
  --claude <path>  the claude command (default: PATH and the usual install places)
  --help           print this and change nothing
USAGE
}
set -euo pipefail

# As root it would not stop the user's app and would rewrite their agents' files as root. AGENT_CHIME_UID is a test seam.
if [ "${AGENT_CHIME_UID:-$(id -u)}" = 0 ]; then
	echo "uninstall: run this as your own user, not with sudo." >&2
	exit 2
fi

YES=0 FORCE_ORIGINAL=0 CODEX_APP_CHECKED=0 WAIT_PID="" CLAUDE="" APP="${AGENT_CHIME_APP:-/Applications/Agent Chime.app}" APP_GIVEN=0
# The Wails updater swaps into the running bundle's path, so installs from before the rename keep the old name.
# A test seam for the default drops the real old path unless AGENT_CHIME_OLD_APP names one.
OLD_APP=/Applications/agent-chime.app
[ -z "${AGENT_CHIME_APP:-}" ] || OLD_APP=""
OLD_APP="${AGENT_CHIME_OLD_APP:-$OLD_APP}"
while [ $# -gt 0 ]; do
	case "$1" in
	--yes) YES=1 ;;
	--original) FORCE_ORIGINAL=1 ;;
	# Internal, left out of usage: only the app passes it, after checking the config is a shipped template, which this script cannot.
	--codex-copy-ours) CODEX_APP_CHECKED=1 ;;
	--wait-pid) WAIT_PID="${2:?--wait-pid needs a pid}"; shift ;;
	--app) APP="${2:?--app needs a path}"; APP_GIVEN=1; shift ;;
	--claude) CLAUDE="${2:?--claude needs a path}"; shift ;;
	--help) usage; exit 0 ;;
	*) usage >&2; exit 2 ;;
	esac
	shift
done

# A seam without a home would move the real folders into a test's place.
if [ -z "${AGENT_CHIME_HOME:-}" ] && [ -n "${AGENT_CHIME_TRASH:-}${AGENT_CHIME_LSREGISTER:-}${AGENT_CHIME_APP:-}${AGENT_CHIME_OLD_APP:-}" ]; then
	echo "uninstall: refusing: a test seam is set but AGENT_CHIME_HOME is not" >&2
	exit 2
fi
H="${AGENT_CHIME_HOME:-$HOME}"
case "$H" in "" | /) echo "uninstall: refusing: the home folder is empty or /" >&2; exit 2 ;; esac
APP="${APP%/}"
# validate_app still demands Agent Chime's bundle ID, so a foreign bundle at the old name is left alone.
OLDER_COPY=""
if [ "$APP_GIVEN" = 0 ] && [ -n "$OLD_APP" ] && [ -e "$OLD_APP" ]; then
	if [ ! -e "$APP" ]; then APP="$OLD_APP"; else OLDER_COPY="$OLD_APP"; fi
fi
CLAUDE_DIR="${CLAUDE_CONFIG_DIR:-$H/.claude}"
CODEX_DIR="${CODEX_HOME:-$H/.codex}"
HELPER_ID=io.github.k97.agent-chime.notifier APP_ID=io.github.k97.agent-chime
ROOT="$H/Library/Application Support/agent-notifications"
LSREGISTER="${AGENT_CHIME_LSREGISTER:-/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister}"
CLAUDE_CACHE="$CLAUDE_DIR/plugins/cache/agent-chime"
PLUGINS_FILE="$CLAUDE_DIR/plugins/installed_plugins.json"
PLUGIN="claude-notifications-go@agent-chime"
case "$(uname -m)" in x86_64) ARCH=amd64 ;; *) ARCH=arm64 ;; esac
ENGINE_NAME="claude-notifications-darwin-$ARCH"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT # only the engine copy made below

ENGINE="" ORIGINAL=0 APP_OK=0 KEEP_CLAUDE_CACHE=0 TRASH_FAILED=0 CODEX_COPY_OURS=0
REMOVED=() SKIPPED=() LEFT=() TRASHED=() WHY=() SOUNDS=()
note() { printf '%s\n' "$*"; }

regex_escape() { printf '%s' "$1" | sed 's/[][\.*^$+?(){}|]/\\&/g'; }

pids() { # processes of the app and, unless the original shares them, of the helpers under native/
	[ "$APP_OK" = 0 ] || case "$APP" in *.app) pgrep -U "$(id -u)" -f "$(regex_escape "$APP")/Contents/MacOS/agent-chime( |\$)" || true ;; esac
	[ "$ORIGINAL" = 1 ] || pgrep -U "$(id -u)" -f "$(regex_escape "$ROOT")/native/.*\.app/Contents/MacOS/" || true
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

plist_id() { plutil -extract CFBundleIdentifier raw "$1/Contents/Info.plist" 2>/dev/null || true; }

# plutil may reject JSON null (Go writes it for empty fields) on older macOS, so a copy with null as {} is read.
# Go writes it indented ("Field": null, newline after the value) or compact; both are matched.
# shortcut: this also rewrites a ': null,' inside a string value, which is harmless for the fields read here.
LF="$WORK/ledger.json"
refresh_ledger() {
	rm -f "$LF"
	[ -e "$ROOT/ownership.json" ] || return 0
	sed -E 's/(:[[:space:]]*)null([[:space:]]*(,|\}|$))/\1{}\2/g' "$ROOT/ownership.json" >"$LF" 2>/dev/null || : >"$LF"
}

ledger() { refresh_ledger; plutil -extract "$1" raw -o - "$LF" 2>/dev/null; }

# Any one of these means the original is here. They only ever set ORIGINAL, never clear it.
detect_original() {
	local consumers native id
	refresh_ledger
	if [ "$FORCE_ORIGINAL" = 1 ]; then ORIGINAL=1; WHY+=("the app reported the original installation"); fi
	if [ -f "$PLUGINS_FILE" ] && grep -o '"claude-notifications-go@[^"]*"' "$PLUGINS_FILE" | grep -qv '@agent-chime"'; then
		ORIGINAL=1; WHY+=("the original's Claude Code plugin is installed")
	fi
	if [ -f "$CODEX_DIR/config.toml" ] && awk '/^\[/ { in_p = ($0 ~ /^\[plugins\.["'\'']claude-notifications-go@claude-notifications-go["'\'']\]/) }
		in_p && /^[ \t]*enabled[ \t]*=[ \t]*true/ { found = 1 } END { exit !found }' "$CODEX_DIR/config.toml"; then
		ORIGINAL=1; WHY+=("the original's Codex plugin is enabled")
	fi
	# Codex hooks of ours with no Codex entry in a readable, settled record: only the original leaves that.
	# A record that exists but cannot be read or parsed: cannot tell whose it is, so keep it.
	if [ -e "$ROOT/ownership.json" ] && ! plutil -convert json -o /dev/null "$LF" >/dev/null 2>&1; then
		ORIGINAL=1; WHY+=("the record $ROOT/ownership.json cannot be read, so whose it is cannot be told")
	fi
	if { [ ! -f "$LF" ] || plutil -convert json -o /dev/null "$LF" >/dev/null 2>&1; } && [ ! -e "$ROOT/transaction.json" ] &&
		! plutil -type PendingMutation "$LF" >/dev/null 2>&1 &&
		! plutil -extract Consumers json -o - "$LF" 2>/dev/null | grep -q '"codex:' &&
		[ -f "$CODEX_DIR/hooks.json" ] && grep -qF "$CODEX_DIR/claude-notifications-go/" "$CODEX_DIR/hooks.json"; then
		ORIGINAL=1; WHY+=("Codex hooks without a Codex entry in the record")
	fi
	# The record's helper decides: not ours means the original's. Consumers but no readable helper: fail closed.
	consumers=$(plutil -extract Consumers json -o - "$LF" 2>/dev/null || true)
	if [ -n "$consumers" ] && [ "$consumers" != "{}" ]; then
		native=$(ledger Native.Path || true)
		id=""
		[ -z "$native" ] || id=$(plist_id "$native")
		if [ -z "$id" ]; then
			ORIGINAL=1; WHY+=("the record has agents but no readable helper, so whose it is cannot be told")
		elif [ "$id" != "$HELPER_ID" ]; then
			ORIGINAL=1; WHY+=("the record's helper is not Agent Chime's ($id)")
		fi
	fi
}

# Only a bundle that is Agent Chime's is moved, unregistered or run.
validate_app() {
	[ -e "$APP" ] || return 0
	if [ "${APP%.app}" != "$APP" ] && [ "$(plist_id "$APP")" = "$APP_ID" ]; then APP_OK=1; else SKIPPED+=("app $APP: not an Agent Chime bundle, left alone"); fi
}

plan() {
	note "Agent Chime will be uninstalled:"
	note "  - stop the app and its helpers"
	if [ "$ORIGINAL" = 1 ]; then
		note "  - the original installation is also here: only Agent Chime's own pieces are removed"
		note "    (its app, WebKit and Caches folders, and $PLUGIN with its cache);"
		note "    the shared folder, native/ and other agents' hooks stay. Why: ${WHY[*]}"
	else
		note "  - remove its hooks from Claude Code, Codex, Gemini CLI, Antigravity and OpenCode"
		note "  - move the app, its folders and the control root to the Trash"
		if [ "$CODEX_COPY_OURS" != 0 ]; then note "  - move its Codex plugin copy, $CODEX_DIR/claude-notifications-go, to the Trash"; fi
	fi
	sound_cache
	[ "${#SOUNDS[@]}" = 0 ] || note "  - move Agent Chime's prepared notification sounds and their temporary files (~/Library/Sounds/agent-chime-* and .agent-chime-*) to the Trash"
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
	if [ "$APP_OK" = 0 ] || [ ! -x "$src" ]; then
		rr=$(ledger RuntimeRoot || true)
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
	if out=$(engine "$@" 2>&1); then REMOVED+=("$label"); else SKIPPED+=("$label: failed, left in place ($(printf '%s' "$out" | head -n 1))"); return 1; fi
}

# remove_agent <consumer> <label> <engine args...>: an old engine without the command, and a record
# that never had the consumer, means the app never set this agent up: nothing to report.
remove_agent() {
	local consumer="$1" label="$2" out
	shift 2
	if out=$(engine "$@" 2>&1); then REMOVED+=("$label"); return 0; fi
	if printf '%s' "$out" | grep -q 'unknown command: setup-' && ! ledger "Consumers.$consumer" >/dev/null; then return 0; fi
	SKIPPED+=("$label: failed, left in place ($(printf '%s' "$out" | head -n 1))")
	return 1
}

remove_codex() {
	local out
	if out=$(engine setup-codex --remove 2>&1); then
		REMOVED+=("Codex hooks")
	elif printf '%s' "$out" | grep -q 'unknown option: --remove'; then
		SKIPPED+=("Codex: open /hooks in Codex and remove the Agent Chime entries.")
	else
		SKIPPED+=("Codex: failed, left in place ($(printf '%s' "$out" | head -n 1)); open /hooks in Codex and remove the Agent Chime entries.")
	fi
}

# The runtime first, then the plugin and marketplace, as the app does. The runtime
# folder is Claude's cache, so Claude's own removal must come after it.
remove_claude() {
	local cr listed=0 prep="$ROOT/runtime/bin"
	if [ -n "$ENGINE" ]; then
		cr=$(ledger Consumers.claude-hooks.RuntimeRoot || true)
		case "$cr" in
		"$CLAUDE_CACHE"/*)
			if ! remove_simple "Claude Code runtime" internal-install-runtime --remove --consumer claude-hooks --target "$cr/bin"; then
				KEEP_CLAUDE_CACHE=1
				return 0
			fi ;;
		esac
		if [ -f "$ROOT/ownership.json" ]; then
			engine internal-install-runtime --remove --consumer agent-chime-runtime-preparation --target "$prep" >/dev/null 2>&1 || true
		fi
	fi
	if [ -f "$PLUGINS_FILE" ] && grep -qF "\"$PLUGIN\"" "$PLUGINS_FILE"; then listed=1; fi
	if [ "$listed" = 0 ]; then return 0; fi
	if [ -z "$CLAUDE" ]; then
		KEEP_CLAUDE_CACHE=1
		SKIPPED+=("Claude Code: claude not found, so $PLUGIN was not uninstalled")
		return 0
	fi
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
		remove_agent opencode-notifications "OpenCode hooks" setup-opencode remove || true
		remove_agent gemini-notifications "Gemini CLI hooks" setup-gemini remove || true
		remove_agent antigravity-notifications "Antigravity hooks" setup-antigravity remove || true
		remove_codex
	elif [ "$ORIGINAL" = 1 ]; then
		LEFT+=("Codex, Gemini CLI, Antigravity and OpenCode hooks (shared with the original)")
	fi
	remove_claude
}

# Step 4
unregister() {
	local app
	[ -x "$LSREGISTER" ] || return 0
	for app in "$ROOT"/native/*.app "$APP"; do
		if [ "$app" = "$APP" ]; then [ "$APP_OK" = 1 ] || continue; elif [ "$ORIGINAL" = 1 ]; then continue; fi
		[ -e "$app" ] && "$LSREGISTER" -u "$app" >/dev/null 2>&1 || true
	done
}

trash_one() { # moves one path to the Trash under a unique name
	local src="$1" dest n=0
	if [ -n "${AGENT_CHIME_TRASH:-}" ]; then "$AGENT_CHIME_TRASH" "$src"; return; fi
	mkdir -p "$H/.Trash"
	dest="$H/.Trash/$(basename "$src")"
	while [ -e "$dest" ] || [ -L "$dest" ]; do n=$((n + 1)); dest="$H/.Trash/$(basename "$src") $n"; done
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

# Asked once in main, before any removal: the last one deletes the ledger's files (plugin.json) and keeps the user's config/config.json.
codex_copy_ours() { grep -qF '"homepage": "https://github.com/k97/agent-chime"' "$CODEX_DIR/claude-notifications-go/.claude-plugin/plugin.json" 2>/dev/null; }

# What the app's removals leave: folders, config/config.json and its empty lock. The app checked the config is a
# shipped template (that list is in Go); this checks again that nothing else came in since.
codex_skeleton() {
	local d="$CODEX_DIR/claude-notifications-go"
	[ -d "$d" ] && [ ! -L "$d" ] && [ -z "$(cd "$d" && find . ! -type d ! \( -type f \( -path ./config/config.json -o -path ./config/config.json.lock -empty \) \) -print -quit)" ]
}

codex_still_ours() { # 1: plugin.json said so at the start; 2: the app said so, before its removals
	case "$CODEX_COPY_OURS" in
	1) [ ! -e "$CODEX_DIR/claude-notifications-go/.claude-plugin/plugin.json" ] || codex_copy_ours ;; # the original may have installed while the prompt waited
	2) codex_skeleton ;;
	*) return 1 ;;
	esac
}

# The helper's prepared sounds, rebuilt on demand. Other apps and the user keep sounds here too, so only our prefix.
# Sets SOUNDS to the helper's cache: agent-chime-*.caf, plus the hidden .agent-chime-* temp files a crash leaves.
sound_cache() {
	local f
	SOUNDS=()
	for f in "$H"/Library/Sounds/agent-chime-*.caf "$H"/Library/Sounds/.agent-chime-*; do [ ! -e "$f" ] || SOUNDS+=("$f"); done
}

# Step 5
trash_paths() {
	TRASHED=("$H/Library/WebKit/io.github.k97.agent-chime" "$H/Library/Caches/io.github.k97.agent-chime"
		"$H/Library/Caches/agent-chime" "$H/Library/Application Support/agent-chime"
		"$H/Library/Preferences/$APP_ID.plist" "$H/Library/HTTPStorages/$APP_ID" "$H/Library/HTTPStorages/$APP_ID.binarycookies"
		"$H/Library/Saved Application State/$APP_ID.savedState")
	[ "$APP_OK" = 0 ] || TRASHED+=("$APP")
	[ "$ORIGINAL" = 1 ] || TRASHED+=("$ROOT")
	[ "$KEEP_CLAUDE_CACHE" = 1 ] || TRASHED+=("$CLAUDE_CACHE")
	if [ "$ORIGINAL" = 0 ] && codex_still_ours; then TRASHED+=("$CODEX_DIR/claude-notifications-go"); fi
	sound_cache
	[ "${#SOUNDS[@]}" = 0 ] || TRASHED+=("${SOUNDS[@]}")
	trash_all "trashed"
}

# Step 6: the app may have written something back
recheck_and_report() {
	local p
	for p in "${TRASHED[@]}"; do
		[ -e "$p" ] || [ -L "$p" ] || continue
		if trash_one "$p"; then REMOVED+=("trashed again (came back): $p"); else TRASH_FAILED=1; SKIPPED+=("came back and could not be moved: $p"); fi
	done
	if [ "$ORIGINAL" = 1 ]; then LEFT+=("$ROOT and its native/ helpers (shared with the original): ${WHY[*]}"); fi
	LEFT+=("copies of the app running from other folders are not stopped")
	if [ -n "$OLDER_COPY" ] && [ "$(plist_id "$OLDER_COPY")" = "$APP_ID" ]; then LEFT+=("an older copy of the app is still at $OLDER_COPY; drag it to the Trash yourself"); fi
	[ -e "$CODEX_DIR/claude-notifications-go" ] && LEFT+=("$CODEX_DIR/claude-notifications-go (Codex's install copy; remove it yourself if it is Agent Chime's)")
	report
	[ "$TRASH_FAILED" = 0 ]
}

report() {
	local x
	echo
	if [ "${#REMOVED[@]}" -eq 0 ]; then echo "Removed: nothing was found."; else echo "Removed:"; for x in "${REMOVED[@]}"; do echo "  $x"; done; fi
	if [ "${#SKIPPED[@]}" -gt 0 ]; then echo "Skipped:"; for x in "${SKIPPED[@]}"; do echo "  $x"; done; fi
	if [ "${#LEFT[@]}" -gt 0 ]; then echo "Left:"; for x in "${LEFT[@]}"; do echo "  $x"; done; fi
}

main() {
	find_claude
	validate_app
	detect_original
	if codex_copy_ours; then CODEX_COPY_OURS=1; elif [ "$CODEX_APP_CHECKED" = 1 ] && codex_skeleton; then CODEX_COPY_OURS=2; fi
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
