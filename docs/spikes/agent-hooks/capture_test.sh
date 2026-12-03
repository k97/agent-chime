#!/bin/sh
# Self-check for capture.sh and the hook files. Writes only under a temp folder.
set -eu
here=$(CDPATH='' cd -P -- "$(dirname -- "$0")" && pwd -P)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
umask 022

fail() { echo "FAIL: $*" >&2; exit 1; }
count() { find "$1" -type f -name "${2:-*}" | wc -l | tr -d ' '; }
# run <outdir> <label> [reply]: payload on stdin, stdout and stderr kept in $tmp.
run() {
	rc=0
	sh "$here/capture.sh" "$@" >"$tmp/stdout" 2>"$tmp/stderr" || rc=$?
	[ "$rc" = 0 ] || fail "exit $rc for: $*"
}

[ -f "$here/capture.sh" ] || fail "no capture.sh next to this test"

out="$tmp/out dir"
mkdir "$out"
printf '{"a":1}' >"$tmp/payload"
printf '{}' >"$tmp/reply"
GROK_HOOK_EVENT=secret-value CLAUDE_X='line one
GROK_NOT_A_NAME=leaked' GEMINI_Y=secret-value OTHER_Z=secret-value \
	run "$out" stop '{}' <"$tmp/payload"
[ "$(count "$out" '*.json')" = 1 ] || fail "expected one .json"
f=$(find "$out" -name '*.json')
cmp -s "$f" "$tmp/payload" || fail "payload bytes differ"
case ${f##*/} in stop.[0-9]*.[0-9]*.json) ;; *) fail "bad file name ${f##*/}" ;; esac
cmp -s "$tmp/stdout" "$tmp/reply" || fail "stdout is not the reply"
names=${f%.json}.env-names
for n in GROK_HOOK_EVENT CLAUDE_X GEMINI_Y; do
	grep -qx "$n" "$names" || fail "missing variable name $n"
done
if grep -Eq 'secret|leaked|line one|GROK_NOT_A_NAME|OTHER_Z|=' "$names"; then
	fail "values or foreign names in $names"
fi
for g in "$f" "$names"; do
	[ "$(ls -l "$g" | cut -c1-10)" = -rw------- ] || fail "mode is not 600: $g"
done

# Second run, no reply: another file, silent stdout. Newlines and backslashes survive.
printf 'two\\n\n\n' >"$tmp/payload2"
run "$out" stop <"$tmp/payload2"
[ "$(count "$out" '*.json')" = 2 ] || fail "second run did not add a file"
[ ! -s "$tmp/stdout" ] || fail "stdout not empty without a reply"
n=0
for g in "$out"/*.json; do cmp -s "$g" "$tmp/payload2" && n=$((n + 1)); done
[ "$n" = 1 ] || fail "second payload bytes differ"

# Refusals: nothing written, reply still printed, exit 0, stderr says why.
refused() { # <outdir> <label> <expected stderr text>
	before=$(count "$tmp" '*.json')
	run "$1" "$2" '{}' <"$tmp/payload"
	[ "$(count "$tmp" '*.json')" = "$before" ] || fail "wrote for outdir '$1' label '$2'"
	cmp -s "$tmp/stdout" "$tmp/reply" || fail "reply lost for outdir '$1' label '$2'"
	grep -q "$3" "$tmp/stderr" || fail "stderr lacks '$3': $(cat "$tmp/stderr")"
}
mkdir -p "$tmp/repo/.git" "$tmp/repo/a/b" "$tmp/worktree/sub"
echo 'gitdir: elsewhere' >"$tmp/worktree/.git"
ln -s "$tmp/repo/a" "$tmp/link"
refused "$tmp/repo" stop 'git work tree'
refused "$tmp/repo/a/b" stop 'git work tree'
refused "$tmp/worktree/sub" stop 'git work tree'
refused "$tmp/link" stop 'git work tree'
refused "$tmp/repo/missing" stop 'mktemp -d'
refused '' stop 'mktemp -d'
refused "$out" ../repo/x 'label'
refused "$out" '' 'label'
[ ! -e "$tmp/repo/missing" ] || fail "created a folder inside the repo"
mkdir "$tmp/readonly"
chmod 500 "$tmp/readonly"
if [ "$(id -u)" != 0 ]; then
	refused "$tmp/readonly" stop 'save failed'
fi

# Each command in the hook files works once its two placeholders are filled in.
for json in grok antigravity; do
	sed -n 's/.*"command": "\(.*\)",*$/\1/p' "$here/$json.hooks.json" |
		sed -e "s|/ABSOLUTE/PATH/TO/capture.sh|$here/capture.sh|" \
			-e "s|/ABSOLUTE/PATH/TO/captures|$tmp/$json|" >"$tmp/$json.commands"
	mkdir "$tmp/$json"
	n=0
	while IFS= read -r cmd; do
		sh -c "$cmd" <"$tmp/payload" >"$tmp/stdout" || fail "hook command failed: $cmd"
		n=$((n + 1))
		[ "$(count "$tmp/$json" '*.json')" = "$n" ] || fail "hook command saved nothing: $cmd"
		case $json in
		grok) [ ! -s "$tmp/stdout" ] || fail "grok hook must print nothing: $cmd" ;;
		antigravity) cmp -s "$tmp/stdout" "$tmp/reply" || fail "antigravity hook must print {}: $cmd" ;;
		esac
	done <"$tmp/$json.commands"
	eval "ran_$json=$n"
done
[ "$ran_grok" = 4 ] || fail "grok: expected 4 commands, ran $ran_grok"
[ "$ran_antigravity" = 1 ] || fail "antigravity: expected 1 command, ran $ran_antigravity"
if grep -Eq 'PreToolUse|PostToolUse|UserPromptSubmit|SubagentStop' "$here"/*.hooks.json; then
	fail "hook files must register observation events only"
fi

echo PASS
