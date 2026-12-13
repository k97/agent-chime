# Agent Chime performance baseline and release checkpoint

This file holds the measured baseline, the budgets a release must stay within,
and a log of findings. The release skill
(`.claude/skills/releasing-agent-chime/SKILL.md`, step 1b) runs the checkpoint
below before every dry run.

## Baseline (0.1.0-alpha.8, measured 2026-12-09)

**Conditions:** Apple silicon (M3 Max), macOS 27.2. The release app had been
running for about 3 hours; samples were taken every 30 s over 10 minutes.

| Measure | Value |
|---|---|
| App process footprint | 129.5 MB (RSS 60–72 MB); growth under 1 MB/h |
| WebContent footprint | 135 MB (RSS about 19 MB); growth under 1 MB/h |
| Idle CPU, app + GPU + WebContent | about 0.2% of one core |
| Idle wakeups | under 0.2/s per process |
| Threads / open files | 23–25 threads, 72 files; flat |
| Child processes at idle | none |
| Frontend JS / CSS | 130.6 KB (47.4 KB gzip) / 16.7 KB (4.6 KB gzip) |
| App bundle | 82 MB: host 23 MB, engine amd64 27.8 MB, engine arm64 24.8 MB, helper 5 MB, sounds 1 MB |
| Renders per action | slider drag 2, title typing 1, switch 1; at idle, 0 renders in 30 s |
| Hot bound calls | `Load` 0.6 ms, `SoundList` 24 µs, `Observers` 0.6–37 ms (scales with the size of the owned files) |

## Budgets: a release that breaks one stops until it is explained

| Budget | Limit |
|---|---|
| Idle growth (footprint, 10 min sample) | under 5 MB/h for each process |
| Idle CPU over 10 min | under 0.5% of one core for the app and WebContent together |
| Child or zombie processes at idle | none |
| Frontend JS gzip | under 60 KB |
| App bundle | under 90 MB |
| Renders at idle (30 s, any screen) | 0, except Sessions, whose 5 s poll may call Go but not render |
| Polls | every 5 s at the fastest. A poll runs only while its screen is shown and the window is visible, and never renders when nothing changed |
| Network calls | every HTTP client has a header timeout and a finite total timeout sized for its largest body |
| Child processes the app starts | each one has a deadline and is waited on, except two that outlive the call on purpose: the settings-file editor, reaped when it closes, and the uninstaller, detached so it can outlive the app |
| Files the app, helper or engine write | each kind is pruned, capped or listed in `uninstall.sh` |

## Release checkpoint

Run this before the dry run. Paste the results under the release in the log below.

1. **Diff lens.** Read `git diff <previous tag>..HEAD -- desktop swift-notifier`.
   Every hunk that adds any of the following needs a matching line in the
   budgets, or a test:
   - a timer, interval or poll;
   - a listener;
   - a goroutine;
   - a child process;
   - an HTTP call;
   - a cache or a written file.

   A poll needs a stated interval and a stop condition. A new file needs a
   pruning rule or an `uninstall.sh` entry with a test case in
   `uninstall_test.sh`.
2. **Bundle.**
   - Build the frontend (`wails3 task common:build:frontend`).
   - Check the size of the JS with `gzip -c desktop/frontend/dist/assets/*.js | wc -c`.
   - After the dry run, check `du -sh` of the artifact's `.app`.
   - Compare both against the budgets.
3. **Idle footprint.** On the release that is already installed, sample the app and its WebContent process every 30 s for 10 minutes, collecting:
   - `footprint <pid>` (or `vmmap --summary`);
   - `ps -o rss=,%cpu=`;
   - `ps -M` (thread count);
   - `lsof -p <pid> | wc -l`.

   Also check that `pgrep -fl 'osascript|ClaudeNotifier|terminal-notifier'` is empty.

   This measures the previous release. A regression shows up one release late,
   so the diff lens in step 1 is what catches new code.
4. **Record.** Add a row to the log. If a budget broke, the release waits for
   a fix or for the owner's written exception.

Never launch a release build on the owner's real profile to measure it. Measure
the build that is already installed, and use tests and harnesses for new code.

## Findings log

| Date | Release | Finding | Status |
|---|---|---|---|
| 2026-12-13 | alpha.12 | Checkpoint results:<br>**Diff lens:** the bell popover adds 6 document listeners (`pointerover`, `pointerout`, `focusin`, `focusout`, `keydown`, `pointerdown`), registered once at module load, and one 400 ms `setTimeout` per hover, cleared on leave; no poll, goroutine, child process, HTTP call or written file<br>**Sizes:** JS 46.9 KB gzip.<br>**Idle (installed alpha.11, 10 min):** app 42 to 41 MB, WebContent 63 to 61 MB, both flat; CPU time +0.33 s together over 10 min; threads 25–26 and 3–10, open files 61–63 and 21, steady; no stray helpers | Passed |
| 2026-12-10 | alpha.11 | Checkpoint results:<br>**Diff lens:** one menu item, "Check for Updates…", shown only when updates are on; Wails runs its callback on a goroutine per click that ends when the check returns; no timer, poll, listener, child process, new HTTP path or written file<br>**Sizes:** JS 46.8 KB gzip.<br>**Idle (installed alpha.10, 10 min):** app 44 MB (alpha.9: 129 MB, so B12 holds), WebContent 93 MB, both flat; CPU time +0.05 s over 10 min; threads 24–25 and 4, open files 69 and 24, steady; no stray helpers | Passed |
| 2026-12-10 | alpha.10 | Checkpoint results:<br>**Diff lens:**<br>- one `WindowLostFocus` listener, registered once at startup, calls `debug.FreeOSMemory` (no I/O; covered by the footprint row below)<br>- the slider render guard adds one-shot `pointerup`/`pointercancel` listeners and one `setTimeout`, at most once per drag (`launch.check`)<br>- the helper now prunes its own `agent-chime-*.caf` files unused for 7 days (Swift tests); its temporary `.agent-chime-*` files are in `uninstall.sh` with test cases<br>**Sizes:** JS 46.8 KB gzip.<br>**Idle (installed alpha.9, 10 min):** app 129–130 MB, WebContent 137 MB, both flat; about 0.13% CPU together; threads and open files steady; no stray helpers | Passed |
| 2026-12-09 | alpha.9 | Checkpoint results:<br>**Diff lens:**<br>- `osascript` runs with a 2 s deadline and is waited on<br>- one `focus` listener and one scroll listener, each registered once<br>- the update HTTP client is now finite<br>- per-banner localStorage keys: at most about 30<br>- `open` for the Settings panes had no deadline: fixed<br>**Sizes:** JS 46.7 KB gzip.<br>**Idle (installed alpha.8):** under 1 MB/h, about 0.2% CPU, no stray helpers | Passed |
| 2026-12-09 | alpha.9 | `OpenOSSettings` and `OpenSoundSettings` ran `open` with no deadline | Fixed in alpha.9: 10 s limit |
| 2026-12-09 | alpha.9 | The update download used Wails' default 30 s client timeout for the whole 37 MB body, so in-app update failed below about 10 Mbit/s | Fixed in alpha.9: 30 s header timeout, 10 min total |
| 2026-12-09 | alpha.9 | Uninstall left the helper's `~/Library/Sounds/agent-chime-*.caf` cache behind | Fixed in alpha.9 |
| 2026-12-09 | alpha.9 | A save landing while the volume slider is dragged redraws the slider; that drag is lost | Fixed (unreleased): a render waits while a slider is held and draws once on release |
| 2026-12-09 | alpha.9 | `Observers` hashes every owned file while holding the install lock: 12.7 ms per 25 MB | Backlog |
| 2026-12-09 | alpha.9 | The Sessions poll scans every session kept for 30 days: 25 ms at 300 sessions, every 5 s | Backlog (upstream `sessionquiet`) |
| 2026-12-09 | alpha.9 | About 11 engine probes per launch or Scan agents | Backlog |
| 2026-12-09 | alpha.9 | Each focus on Sounds starts `osascript` (150 ms), with no coalescing | Fixed (unreleased): at most one read in flight |
| 2026-12-09 | alpha.9 | The keyboard volume control re-renders the page on every arrow press | Fixed (unreleased): the label updates in place; the save draws once |
| 2026-12-09 | alpha.9 | The Stop hook parses the whole transcript: the banner is 3–4 s late on a 329 MB transcript | Backlog (upstream) |
| 2026-12-09 | alpha.9 | The sound cache is never pruned: worst case about 465 MB | Fixed (unreleased): a use refreshes the file's date; `agent-chime-*.caf` files unused for 7 days are removed |
| 2026-12-09 | alpha.9 | An unanswered permission prompt can leave notifier helpers waiting | Backlog (upstream) |
| 2026-12-09 | alpha.9 | Engine binaries are stored about 4 times, including amd64 copies on Apple silicon | Backlog |
| 2026-12-09 | alpha.9 | The engine log never rotates (about 66 KB/h) | Backlog (upstream) |
| 2026-12-09 | alpha.9 | Release footprint is 129.5 MB against 39 MB for a dev build, left over from a one-off 222 MB peak | Mitigated (unreleased), to confirm on the installed alpha.10 after a long session: the extra memory is Go heap (read-only check on the installed app: Go heap block 86 MB, rest about 44 MB); the call helps only if that heap is free rather than live. The window losing focus now calls `debug.FreeOSMemory`. A/B on a dev build with a simulated 200 MB burst: 81 MB fell to 40 MB at the next focus loss; without the call it stayed at 75–77 MB for 100 s+. The cause of the 222 MB peak is still unknown |

## Attempts that were measured and not kept

None yet. When an optimisation measures neutral or worse, record it here with
its numbers, so nobody tries it again.
