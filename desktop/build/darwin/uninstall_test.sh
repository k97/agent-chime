#!/usr/bin/env bash
# Tests for uninstall.sh. Every case runs in a fresh mktemp home with stubbed tools:
# AGENT_CHIME_HOME is always set, so nothing touches the real home, /Applications or lsregister.
# pgrep is the real one in every case; it only matches paths under the temp app.
set -uo pipefail
SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/uninstall.sh"
case "$(uname -m)" in x86_64) ARCH=amd64 ;; *) ARCH=arm64 ;; esac
ENGINE_NAME="claude-notifications-darwin-$ARCH"
export AGENT_CHIME_UID=1000 # not root, even if the tests are run as root; the root case overrides it
PASS=0 FAIL=0 TMPS=()
trap 'for d in "${TMPS[@]}"; do rm -rf "$d"; done' EXIT

ok() { PASS=$((PASS + 1)); echo "ok   $1"; }
bad() { FAIL=$((FAIL + 1)); echo "FAIL $1: $2"; }
check() { # check <name> <command...>: passes when the command succeeds
	local name="$1"
	shift
	if "$@"; then ok "$name"; else bad "$name" "$*"; fi
}
has() { grep -qF -- "$2" "$1"; }
lacks() { ! grep -qF -- "$2" "$1"; }
before() { # before <file> <a> <b>: line of a precedes line of b
	local a b
	a=$(grep -nF -- "$2" "$1" | head -n1 | cut -d: -f1)
	b=$(grep -nF -- "$3" "$1" | head -n1 | cut -d: -f1)
	[ -n "$a" ] && [ -n "$b" ] && [ "$a" -lt "$b" ]
}

new_case() { # new_case [home folder name]: sets T H APP OLD ROOT LOG and the stubs
	T=$(mktemp -d)
	TMPS+=("$T")
	H="$T/${1:-home}" LOG="$T/log"
	APP="$H/Applications/Agent Chime.app" OLD="$H/Applications/agent-chime.app"
	ROOT="$H/Library/Application Support/agent-notifications"
	mkdir -p "$H" "$T/bin" "$T/trash"
	: >"$LOG"
	export LOG T
	cat >"$T/bin/engine" <<'STUB'
#!/bin/sh
echo "engine $*" >>"$LOG"
case "$*" in
*setup-codex*) [ -n "${ENGINE_OLD:-}" ] && { echo "unknown option: --remove"; exit 1; }
	[ -z "${ENGINE_FAIL_CODEX:-}" ] || { echo "boom"; exit 1; }
	# As the real removals do (the last one deletes the ledger's files): plugin.json goes, the user's config/config.json stays.
	rm -f "$AGENT_CHIME_HOME/.codex/claude-notifications-go/.claude-plugin/plugin.json" ;;
*setup-antigravity*) [ -n "${ENGINE_OLD:-}" ] && { echo "Error: unknown command: setup-antigravity"; exit 1; } ;;
*setup-opencode*) [ -z "${ENGINE_FAIL_OPENCODE:-}" ] || { echo "boom"; exit 1; } ;;
*"consumer claude-hooks"*) [ -z "${ENGINE_FAIL_RUNTIME:-}" ] || exit 1 ;;
esac
exit 0
STUB
	cat >"$T/bin/claude" <<'STUB'
#!/bin/sh
echo "claude $*" >>"$LOG"
case "$*" in
"plugin list") printf '%s\n' "${CLAUDE_LIST:-}" ;;
"plugin uninstall"*) [ -z "${CLAUDE_UNINSTALL_FAIL:-}" ] || exit 1 ;;
esac
exit 0
STUB
	cat >"$T/bin/lsregister" <<'STUB'
#!/bin/sh
echo "lsreg $*" >>"$LOG"
STUB
	cat >"$T/bin/trash" <<'STUB'
#!/bin/sh
if [ -n "${STRAY_PIDFILE:-}" ] && kill -0 "$(cat "$STRAY_PIDFILE")" 2>/dev/null; then echo "trash stray-alive $1" >>"$LOG"; else echo "trash $1" >>"$LOG"; fi
d="$T/trash/$(basename "$1")"; n=0
while [ -e "$d" ]; do n=$((n + 1)); d="$T/trash/$(basename "$1") $n"; done
mv "$1" "$d"
STUB
	chmod +x "$T"/bin/*
	unset ENGINE_OLD ENGINE_FAIL_CODEX ENGINE_FAIL_OPENCODE ENGINE_FAIL_RUNTIME CLAUDE_LIST CLAUDE_UNINSTALL_FAIL STRAY_PIDFILE
}

mkplist() { # mkplist <bundle> <id>
	mkdir -p "$1/Contents"
	printf '<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>%s</string></dict></plist>' "$2" >"$1/Contents/Info.plist"
}

plugins() { # plugins <id>: Claude's record of installed plugins
	mkdir -p "$H/.claude/plugins"
	printf '{"version":2,"plugins":{"%s":[{"scope":"user"}]}}' "$1" >"$H/.claude/plugins/installed_plugins.json"
}

plant_app() { # an app that carries the stub engine
	mkplist "$APP" io.github.k97.agent-chime
	mkdir -p "$APP/Contents/Resources/engine/bin"
	cp "$T/bin/engine" "$APP/Contents/Resources/engine/bin/$ENGINE_NAME"
}

plant_home() {
	mkdir -p "$H/Library/WebKit/io.github.k97.agent-chime" "$H/Library/Caches/io.github.k97.agent-chime" \
		"$H/Library/Caches/agent-chime" "$H/Library/Application Support/agent-chime" \
		"$ROOT/native/A.app" "$ROOT/native/B.app" "$H/.claude/plugins/cache/agent-chime/p/1"
	mkplist "$ROOT/native/A.app" io.github.k97.agent-chime.notifier
	touch "$H/Library/Caches/agent-chime/m1" "$H/Library/Application Support/agent-chime/m2" "$H/.claude/plugins/cache/agent-chime/m3"
	ledger "$H/.claude/plugins/cache/agent-chime/p/1" "$ROOT/native/A.app"
}

ledger() { # ledger <claude runtime root> <helper bundle>
	mkdir -p "$ROOT"
	printf '{"RuntimeRoot":"%s","Native":{"Path":"%s"},"Consumers":{"claude-hooks":{"RuntimeRoot":"%s"}}}' "$1" "$2" "$1" >"$ROOT/ownership.json"
}

run() { # run <args...>: runs the script on the case's home; sets OUT and RC
	[ -z "${CLAUDE_LIST:-}" ] || plugins "$CLAUDE_LIST"
	OUT=$(env -u CODEX_HOME -u CLAUDE_CONFIG_DIR PATH="$T/bin:$PATH" AGENT_CHIME_HOME="$H" AGENT_CHIME_APP="$APP" AGENT_CHIME_OLD_APP="$OLD" AGENT_CHIME_LSREGISTER="$T/bin/lsregister" \
		AGENT_CHIME_TRASH="${TRASH_SEAM-$T/bin/trash}" bash "$SCRIPT" "$@" </dev/null 2>&1)
	RC=$?
}
gone() { local p; for p in "$@"; do [ ! -e "$p" ] || return 1; done; }
trashed() { local p; for p in "$@"; do [ -e "$T/trash/$(basename "$p")" ] || return 1; done; }

# --- cases ---

new_case
run --yes
check "empty home: exits 0" test "$RC" = 0
check "empty home: says nothing was found" has <(echo "$OUT") "nothing was found"

new_case; plant_app; plant_home
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
PATHS=("$APP" "$H/Library/WebKit/io.github.k97.agent-chime" "$H/Library/Caches/io.github.k97.agent-chime"
	"$H/Library/Caches/agent-chime" "$H/Library/Application Support/agent-chime" "$ROOT" "$H/.claude/plugins/cache/agent-chime")
check "full: exits 0" test "$RC" = 0
check "full: engine setup lines in order" bash -c '
	l=$(grep -E "setup-(opencode|gemini|codex)" "$1" | sed "s/ --control-root.*//" | tr "\n" "|")
	[ "$l" = "engine setup-opencode remove|engine setup-gemini remove|engine setup-codex --remove|" ]' _ "$LOG"
check "full: antigravity removed via engine, after gemini" bash -c '
	l=$(grep -E "setup-(gemini|antigravity)" "$1" | sed "s/ --control-root.*//" | tr "\n" "|")
	[ "$l" = "engine setup-gemini remove|engine setup-antigravity remove|" ]' _ "$LOG"
check "full: lsregister -u for each native app and the app" bash -c '
	grep -qF "lsreg -u $2/native/A.app" "$1" && grep -qF "lsreg -u $2/native/B.app" "$1" && grep -qF "lsreg -u $3" "$1"' _ "$LOG" "$ROOT" "$APP"
check "full: runtime removed before plugin uninstall" before "$LOG" "consumer claude-hooks" "claude plugin uninstall"
check "full: marketplace removed after plugin uninstall" before "$LOG" "claude plugin uninstall" "claude plugin marketplace remove"
check "full: runtime removal targets the consumer's own root" has "$LOG" "--target $H/.claude/plugins/cache/agent-chime/p/1/bin"
check "full: every path gone from home" gone "${PATHS[@]}"
check "full: every path present in the trash" trashed "${PATHS[@]}"
check "full: preparation consumer removed" has "$LOG" "agent-chime-runtime-preparation"

new_case; mkdir -p "$H/rt/bin" "$ROOT"
cp "$T/bin/engine" "$H/rt/bin/$ENGINE_NAME"
mkplist "$ROOT/native/A.app" io.github.k97.agent-chime.notifier
printf '{"RuntimeRoot":"%s","Native":{"Path":"%s"},"Consumers":{"x":{}}}' "$H/rt" "$ROOT/native/A.app" >"$ROOT/ownership.json"
run --yes
check "standalone: removes hooks via engine from RuntimeRoot" bash -c 'grep -q "setup-opencode remove" "$1" && grep -q "setup-gemini remove" "$1" && grep -q "setup-codex --remove" "$1"' _ "$LOG"
check "standalone: control root trashed" trashed "$ROOT"

new_case; plant_app; plant_home; mkdir -p "$T/other"; cp "$T/bin/claude" "$T/other/claude"
plugins claude-notifications-go@agent-chime
env -u CODEX_HOME -u CLAUDE_CONFIG_DIR PATH=/usr/bin:/bin AGENT_CHIME_HOME="$H" AGENT_CHIME_APP="$APP" \
	AGENT_CHIME_LSREGISTER="$T/bin/lsregister" AGENT_CHIME_TRASH="$T/bin/trash" bash "$SCRIPT" --yes --claude "$T/other/claude" >/dev/null 2>&1 </dev/null
check "--claude: the given binary is used" has "$LOG" "claude plugin uninstall claude-notifications-go@agent-chime"

new_case; plant_app; plant_home
CLAUDE_LIST="claude-notifications-go@claude-notifications-go" run --yes
check "original claude plugin kept: no uninstall call" lacks "$LOG" "plugin uninstall"
check "original claude plugin kept: no marketplace call" lacks "$LOG" "marketplace"

new_case; plant_app; plant_home
mkdir -p "$H/.codex"
printf '[plugins."claude-notifications-go@claude-notifications-go"]\nenabled = true\n' >"$H/.codex/config.toml"
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "original present: shared folder and hooks kept" bash -c '
	[ -d "$2/native/A.app" ] && [ -f "$2/ownership.json" ] && ! grep -qE "setup-(opencode|gemini|codex)" "$1"' _ "$LOG" "$ROOT"
check "original present: own pieces removed" bash -c '
	[ ! -e "$1" ] && [ ! -e "$2/Library/WebKit/io.github.k97.agent-chime" ] && [ ! -e "$2/.claude/plugins/cache/agent-chime" ] &&
	grep -q "plugin uninstall claude-notifications-go@agent-chime" "$3"' _ "$APP" "$H" "$LOG"
check "original present: lists what was left" has <(echo "$OUT") "Left:"
check "original present: native helpers not unregistered" lacks "$LOG" "lsreg -u $ROOT/native"

new_case; plant_app; plant_home
ENGINE_OLD=1 run --yes
check "old engine: codex skipped with steps" has <(echo "$OUT") "Codex: open /hooks in Codex and remove the Agent Chime entries."
check "old engine: exits 0 and other agents still removed" bash -c '[ "$1" = 0 ] && grep -q "setup-gemini remove" "$2"' _ "$RC" "$LOG"

new_case; plant_app; plant_home
ENGINE_OLD=1 run --yes
check "old engine, no Antigravity consumer: no Antigravity line" lacks <(echo "$OUT") "Antigravity hooks"

new_case; plant_app; plant_home
printf '{"RuntimeRoot":"r","Native":{"Path":"%s"},"Consumers":{"claude-hooks":{"RuntimeRoot":"r"},"antigravity-notifications":{"Registration":"x"}}}' "$ROOT/native/A.app" >"$ROOT/ownership.json"
ENGINE_OLD=1 run --yes
check "old engine, Antigravity consumer: reported" has <(echo "$OUT") "Antigravity hooks: failed, left in place (Error: unknown command: setup-antigravity)"

new_case; plant_app; plant_home
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "claude runtime removed" has "$LOG" "engine internal-install-runtime --remove --consumer claude-hooks"

CODEX_OURS='{"name":"claude-notifications-go","displayName":"Agent Chime","homepage": "https://github.com/k97/agent-chime"}'
CODEX_THEIRS='{"name":"claude-notifications-go","author":{"name":"777genius"}}'
plant_codex_copy() { # plant_codex_copy <plugin.json text>
	mkdir -p "$H/.codex/claude-notifications-go/.claude-plugin"
	printf '%s\n' "$1" >"$H/.codex/claude-notifications-go/.claude-plugin/plugin.json"
}

new_case; plant_app; plant_home; plant_codex_copy "$CODEX_OURS"
run --yes
check "our Codex copy: trashed" trashed "$H/.codex/claude-notifications-go"
check "our Codex copy: no LEFT line" lacks <(echo "$OUT") "Codex's install copy"
check "our Codex copy: the plan names it" has <(echo "$OUT") "move its Codex plugin copy"

new_case; plant_app; plant_home; plant_codex_copy "$CODEX_THEIRS"
run --yes
check "original's Codex copy: not trashed" test -d "$H/.codex/claude-notifications-go"
check "original's Codex copy: LEFT line" has <(echo "$OUT") "Codex's install copy"
check "original's Codex copy: the plan does not name it" lacks <(echo "$OUT") "move its Codex plugin copy"

new_case; plant_app; plant_home; plant_codex_copy "$CODEX_OURS"
run --yes --original
check "original present: our-looking Codex copy not trashed" test -d "$H/.codex/claude-notifications-go"

new_case; plant_app; plant_home; plant_codex_copy "$CODEX_OURS"
ENGINE_FAIL_CODEX=1 run --yes
check "codex remove failed: says /hooks" has <(echo "$OUT") "open /hooks in Codex"
check "codex remove failed: names the failure, not the old-engine line" has <(echo "$OUT") "Codex: failed, left in place (boom)"
check "codex remove failed: our Codex copy still trashed" trashed "$H/.codex/claude-notifications-go"

new_case; plant_app; plant_home; plant_codex_copy "$CODEX_OURS"
mkdir -p "$H/.codex/claude-notifications-go/config" && echo '{"custom":true}' >"$H/.codex/claude-notifications-go/config/config.json"
run --yes
check "Codex remove drops plugin.json: our copy still trashed, config with it" test -f "$T/trash/claude-notifications-go/config/config.json"
check "Codex remove drops plugin.json: no LEFT line" lacks <(echo "$OUT") "Codex's install copy"

# The in-app Uninstall runs the engine's removals before this script: they leave folders and the template, no plugin.json.
plant_codex_skeleton() {
	local c="$H/.codex/claude-notifications-go"
	mkdir -p "$c/.claude-plugin" "$c/bin" "$c/sounds/packs/a" "$c/config"
	cp "$(dirname "$SCRIPT")/../../../config/config.json" "$c/config/config.json"
	: >"$c/config/config.json.lock"
}

new_case; plant_app; plant_home; plant_codex_skeleton
run --yes --codex-copy-ours
check "app-checked Codex skeleton: exits 0" test "$RC" = 0
check "app-checked Codex skeleton: trashed" trashed "$H/.codex/claude-notifications-go"
check "app-checked Codex skeleton: the plan names it" has <(echo "$OUT") "move its Codex plugin copy"
check "app-checked Codex skeleton: no LEFT line" lacks <(echo "$OUT") "Codex's install copy"

new_case; plant_app; plant_home; plant_codex_skeleton
echo '{"custom":true}' >"$H/.codex/claude-notifications-go/config/config.json"
run --yes # the app leaves the flag out for an edited config
check "Codex skeleton, edited config, no flag (as the app sends it): kept" test -f "$H/.codex/claude-notifications-go/config/config.json"
check "Codex skeleton, edited config, no flag (as the app sends it): LEFT line" has <(echo "$OUT") "Codex's install copy"

# The script checks only the layout; the config's contents are the app's check. So the flag by hand trashes an edited config.
new_case; plant_app; plant_home; plant_codex_skeleton
echo '{"custom":true}' >"$H/.codex/claude-notifications-go/config/config.json"
run --yes --codex-copy-ours
check "Codex skeleton, edited config, flag by hand: exits 0" test "$RC" = 0
check "Codex skeleton, edited config, flag by hand: trashed, config with it" test -f "$T/trash/claude-notifications-go/config/config.json"

new_case; plant_app; plant_home; plant_codex_skeleton
touch "$H/.codex/claude-notifications-go/sounds/packs/a/mine.wav"
run --yes --codex-copy-ours
check "Codex skeleton, unknown file: exits 0" test "$RC" = 0
check "Codex skeleton, unknown file: kept" test -f "$H/.codex/claude-notifications-go/sounds/packs/a/mine.wav"
check "Codex skeleton, unknown file: LEFT line" has <(echo "$OUT") "Codex's install copy"
check "Codex skeleton, unknown file: the plan does not name it" lacks <(echo "$OUT") "move its Codex plugin copy"

new_case; plant_app; plant_home; plant_codex_skeleton
run --yes # a template match says no user settings, not whose: the original's emptied copy looks the same
check "Codex skeleton without the app's check: kept" test -d "$H/.codex/claude-notifications-go/config"
check "Codex skeleton without the app's check: LEFT line" has <(echo "$OUT") "Codex's install copy"

new_case; plant_app; plant_home; plant_codex_skeleton; plant_codex_copy "$CODEX_THEIRS"
ENGINE_OLD=1 run --yes --codex-copy-ours # an old engine keeps the original's plugin.json in place
check "original's Codex copy with the flag: exits 0" test "$RC" = 0
check "original's Codex copy with the flag: not trashed" test -f "$H/.codex/claude-notifications-go/.claude-plugin/plugin.json"

new_case; plant_app; plant_home; plant_codex_skeleton
run --yes --original --codex-copy-ours
check "original present, Codex skeleton with the flag: exits 0" test "$RC" = 0
check "original present, Codex skeleton with the flag: kept" test -d "$H/.codex/claude-notifications-go/config"

new_case; plant_app; plant_home; mkplist "$APP" com.example.other
mkdir -p "$APP/Contents/MacOS"
ln -s "$(command -v sleep)" "$APP/Contents/MacOS/agent-chime"
"$APP/Contents/MacOS/agent-chime" 300 & STRAY=$!
disown "$STRAY"
for _ in $(seq 100); do pgrep -f "$APP/Contents/MacOS/agent-chime" >/dev/null && break; sleep 0.05; done
run --yes
check "foreign bundle: its process is not stopped" kill -0 "$STRAY"
check "foreign bundle: kept at the default path" test -d "$APP"
kill "$STRAY" 2>/dev/null

new_case; plant_app; plant_home; mkplist "$APP" com.example.other
mkdir -p "$ROOT/native/A.app/Contents/MacOS"
ln -s "$(command -v sleep)" "$ROOT/native/A.app/Contents/MacOS/x"
"$ROOT/native/A.app/Contents/MacOS/x" 300 & STRAY=$!
disown "$STRAY"
for _ in $(seq 100); do pgrep -f "$ROOT/native/A.app/Contents/MacOS/x" >/dev/null && break; sleep 0.05; done
run --yes
check "native helper stopped with a foreign app" bash -c '! kill -0 "$1" 2>/dev/null' _ "$STRAY"
kill "$STRAY" 2>/dev/null

new_case; plant_app; plant_home
CLAUDE_LIST="claude-notifications-go@agent-chime" CLAUDE_UNINSTALL_FAIL=1 run --yes
check "failed plugin uninstall: Claude's cache kept" test -d "$H/.claude/plugins/cache/agent-chime"

new_case; plant_app; plant_home
mkdir -p "$APP/Contents/MacOS"
ln -s "$(command -v sleep)" "$APP/Contents/MacOS/agent-chime"
"$APP/Contents/MacOS/agent-chime" 300 & STRAY=$!
disown "$STRAY"
echo "$STRAY" >"$T/pid"
for _ in $(seq 100); do pgrep -f "$APP/Contents/MacOS/agent-chime" >/dev/null && break; sleep 0.05; done # until the fork has exec'd, its command line is still the shell's
STRAY_PIDFILE="$T/pid" run --yes
kill "$STRAY" 2>/dev/null
check "stray process is stopped before trash" bash -c 'grep -q "^trash " "$1" && ! grep -q "stray-alive" "$1"' _ "$LOG"
check "stray process: app trashed" trashed "$APP"

new_case; plant_app; plant_home
OUT=$(env -u CODEX_HOME -u CLAUDE_CONFIG_DIR PATH="$T/bin:$PATH" AGENT_CHIME_HOME="$H" AGENT_CHIME_APP="$APP" AGENT_CHIME_LSREGISTER="$T/bin/lsregister" \
	AGENT_CHIME_TRASH="$T/bin/trash" bash "$SCRIPT" </dev/null 2>&1); RC=$?
check "no --yes on a non-tty stdin: aborts without changes" bash -c '[ "$1" != 0 ] && [ -d "$2" ] && ! grep -qE "^(engine|lsreg|trash|claude plugin (un|marketplace))" "$3"' _ "$RC" "$ROOT" "$LOG"

new_case; plant_home
OUT=$(env -u AGENT_CHIME_HOME AGENT_CHIME_TRASH="$T/bin/trash" bash "$SCRIPT" </dev/null 2>&1); RC=$?
check "seam without AGENT_CHIME_HOME: refuses" bash -c '[ "$1" = 2 ] && [ -d "$3" ]' _ "$RC" "$LOG" "$ROOT"

new_case; plant_home
run --help
check "--help: prints usage, changes nothing" bash -c 'echo "$1" | grep -q "^usage:" && [ "$2" = 0 ] && [ -d "$3" ] && [ ! -s "$4" ]' _ "$OUT" "$RC" "$ROOT" "$LOG"

new_case; plant_app; plant_home
mkdir -p "$H/.Trash/Agent Chime.app"
CLAUDE_LIST="claude-notifications-go@agent-chime" TRASH_SEAM="" run --yes
check "default trash: app moved, unique name on a clash" bash -c '
	[ ! -e "$1" ] && [ -d "$2/.Trash/Agent Chime.app" ] && [ "$(ls "$2/.Trash" | grep -c "^Agent Chime.app")" = 2 ]' _ "$APP" "$H"
check "default trash: the three agent-chime folders stay separate" bash -c '
	[ "$(ls "$1/.Trash" | grep -c "^agent-chime \?[0-9]*$")" = 3 ] &&
	[ "$(ls "$1"/.Trash/agent-chime*/m1 2>/dev/null | wc -l)" -eq 1 ] && [ "$(ls "$1"/.Trash/agent-chime*/m2 2>/dev/null | wc -l)" -eq 1 ] &&
	[ "$(ls "$1"/.Trash/agent-chime*/m3 2>/dev/null | wc -l)" -eq 1 ]' _ "$H"
unset TRASH_SEAM

# --- original detection fails closed ---
kept() { bash -c '[ -d "$1/native/A.app" ] && [ -f "$1/ownership.json" ] && ! grep -qE "setup-(opencode|gemini|codex)" "$2"' _ "$ROOT" "$LOG"; }

new_case; plant_app; plant_home; mkplist "$ROOT/native/A.app" com.example.original.notifier
run --yes
check "foreign helper id, no plugins: shared folder and hooks kept" kept

new_case; plant_app; plant_home
run --yes --original
check "--original forces the keep path" kept

new_case; plant_app; plant_home; ledger "$H/.claude/plugins/cache/agent-chime/p/1" "$ROOT/native/Missing.app"
run --yes
check "consumers but no readable helper: fails closed and says why" bash -c '[ -f "$1/ownership.json" ] && grep -q "no readable helper" <<<"$2"' _ "$ROOT" "$OUT"

new_case; plant_app; plant_home; mkdir -p "$H/.codex"
printf '{"hooks":{"Stop":[{"hooks":[{"command":"%s/.codex/claude-notifications-go/bin/x"}]}]}}' "$H" >"$H/.codex/hooks.json"
run --yes
check "codex hooks without a codex: consumer keep the path" kept

new_case; plant_app; plant_home; mkdir -p "$H/.codex"
printf '{"hooks":{"Stop":[{"hooks":[{"command":"%s/.codex/claude-notifications-go/bin/x"}]}]}}' "$H" >"$H/.codex/hooks.json"
printf '{"RuntimeRoot":"r","Native":{"Path":"%s"},"Consumers":{"codex:/h/hooks.json":{},"claude-hooks":{"RuntimeRoot":"r"}}}' "$ROOT/native/A.app" >"$ROOT/ownership.json"
run --yes
check "codex hooks with a codex: consumer: not treated as the original" bash -c '[ ! -e "$1" ] && grep -q "setup-codex" "$2"' _ "$ROOT" "$LOG"

new_case; plant_app; plant_home; mkplist "$APP" com.example.other
run --yes
check "--app with another bundle id: left alone" bash -c '[ -d "$1" ] && ! grep -q "lsreg -u $1" "$2" && grep -q "not an Agent Chime bundle" <<<"$3"' _ "$APP" "$LOG" "$OUT"

new_case; plant_app; plant_home
ENGINE_FAIL_RUNTIME=1 CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "runtime removal fails: Claude removal stops, cache kept" bash -c '! grep -q "plugin uninstall" "$1" && [ -d "$2/.claude/plugins/cache/agent-chime" ]' _ "$LOG" "$H"

new_case; plant_app; plant_home
OUT=$(env -u CODEX_HOME -u CLAUDE_CONFIG_DIR AGENT_CHIME_HOME=/ bash "$SCRIPT" </dev/null 2>&1); RC=$?
check "home of / : refuses" test "$RC" = 2

new_case; plant_app; plant_home
run --yes
check "summary notes copies from other folders are not stopped" has <(echo "$OUT") "other folders are not stopped"

new_case; plant_app; plant_home
ENGINE_FAIL_OPENCODE=1 CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "failed removal: later removals still run, reported, paths trashed" bash -c '
	grep -q "setup-gemini remove" "$1" && grep -q "setup-codex --remove" "$1" && grep -q "plugin uninstall" "$1" &&
	grep -q "left in place" <<<"$2" && [ ! -e "$3" ] && [ ! -e "$4" ]' _ "$LOG" "$OUT" "$APP" "$ROOT"

# --- final fix wave ---
LEFTOVERS=() # the bundle id's own items outside the app
plant_leftovers() {
	LEFTOVERS=("$H/Library/Preferences/io.github.k97.agent-chime.plist" "$H/Library/HTTPStorages/io.github.k97.agent-chime"
		"$H/Library/HTTPStorages/io.github.k97.agent-chime.binarycookies" "$H/Library/Saved Application State/io.github.k97.agent-chime.savedState")
	mkdir -p "$H/Library/Preferences" "$H/Library/HTTPStorages/io.github.k97.agent-chime" "$H/Library/Saved Application State/io.github.k97.agent-chime.savedState"
	touch "${LEFTOVERS[0]}" "${LEFTOVERS[2]}"
}

new_case; plant_app; plant_home
AGENT_CHIME_UID=0 run --yes
check "root: refuses before changing anything" bash -c '[ "$1" = 2 ] && grep -q "not with sudo" <<<"$2" && [ -d "$3" ] && [ -d "$4" ] && [ ! -s "$5" ]' _ "$RC" "$OUT" "$ROOT" "$APP" "$LOG"

new_case; plant_app; plant_home; plant_leftovers
: >"$H/Library/Caches/agent-chime-uninstall.log"
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "log file beside the cache folder is never trashed" bash -c '[ -f "$1/Library/Caches/agent-chime-uninstall.log" ] && ! ls "$2" | grep -q uninstall.log' _ "$H" "$T/trash"
check "bundle id leftovers: gone from home and in the trash" bash -c 'gone() { for p in "$@"; do [ ! -e "$p" ] || return 1; done; }; gone "${@:2}"' _ "${LEFTOVERS[@]}"
check "bundle id leftovers: in the trash" trashed "${LEFTOVERS[@]}"
check "bundle id leftovers: listed as removed" has <(echo "$OUT") "Saved Application State/io.github.k97.agent-chime.savedState"

new_case; plant_app; plant_home; plant_leftovers; mkdir -p "$H/.codex"
printf '[plugins."claude-notifications-go@claude-notifications-go"]\nenabled = true\n' >"$H/.codex/config.toml"
run --yes
check "bundle id leftovers: also moved when the original is here" bash -c '[ -d "$1" ] && [ -f "$1/ownership.json" ]' _ "$ROOT"
check "bundle id leftovers (original): in the trash" trashed "${LEFTOVERS[@]}"

new_case; plant_app; plant_home; printf 'not json {' >"$ROOT/ownership.json"
run --yes
check "corrupt ledger: shared folder and hooks kept, with the reason" bash -c '[ -d "$1/native/A.app" ] && [ -f "$1/ownership.json" ] && ! grep -qE "setup-(opencode|gemini|codex)" "$2" && grep -q "cannot be read" <<<"$3"' _ "$ROOT" "$LOG" "$OUT"

new_case; plant_app; plant_home; : >"$ROOT/ownership.json"
run --yes
check "empty ledger: shared folder kept" kept

new_case; plant_app; plant_home
printf '{"RuntimeRoot":"r","Attestation":null,"Published":null,"Native":{"Path":"%s","Files":null},"Consumers":{"claude-hooks":{"RuntimeRoot":"%s","Commands":null}}}' \
	"$ROOT/native/A.app" "$H/.claude/plugins/cache/agent-chime/p/1" >"$ROOT/ownership.json"
run --yes
check "ledger with null values: still parsed, not treated as the original" bash -c '[ ! -e "$1" ] && grep -q "setup-codex" "$2" && grep -q "consumer claude-hooks --target $3/.claude/plugins/cache/agent-chime/p/1/bin" "$2"' _ "$ROOT" "$LOG" "$H"

# The bundle is "Agent Chime.app" (a space). Installs updated in place keep /Applications/agent-chime.app.
new_case; plant_app; plant_home
run --help
check "--help: names the default bundle with a space and the old fallback" bash -c 'grep -qF "/Applications/Agent Chime.app" <<<"$1" && grep -qF "/Applications/agent-chime.app" <<<"$1"' _ "$OUT"

new_case; plant_app; plant_home
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes --app "$APP"
check "--app with a space: stopped, unregistered and trashed" bash -c '[ ! -e "$1" ] && [ -d "$2/Agent Chime.app" ] && grep -qF "lsreg -u $1" "$3"' _ "$APP" "$T/trash" "$LOG"

new_case; APP_NEW="$APP"; APP="$OLD"; plant_app; APP="$APP_NEW"; plant_home
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "old name: used when the new default is missing" bash -c '[ ! -e "$1" ] && [ -d "$2/agent-chime.app" ] && grep -qF "lsreg -u $1" "$3" && grep -q "setup-codex" "$3"' _ "$OLD" "$T/trash" "$LOG"

new_case; plant_app; plant_home; APP_NEW="$APP"; APP="$OLD"; plant_app; APP="$APP_NEW"
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "old name: not touched when the new default exists" bash -c '[ -d "$1" ] && [ ! -e "$2" ] && ! grep -qF "$1" "$3"' _ "$OLD" "$APP" "$LOG"

new_case; plant_home; mkplist "$OLD" io.github.k97.agent-chime; mkdir -p "$OLD/Contents/Resources/engine/bin"
run --yes --app "$APP"
check "old name: not used when --app is given" bash -c '[ -d "$1" ] && ! grep -qF "lsreg -u $1" "$2"' _ "$OLD" "$LOG"

new_case; plant_app; plant_home; mkplist "$OLD" io.github.k97.agent-chime
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "both names present: only the new one removed, the older copy is listed as left" bash -c '[ -d "$1" ] && [ ! -e "$2" ] && grep -qF "an older copy of the app is still at $1" <<<"$3"' _ "$OLD" "$APP" "$OUT"

new_case; plant_app; plant_home; mkplist "$OLD" com.example.other
CLAUDE_LIST="claude-notifications-go@agent-chime" run --yes
check "both names present, older one foreign: no left line" bash -c '[ -d "$1" ] && ! grep -qF "older copy" <<<"$2"' _ "$OLD" "$OUT"

new_case; plant_home; mkplist "$OLD" com.example.other
run --yes
check "old name with a foreign bundle id: left alone" bash -c '[ -d "$1" ] && ! grep -qF "lsreg -u $1" "$2" && grep -q "not an Agent Chime bundle" <<<"$3"' _ "$OLD" "$LOG" "$OUT"

# plutil on older macOS rejects JSON null; this stub does too, so the script must rewrite it first.
null_shim() {
	cat >"$T/bin/plutil" <<'STUB'
#!/bin/sh
for a; do [ -f "$a" ] && grep -q null "$a" && { echo "plutil: null" >&2; exit 1; }; done
exec /usr/bin/plutil "$@"
STUB
	chmod +x "$T/bin/plutil"
}
ledger_works() { # the ledger was read: not treated as the original, and its paths were used
	bash -c '[ ! -e "$1" ] && grep -q "setup-codex" "$2" && grep -q "consumer claude-hooks --target $3/.claude/plugins/cache/agent-chime/p/1/bin" "$2" && ! grep -q "cannot be read" <<<"$4"' _ "$ROOT" "$LOG" "$H" "$OUT"
}

new_case; plant_app; plant_home; null_shim
{
	printf '{\n  "RuntimeRoot": "r",\n  "Attestation": null,\n  "Native": {\n    "Path": "%s",\n    "Files": null\n  },\n' "$ROOT/native/A.app"
	printf '  "Consumers": {\n    "claude-hooks": {\n      "RuntimeRoot": "%s",\n      "Commands": null\n    }\n  },\n  "Published": null\n}\n' "$H/.claude/plugins/cache/agent-chime/p/1"
} >"$ROOT/ownership.json"
run --yes
check "indented ledger with null fields (middle and last): parsed, not treated as the original" ledger_works

new_case; plant_app; plant_home; null_shim
printf '{"RuntimeRoot":"r","Attestation":null,"Native":{"Path":"%s","Files":null},"Consumers":{"claude-hooks":{"RuntimeRoot":"%s","Commands":null}},"Published":null}' \
	"$ROOT/native/A.app" "$H/.claude/plugins/cache/agent-chime/p/1" >"$ROOT/ownership.json"
run --yes
check "compact ledger with null fields: still parsed" ledger_works

# --- the helper's sound cache: only agent-chime-*.caf in ~/Library/Sounds is ours ---
plant_sounds() {
	mkdir -p "$H/Library/Sounds"
	touch "$H/Library/Sounds/agent-chime-aaa.caf" "$H/Library/Sounds/agent-chime-bbb.caf" "$H/Library/Sounds/codex-alert-x.wav" "$H/Library/Sounds/mine.caf"
}

new_case; plant_app; plant_home; plant_sounds
TRASH_SEAM="" run --yes
check "sound cache trashed: exits 0" test "$RC" = 0
check "sound cache trashed: both agent-chime files in ~/.Trash" bash -c '[ -f "$1/.Trash/agent-chime-aaa.caf" ] && [ -f "$1/.Trash/agent-chime-bbb.caf" ] && [ ! -e "$1/Library/Sounds/agent-chime-aaa.caf" ] && [ ! -e "$1/Library/Sounds/agent-chime-bbb.caf" ]' _ "$H"
check "sound cache trashed: other apps' and the user's sounds stay" bash -c '[ -f "$1/Library/Sounds/codex-alert-x.wav" ] && [ -f "$1/Library/Sounds/mine.caf" ] && [ ! -e "$1/.Trash/mine.caf" ]' _ "$H"
check "sound cache trashed: the report lists them" bash -c 'grep -qF "trashed $1/Library/Sounds/agent-chime-aaa.caf" <<<"$2" && grep -qF "trashed $1/Library/Sounds/agent-chime-bbb.caf" <<<"$2"' _ "$H" "$OUT"
check "sound cache trashed: the plan names it" has <(echo "$OUT") "~/Library/Sounds/agent-chime-* and .agent-chime-*"
unset TRASH_SEAM

new_case; plant_app; plant_home
run --yes
check "no sounds folder: exits 0" test "$RC" = 0
check "no sounds folder: no Sounds line" lacks <(echo "$OUT") "Sounds"

new_case; plant_app; plant_home; mkdir -p "$H/Library/Sounds"; touch "$H/Library/Sounds/mine.caf"
run --yes
check "sounds folder without our files: exits 0, no Sounds line" bash -c '[ "$1" = 0 ] && ! grep -q "Sounds" <<<"$2" && [ -f "$3/Library/Sounds/mine.caf" ]' _ "$RC" "$OUT" "$H"

new_case; plant_app; plant_home; plant_sounds
run --yes --original
check "original kept: sound cache still trashed" trashed "$H/Library/Sounds/agent-chime-aaa.caf" "$H/Library/Sounds/agent-chime-bbb.caf"
check "original kept: shared folder still kept" kept
check "original kept: other sounds stay" test -f "$H/Library/Sounds/mine.caf"

new_case; plant_app; plant_home; plant_sounds
run --yes
touch "$H/Library/Sounds/agent-chime-ccc.caf" # the helper prepared another sound after the first run
run --yes
check "second run: the new cache file is trashed too" trashed "$H/Library/Sounds/agent-chime-ccc.caf"

new_case; plant_app; plant_home; plant_sounds
touch "$H/Library/Sounds/.agent-chime-preparing-x.caf" "$H/Library/Sounds/.agent-chime-input-y.wav" "$H/Library/Sounds/.preparing-z.caf" "$H/Library/Sounds/agent-chime-a
b.caf"
run --yes
check "crash leftovers: the helper's hidden temp files are trashed" trashed "$H/Library/Sounds/.agent-chime-preparing-x.caf" "$H/Library/Sounds/.agent-chime-input-y.wav"
check "crash leftovers: a temp file without our prefix stays" test -f "$H/Library/Sounds/.preparing-z.caf"
check "newline in a cache file name: trashed whole" trashed "$H/Library/Sounds/agent-chime-a
b.caf"

new_case "my home"; plant_app; plant_home; plant_sounds
mkdir -p "$H/.Trash"; echo old >"$H/.Trash/agent-chime-aaa.caf"
TRASH_SEAM="" run --yes
check "space in the home path: exits 0" test "$RC" = 0
check "space in the home path: Agent Chime's folders trashed" gone "$APP" "$ROOT" "$H/Library/Sounds/agent-chime-bbb.caf"
check "Trash name clash: the earlier file keeps its name and content" bash -c '[ "$(cat "$1/.Trash/agent-chime-aaa.caf")" = old ] && [ -f "$1/.Trash/agent-chime-aaa.caf 1" ]' _ "$H"
unset TRASH_SEAM

echo "$PASS passed, $FAIL failed"
[ "$FAIL" = 0 ]
