#!/usr/bin/env bash
# Tests for uninstall.sh. Every case runs in a fresh mktemp home with stubbed tools:
# AGENT_CHIME_HOME is always set, so nothing touches the real home, /Applications or lsregister.
# pgrep is the real one in every case; it only matches paths under the temp app.
set -uo pipefail
SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/uninstall.sh"
case "$(uname -m)" in x86_64) ARCH=amd64 ;; *) ARCH=arm64 ;; esac
ENGINE_NAME="claude-notifications-darwin-$ARCH"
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

new_case() { # sets T H APP ROOT LOG and the stubs
	T=$(mktemp -d)
	TMPS+=("$T")
	H="$T/home" APP="$T/home/Applications/agent-chime.app" LOG="$T/log"
	ROOT="$H/Library/Application Support/agent-notifications"
	mkdir -p "$H" "$T/bin" "$T/trash"
	: >"$LOG"
	export LOG T
	cat >"$T/bin/engine" <<'STUB'
#!/bin/sh
echo "engine $*" >>"$LOG"
case "$*" in *setup-codex*) [ -n "${ENGINE_OLD:-}" ] && { echo "unknown option: --remove"; exit 1; } ;; esac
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
mv "$1" "$T/trash/$(basename "$1")"
STUB
	chmod +x "$T"/bin/*
	unset ENGINE_OLD CLAUDE_LIST CLAUDE_UNINSTALL_FAIL STRAY_PIDFILE
}

plant_app() { # an app that carries the stub engine
	mkdir -p "$APP/Contents/Resources/engine/bin"
	cp "$T/bin/engine" "$APP/Contents/Resources/engine/bin/$ENGINE_NAME"
}

plant_home() {
	mkdir -p "$H/Library/WebKit/io.github.k97.agent-chime" "$H/Library/Caches/io.github.k97.agent-chime" \
		"$H/Library/Caches/agent-chime" "$H/Library/Application Support/agent-chime" \
		"$ROOT/native/A.app" "$ROOT/native/B.app" "$H/.claude/plugins/cache/agent-chime/p/1"
	printf '{"RuntimeRoot":"%s","Consumers":{"claude-hooks":{"RuntimeRoot":"%s"}}}' \
		"$H/.claude/plugins/cache/agent-chime/p/1" "$H/.claude/plugins/cache/agent-chime/p/1" >"$ROOT/ownership.json"
}

run() { # run <args...>: runs the script on the case's home; sets OUT and RC
	OUT=$(env PATH="$T/bin:$PATH" AGENT_CHIME_HOME="$H" AGENT_CHIME_APP="$APP" AGENT_CHIME_LSREGISTER="$T/bin/lsregister" \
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
CLAUDE_LIST="claude-notifications-go@agent-chime  enabled" run --yes
PATHS=("$APP" "$H/Library/WebKit/io.github.k97.agent-chime" "$H/Library/Caches/io.github.k97.agent-chime"
	"$H/Library/Caches/agent-chime" "$H/Library/Application Support/agent-chime" "$ROOT" "$H/.claude/plugins/cache/agent-chime")
check "full: exits 0" test "$RC" = 0
check "full: engine setup lines in order" bash -c '
	l=$(grep -E "setup-(opencode|gemini|codex)" "$1" | sed "s/ --control-root.*//" | tr "\n" "|")
	[ "$l" = "engine setup-opencode remove|engine setup-gemini remove|engine setup-codex --remove|" ]' _ "$LOG"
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
printf '{"RuntimeRoot":"%s"}' "$H/rt" >"$ROOT/ownership.json"
run --yes
check "standalone: removes hooks via engine from RuntimeRoot" bash -c 'grep -q "setup-opencode remove" "$1" && grep -q "setup-gemini remove" "$1" && grep -q "setup-codex --remove" "$1"' _ "$LOG"
check "standalone: control root trashed" trashed "$ROOT"

new_case; plant_app; plant_home; mkdir -p "$T/other"; cp "$T/bin/claude" "$T/other/claude"
CLAUDE_LIST="claude-notifications-go@agent-chime" env PATH=/usr/bin:/bin AGENT_CHIME_HOME="$H" AGENT_CHIME_APP="$APP" \
	AGENT_CHIME_LSREGISTER="$T/bin/lsregister" AGENT_CHIME_TRASH="$T/bin/trash" bash "$SCRIPT" --yes --claude "$T/other/claude" >/dev/null 2>&1 </dev/null
check "--claude: the given binary is used" has "$LOG" "claude plugin uninstall claude-notifications-go@agent-chime"

new_case; plant_app; plant_home
CLAUDE_LIST="claude-notifications-go@claude-notifications-go enabled" run --yes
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
CLAUDE_LIST="claude-notifications-go@agent-chime" CLAUDE_UNINSTALL_FAIL=1 run --yes
check "failed plugin uninstall: Claude's cache kept" test -d "$H/.claude/plugins/cache/agent-chime"

new_case; plant_app; plant_home
mkdir -p "$APP/Contents/MacOS"
ln -s "$(command -v sleep)" "$APP/Contents/MacOS/agent-chime"
"$APP/Contents/MacOS/agent-chime" 300 & STRAY=$!
disown "$STRAY"
echo "$STRAY" >"$T/pid"
STRAY_PIDFILE="$T/pid" run --yes
kill "$STRAY" 2>/dev/null
check "stray process is stopped before trash" bash -c 'grep -q "^trash " "$1" && ! grep -q "stray-alive" "$1"' _ "$LOG"
check "stray process: app trashed" trashed "$APP"

new_case; plant_app; plant_home
OUT=$(env PATH="$T/bin:$PATH" AGENT_CHIME_HOME="$H" AGENT_CHIME_APP="$APP" AGENT_CHIME_LSREGISTER="$T/bin/lsregister" \
	AGENT_CHIME_TRASH="$T/bin/trash" bash "$SCRIPT" </dev/null 2>&1); RC=$?
check "no --yes on a non-tty stdin: aborts without changes" bash -c '[ "$1" != 0 ] && [ -d "$2" ] && ! grep -qE "^(engine|lsreg|trash|claude plugin (un|marketplace))" "$3"' _ "$RC" "$ROOT" "$LOG"

new_case; plant_home
OUT=$(env -u AGENT_CHIME_HOME AGENT_CHIME_TRASH="$T/bin/trash" bash "$SCRIPT" </dev/null 2>&1); RC=$?
check "seam without AGENT_CHIME_HOME: refuses" bash -c '[ "$1" = 2 ] && [ -d "$3" ]' _ "$RC" "$LOG" "$ROOT"

new_case; plant_home
run --help
check "--help: prints usage, changes nothing" bash -c 'echo "$1" | grep -q "^usage:" && [ "$2" = 0 ] && [ -d "$3" ] && [ ! -s "$4" ]' _ "$OUT" "$RC" "$ROOT" "$LOG"

new_case; plant_app; plant_home
mkdir -p "$H/.Trash/agent-chime.app"
TRASH_SEAM="" run --yes
check "default trash: mv into .Trash, unique name on a clash" bash -c '
	[ ! -e "$1" ] && [ -d "$2/.Trash/agent-chime.app" ] && [ "$(ls "$2/.Trash" | grep -c "^agent-chime.app")" = 2 ]' _ "$APP" "$H"
unset TRASH_SEAM

echo "$PASS passed, $FAIL failed"
[ "$FAIL" = 0 ]
