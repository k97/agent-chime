#!/bin/sh
# capture.sh <outdir> <label> [reply]
# Saves one hook payload from stdin for the agent spikes. It always exits 0 and
# prints only [reply] on stdout, so a failed capture never blocks the agent.
umask 077
set -C # never overwrite an earlier capture

# Prints why the payload must not be saved; prints nothing when it may be.
refusal() {
	case $2 in
	'' | */*) echo "label '$2' is empty or has a slash; use a plain word such as grok-stop" && return ;;
	esac
	if [ -z "$1" ] || [ -z "$dir" ]; then
		echo "'$1' is not a folder; create one first with: mktemp -d"
		return
	fi
	# shortcut: only a .git entry marks a work tree (not GIT_WORK_TREE setups); ask git if one is in use.
	up=$dir
	while :; do
		if [ -e "$up/.git" ]; then
			echo "'$1' is inside the git work tree '${up:-/}'; payloads hold message text, so use a folder from: mktemp -d"
			return
		fi
		[ -n "$up" ] || return
		up=${up%/*}
	done
}

# Resolve symlinks first, so the folder that is checked is the folder written to.
dir=$(CDPATH='' cd -P -- "$1" 2>/dev/null && pwd -P)
why=$(refusal "$1" "$2")
if [ -n "$why" ]; then
	echo "capture.sh: not saved: $why" >&2
	cat >/dev/null # drain stdin so the agent never sees a broken pipe
else
	base=$dir/$2.$$.$(date +%s)
	# awk lists names only; parsing env output would leak lines of multi-line values.
	if ! { cat >"$base.json" &&
		awk 'BEGIN { for (n in ENVIRON) if (n ~ /^(GROK|CLAUDE|GEMINI)_/) print n }' >"$base.env-names"; }; then
		echo "capture.sh: save failed in '$dir'; check free space and permissions, or use a new folder from: mktemp -d" >&2
		cat >/dev/null
	fi
fi

if [ $# -ge 3 ]; then
	printf '%s' "$3"
fi
exit 0
