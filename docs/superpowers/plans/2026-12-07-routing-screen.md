# Routing Screen Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Rename the Delivery screen to "Routing", group its rows into three pill tabs (Timing, Filters, Channels), and pick the agent from a "Settings for" menu instead of agent tabs.

**Architecture:** Frontend only. `deliveryrows.ts` gains a key-to-section map and draws the tab bar and one section; `delivery.ts` swaps the agent radios for a `<select>` and keeps a `section` variable; the Go service, the view key `delivery` and every saved setting are untouched. The section bar is styled radios in a fieldset, the pattern Sounds already uses, so focus restore needs no new code.

**Tech Stack:** TypeScript (vanilla, no framework), Vite, Node 24+ type-stripping check scripts, Wails 3 / Go (not changed).

**Spec:** `docs/superpowers/specs/2026-12-07-routing-screen-design.md` (revision 4, approved by the owner on 2026-12-07). Sketch: `.design/agent-chime/mockups/routing.html` (throwaway; layout reference only).

**Paths** below are relative to the repo root; "frontend" means `desktop/frontend`.

## Global Constraints

- No commit, push or PR unless the owner asks. Each task ends with a **checkpoint** (run the checks), not a commit.
- Only labels change. `delivery` stays the view key and in Go, files, comments and settings keys. No change to `LoadDelivery`, `SaveDelivery` or anything under `desktop/settings/`.
- Names: sidebar and heading **Routing**; tabs **Timing**, **Filters**, **Channels**; menu label **Settings for**, first option **All agents**; headings **How long it waits**, **What gets through**, **On this computer**, then the existing **Mute rules** and **Webhooks**.
- Section bar: `<fieldset class="pills">`, legend "Section", radios `name="delivery-section"`, values `timing`, `filters`, `channels`. Not an ARIA tablist. State variable is called `section` (never `tab`/`tabs`: those mean agents).
- Agent menu: `<select name="delivery-agent" data-act="scope">`. Drawn only when `ctx.installs` is set.
- A section the chosen agent has no rows on is not drawn; if it was the shown one, the first drawn section is shown.
- Plan calls from the plan check (change any): "Open settings file" stays hidden for Pi set up with its own settings file, as today (`openable()`; the app can only open the shared file); the old caption "The notification tool server follows the All tab." becomes "The notification tool server follows All agents." because "All" is now a menu item and "tab" means a section; `section` is kept when the agent changes and only the *display* falls back to the first drawn section, so choosing All again shows the section last picked.
- Copy, verbatim: "Claude Code has more filters." with button "Show Claude Code"; "Webhooks are set for all agents." and "Mute rules are set for all agents." each followed by button "Switch to All agents"; "Pi uses its own settings file; webhooks are set there."; "Not Pi."; the existing "Gemini CLI, Cursor CLI and OpenCode ignore these and always notify at once." and "Pi uses another settings file, so changes here don't reach it." stay under the tab bar on All, on every section.
- Dot: on an agent scope, a section holding at least one of that agent's overridden fields carries `<span class="dot" aria-hidden="true"></span><span class="sr">, N setting(s) only for <Agent></span>`.
- The two in-page links ("Show Claude Code", "Switch to All agents") set `ctx.focus = '[data-act="scope"]'`.
- `deliveryrows.ts` has no imports (node runs the check); icons reach it through `Seen`.
- Local gate for every task: `cd desktop/frontend && for f in checks/*.check.ts; do node "$f" || exit 1; done` then `npx tsc --noEmit`.

## Review Focus

Failure modes the spec implies that no single row of the criteria pins; each has its test in the named task.

1. A refused number, then a section switch: the stored value shows and no "Not saved" note remains (Task 4).
2. Pi set up with its own settings file: Channels says it uses its own file and never claims "set for all agents" (Task 3).
3. The shown section is not drawn for the new agent (Pi has no Timing): the fallback section is shown and its radio is the checked one (Task 2).
4. Engines not known yet, observer box, load error: no menu and no tab bar is drawn where the page has no settings to show (Task 4).
5. Windows rows (no `clickToFocus`, `replaceBanner`; `terminalBell`): Channels shows `terminalBell` under "On this computer", and Pi and Qoder end with one-row tabs (Task 2).

---

### Task 1: Rename and icons

**Files:**
- Modify: `frontend/src/icons.ts` (add five entries to `bodies`), `frontend/src/main.ts:104`, `frontend/src/delivery.ts:100`
- Test: `frontend/checks/launch.check.ts`, `frontend/checks/delivery.check.ts`

**Interfaces:**
- Produces: `IconName` now includes `"clock-circle-linear" | "filter-linear" | "plain-linear" | "tuning-2-linear" | "tuning-2-bold"` (Tasks 2 and 4 use them).

- [ ] **Step 1: Baseline (spec criterion 0).** Run the local gate and `npm run build` in `frontend` before touching anything. Expected: all 8 checks pass, build passes. If not, stop and report; nothing below is trustworthy.
- [ ] **Step 2: Write the failing assertions.** In `launch.check.ts`, after the first draw: `assert.match(nav.innerHTML, /data-view="delivery"[^>]*aria-label="Routing"/)` and `assert.doesNotMatch(nav.innerHTML, /aria-label="Delivery"/)`. In `delivery.check.ts`, after the first `delivery.render(ctx)`: `assert.match(html, /<h1>Routing<\/h1>/)`.
- [ ] **Step 3: Run both checks; expected FAIL** on the new assertions only.
- [ ] **Step 4: Implement.** Copy the five entries from `.design/agent-chime/mockups/solar-icons.json` into `bodies` by hand (the header says "generated" but no generator exists), keeping the file's quoting. `main.ts`: `navItem("delivery", "Routing", "tuning-2-linear", "tuning-2-bold")`. `delivery.ts`: `<h1>Routing</h1>`.
- [ ] **Step 5: Run the local gate; expected PASS.** Checkpoint.

### Task 2: Sections, tab bar, hidden empty tabs

**Files:**
- Modify: `frontend/src/deliveryrows.ts`
- Test: `frontend/checks/delivery.check.ts`

**Interfaces:**
- Produces, all exported from `deliveryrows.ts`:
  - `type Section = "timing" | "filters" | "channels"`
  - `const sectionOf: Record<string, Section>`: `delaySeconds`, `questionCooldownAfterTask`, `questionCooldownAfterAny` → timing; `onlyWhenUnfocused`, `muteWhenDisplaySleeps`, `subagentAlerts`, `textReplyAlerts`, `agentStartedAlerts`, `teamMode` → filters; `clickToFocus`, `replaceBanner`, `terminalBell` → channels.
  - `function sectionsFor(view: DeliveryView, agent: string): Section[]`: in the order timing, filters, channels, those with a field; on agent `""` also filters always (mute rules) and channels when `view.Webhook` is set.
  - `Seen` gains `section?: string`, `sectionIcon?: (s: string) => string`, `scopes?: string[]` (agent values in the menu; Task 3 reads it).
  - `const menu` becomes exported (Task 4 draws the agent select with it).
- `deliveryHTML(view, seen)` now draws, in order: tab bar, the All-only notices (`top`), the shown section, the existing "Open settings file" and "An older engine may ignore some of these." footers. The shown section is `seen.section` if drawn, else the first drawn; with none drawn it draws no bar and no body.

- [ ] **Step 1: Write the failing tests** in `delivery.check.ts`. Import `sectionsFor`, `sectionOf`. Add helpers `whole(view, seen)` = `sectionsFor(view, seen.agent).map(section => deliveryHTML(view, {...seen, section})).join("")` and `rowsOn(agent, section, os = "darwin")` = `drawn(deliveryHTML(deliveryView(agent, os), {...page(agent, os === "darwin"), section}))`. Assertions:
  - `assert.deepEqual(rowsOn("", "timing"), ["delaySeconds", "questionCooldownAfterTask", "questionCooldownAfterAny"])`
  - `rowsOn("", "filters")` equals `["onlyWhenUnfocused", "muteWhenDisplaySleeps", "subagentAlerts", "rule0", "draft"]`; `rowsOn("", "channels")` equals `["clickToFocus", "replaceBanner", ...hookKeys()]`.
  - For every os and agent in `keys`: each fixture key has `sectionOf[key]`; looping over `sectionsFor(view, agent)` only (never a section that is not drawn, since `rowsOn` falls back to the first drawn one), each key appears in exactly the section `sectionOf` names and in no other.
  - `sectionsFor(deliveryView("pi"), "pi")` deepEquals `["filters", "channels"]` (macOS); for `windows` Pi the same; `rowsOn("qoder", "channels", "windows")` equals `["terminalBell"]` and `rowsOn("qoder", "channels")` (macOS) equals `["replaceBanner"]`.
  - With `page("pi")` and `section: "timing"` the output has `value="filters"` radio `checked` and none other (Review Focus 3).
  - The bar is one group: `html.match(/name="delivery-section"/g).length === sectionsFor(...).length` and `html.match(/name="delivery-section" value="[a-z]+" checked/g).length === 1` (switches elsewhere in the HTML also carry `checked`); legend text `Section`.
  - Headings: Timing shows `<h2>How long it waits</h2>`, Filters `<h2>What gets through</h2>`, Channels `<h2>On this computer</h2>`; none of "When to notify" or "Claude Code, Codex and Qoder</h2>" remains.
  - Windows All Channels: `rowsOn("", "channels", "windows")` equals `["terminalBell", ...hookKeys()]` (Review Focus 5).
  - `deliveryHTML(null, ...)` still returns only the "Loading settings…" paragraph (no bar).
- [ ] **Step 2: Run `node checks/delivery.check.ts`; expected FAIL** (`sectionsFor` is not exported).
- [ ] **Step 3: Implement.** Add the exports above. Delete `sharedOnly` and the second `group("Claude Code, Codex and Qoder", …)`. Each section body is its heading plus `group(...)` of that section's fields in view order; Filters on All appends `rules(...)`, Channels on All appends `webhook(...)`. Tab bar markup: `<fieldset class="pills"><legend>Section</legend>` then per section `<label><input type="radio" name="delivery-section" value="…"${checked}>${seen.sectionIcon?.(id) ?? ""}Label</label></fieldset>`, labels "Timing", "Filters", "Channels". The `top` notices stay exactly as today but are drawn after the bar.
- [ ] **Step 4: Migrate the old page-level assertions** (the 12 lines containing `deliveryHTML(`: 142, 149, 151, 159, 162, 163, 167, 175, 181, 316, 655, 799). Rule: where the assertion looks at rows or text from several sections, call `whole(view, seen)` instead; where it looks at one row, pass `section`. Replace the ordered `drawn` deepEqual at 143 with a comparison of sorted copies, and drop the old group-heading regex at 152 (replaced by the heading assertions above). Keep every other assertion's meaning.
- [ ] **Step 5: Wire `delivery.ts` minimally** (ruling: moved here from Task 4 so the gate stays green, because `delivery.check.ts` aborts at its first failed assertion): add `let section = "timing"`; in `change()`, after `notice = null; refused = "";`, a branch `if (t.name === "delivery-section") { section = t.value; return ctx.render(); }` (no `open`, no save); in `render`, pass `section` and `sectionIcon` (`timing`→`clock-circle-linear`, `filters`→`filter-linear`, `channels`→`plain-linear`) to `deliveryHTML`. Add the helper `showSection = (value: string) => delivery.change(ctx, {dataset: {}, name: "delivery-section", value, closest: () => null} as any, "change")` to `delivery.check.ts`.
- [ ] **Step 6: Migrate the 47 `delivery.render(ctx)` calls.** Run `node checks/delivery.check.ts`; for each failing assertion add `showSection(<section holding the row>)` directly before that `render` (state persists between calls, so set it every time a call depends on it). Mute rules and the add row are on `filters`, webhooks and their events on `channels`, delay and cooldowns on `timing`. Do not change what any assertion expects beyond which section is shown, except the cases named in Tasks 3 and 4. A failing check is not enough to find them all: about ten assertions are negative or boolean and pass without proving anything when the wrong section is shown (lines 264, 434, 653, 664, 676, 686, 706, 736, 816, and the helpers `addable`, `chatRow`, `shown`). Every `doesNotMatch`, every `!….test(…)` and every helper that wraps a `render` sets its section explicitly (put `showSection` inside the helpers), and for each such assertion first confirm it can fail by checking the matching positive case on the same section.
- [ ] **Step 7: Run the local gate and `npx tsc --noEmit`; expected PASS.** Checkpoint.

### Task 3: Per-agent copy: "Not Pi.", set-for-all lines, pointer row, dot

**Files:**
- Modify: `frontend/src/deliveryrows.ts`
- Test: `frontend/checks/delivery.check.ts`

**Interfaces:**
- Consumes: `sectionsFor`, `sectionOf`, `Seen.scopes`, `Seen.section` from Task 2; existing `openable(s: Seen): boolean`, `notice`, `field`.
- Produces: link buttons `data-act="show-claude"` (text "Show Claude Code") and `data-act="show-all"` (text "Switch to All agents"); Task 4 handles both.

- [ ] **Step 1: Write the failing tests** (all through `deliveryHTML` / `whole`):
  - On All, `whole(...)` contains `Not Pi.` exactly three times (the captions of `subagentAlerts`, `questionCooldownAfterTask`, `questionCooldownAfterAny`); on every agent scope it contains none. `questionCooldownAfterAny` on All still contains "Codex's own input prompts are never held."
  - Pointer row: with `scopes: ["", "claude", "qoder", "pi"]` and `section: "filters"` on All, the output has `data-key="more"`, the text `Claude Code has more filters.` and `data-act="show-claude"`, placed after the last field row and before `<h2>Mute rules</h2>`; with `scopes` lacking `claude`, or on any agent scope, it is absent.
  - Webhooks line, agent scope `claude`/`codex`/`qoder`/`pi` with Pi's observer `SharedFile` true, `section: "channels"`: contains `Webhooks are set for all agents.` and `data-act="show-all"`, and no `<h2>Webhooks</h2>`. Pi with `observers: [seen("pi", false)]`: contains `Pi uses its own settings file; webhooks are set there.`, no `show-all`, and no `data-act="open-file"` (the button is hidden there today, as the existing assertions at `delivery.check.ts:795-802` say; Review Focus 2). The other agents' Channels section still has `open-file`.
  - Mute rules line: `section: "filters"` for `claude`, `codex`, `qoder` contains `<h2>Mute rules</h2>`, `Mute rules are set for all agents.` and `show-all`; for `pi` there is no "Mute rules" text at all. The webhooks line gets the same treatment on agent scopes: an `<h2>Webhooks</h2>` heading above the line, whichever line applies (including Pi's own-file line). This changes the old assertion at line 145 (`html.includes("Mute rules")` is `!agent`): restate it for All only, or per section.
  - Dot: with `deliveryView("claude")` (its `teamMode` is overridden) the bar shows one `class="dot"` and the sr text `, 1 setting only for Claude Code` inside the Filters label only. For the second case build a hand-made view, `{...deliveryView("claude"), Fields: deliveryView("claude").Fields.map(f => ({...f, Overridden: ["teamMode", "textReplyAlerts", "questionCooldownAfterTask"].includes(f.Key)}))}`, never touching the shared `overridden` fixture (line 708 adds a key to it and line 706 depends on it): Filters says `, 2 settings only for Claude Code`, Timing `, 1 setting only for Claude Code`, Channels has no dot. On All, no `class="dot"` anywhere.
- [ ] **Step 2: Run `node checks/delivery.check.ts`; expected FAIL** on these assertions.
- [ ] **Step 3: Implement.** In `caption()`: for the three keys on All append ` Not Pi.` (so the cooldown caption becomes "Codex's own input prompts are never held. Not Pi."). Pointer row: `<div class="frow" data-key="more"><span><span class="name">Claude Code has more filters.</span></span><button class="btn" data-act="show-claude">Show Claude Code</button></div>` appended inside the first Filters group when `all && seen.scopes?.includes("claude")`. Agent-scope lines: in Filters, `<h2>Mute rules</h2><p class="sub small subtle">Mute rules are set for all agents. <button class="linkbtn" data-act="show-all">Switch to All agents</button></p>` for `claude|codex|qoder`; in Channels, `<h2>Webhooks</h2>` and the webhooks line or the Pi own-file line chosen by `openable(seen)` (for Pi only; every other agent reads the shared file). In `caption()`, `clickToFocus` on an agent scope now reads "The notification tool server follows All agents." (update the const `toolServer` at `delivery.check.ts:160` to match). Dot: count `fields.filter(f => f.Overridden && sectionOf[f.Key] === id)` per section on agent scopes and append the markup from Global Constraints to that label, with the agent's name from `seen.name`.
- [ ] **Step 4: Run the local gate; expected PASS.** Checkpoint.

### Task 4: `delivery.ts`: scope menu, section state, routing, focus

**Files:**
- Modify: `frontend/src/delivery.ts` (`render` lines 97-109, `click`, `change`)
- Test: `frontend/checks/delivery.check.ts`

**Interfaces:**
- Consumes: `menu`, `Seen` additions, link `data-act`s from Tasks 2 and 3; `agents`, `agentIcons` from `sounds.ts` (`agents[""]` is "All"; the menu's first option label is "All agents").
- Produces (Task 2 already added `let section`, the `delivery-section` branch in `change()` and `showSection`): function `choose(ctx: Ctx, a: string): void` (sets `agent`, `ctx.remember("delivery-agent", a)`, calls `open(ctx)`; the caller renders). `render` additionally passes `scopes: tabs(ctx)` to `deliveryHTML`.

- [ ] **Step 1: Write the failing tests** in `delivery.check.ts`, with a helper `showSection = (value: string) => delivery.change(ctx, {dataset: {}, name: "delivery-section", value, closest: () => null} as any, "change")`:
  - Menu: `delivery.render(ctx)` contains `<select name="delivery-agent" data-act="scope">`; the options inside that one select (regex scoped to `<select name="delivery-agent"[\s\S]*?</select>`) have values `["", "claude", "qoder", "pi"]`, first label `All agents`; no `type="radio" name="delivery-agent"` remains. Replace the old assertion at line 132 with this. Also change line 699 (`/value="claude" checked/`) to `/value="claude" selected/`: these two are the only assertions whose expectation changes meaning.
  - The `tab()` helper (agent change) still works unchanged and an agent change calls `LoadDelivery` once as before.
  - A section switch: `calls.length = 0; showSection("channels"); await settle();` then `calls` is empty (no `LoadDelivery`, no `SaveDelivery`); `render` now shows the Webhooks heading and not "Mute rules".
  - Draft and pending Telegram survive a switch; an agent change clears Telegram but keeps the draft: reuse the existing fixtures that set `draft` and the pending service, then `showSection`, assert both still drawn; then `tab("claude")`, assert pending service gone and add-rule draft text kept after returning to All.
  - Review Focus 1 (a regression guard: `change()` already clears `refused` before any new branch): type `99` into `delaySeconds` (over 25), blur it (`change` type `focusout`), `showSection("filters")`, `showSection("timing")`: html shows the stored value and no `Not saved`.
  - Review Focus 4: with `ctx.installs = null` (restore it afterwards) the render has no `data-act="scope"` and no `name="delivery-section"`; with an observer `{Agent: "pi", State: "unmanaged", Reason: "…"}` chosen as the agent, and with a `loadFails` toggle added to the fake `App.LoadDelivery` (it does not exist yet) set, no `name="delivery-section"`.
  - Links: `delivery.click(ctx, button("show-claude"))` → agent becomes `claude` (`remembered` gets `["delivery-agent","claude"]`), one `LoadDelivery("claude")`, `ctx.focus === '[data-act="scope"]'`; `button("show-all")` likewise for `""`.
  - Shown section fallback: choose `pi` while `section` is `timing`: render has the Filters radio checked; choosing All again shows Timing.
- [ ] **Step 2: Run `node checks/delivery.check.ts`; expected FAIL.**
- [ ] **Step 3: Implement.** `render`: replace the radio fieldset with `<label class="scope">Settings for ${menu('name="delivery-agent" data-act="scope"', tabs(ctx).map(a => [a, a ? agents[a] : "All agents"]), agent ?? "")}</label>`, kept behind `ctx.installs`. `change()`: a `t.name === "delivery-section"` branch after `notice = null; refused = "";` that sets `section = t.value` and returns `ctx.render()` (no `open`, no save); the `delivery-agent` branch calls `choose` then `ctx.render()`. `click()`: cases `show-claude` / `show-all` call `choose`, set `ctx.focus`, and `ctx.render()`. `agentIcons` import stays only if still used.
- [ ] **Step 4: Run the local gate and `npx tsc --noEmit`; expected PASS.** Checkpoint.

### Task 5: Styles

**Files:**
- Modify: `frontend/src/style.css` (near `fieldset.seg`, line 97, and the `@media (max-width: 720px)` block, line 207)

**Interfaces:**
- Consumes: classes `pills`, `scope`, `dot`, `sr` from Tasks 2-4. Tokens in `:root`: `--subtle`, `--raised`, `--selected`, `--hover`, `--primary`, `--fast`, `--r-s`, `--r-m`. There is no `--on-primary` and no `.btn.primary`: the selected pill and the dot on it use `var(--on-cta)` on `var(--primary)` (about 4.7:1 light, 5.5:1 dark; plain white on the dark `--primary` is about 3.2:1 and fails AA).

- [ ] **Step 1: Add the rules**, porting the look from `routing.html` lines 56-68: `.head` already wraps; `fieldset.pills` (no border, `display: flex; flex-wrap: wrap; gap: 8px; margin: 0 0 20px; padding: 0`), legend visually hidden like `.seg legend`; `.pills label` pill (min-height 36px, padding 0 16px, `border-radius: 999px`, `background: var(--selected)`, icon 16px, `gap: 8px`, `position: relative`), `.pills input` the same invisible overlay as `.seg input`, `.pills label:hover` `var(--hover)`, `.pills label:has(:checked)` primary background with `font-weight: 600`, `.pills label:has(:focus-visible)` the same 3px outline as `.seg`; `.dot` 6px circle in `var(--primary)`, white while the label is checked; `.sr` visually hidden (position absolute, 1px, `clip-path: inset(50%)`); `.scope` flex row, 8px gap, `.scope .select` min-width 140px. `fieldset.seg` stays untouched (Sounds and Sessions use it).
- [ ] **Step 2: Narrow rule.** Inside the 720px media block let `.head` and `.pills` wrap and the `.scope` span the row, so nothing needs a horizontal scroll.
- [ ] **Step 3: Build.** `cd desktop/frontend && npm run build`; expected PASS (type check and bundle). Checkpoint.
- [ ] **Step 4: Look at it** (manual, not automatic): `npm run dev`, or the live-reload dev app, light and dark: three pills on All and Claude Code, two on Pi, dot visible on a Codex or Claude override, selected pill readable in both themes. Record what was seen.

### Task 6: Docs

**Files:**
- Modify: `.design/agent-chime/INFORMATION_ARCHITECTURE.md` (nav entry and site map at lines 12 and 17; agent tabs lines 25-26; the Delivery hierarchy at lines 43-47, deleting the "settings only Claude Code, Codex and Qoder share" group; lines 90-91), `.design/agent-chime/DESIGN.md` (pill tabs and the scope menu in the controls table; icon rows at lines 51-52 and 80-81; the line saying `tuning-2` is not yet approved), `.design/agent-chime/mockups/sign-off.md` (note the Delivery shots are stale, point to `routing.html`), `.design/agent-chime/mockups/index.html` (a pointer from the old Delivery view to `routing.html`), `desktop/README.md` (lines 5, 14, 17, 18: user-facing "Delivery" → "Routing"), `desktop/CHANGELOG.md` under `[Unreleased]`
- Modify: `docs/superpowers/specs/2026-12-07-routing-screen-design.md` status line: built.

- [ ] **Step 1: Edit each file as listed**, wording only; read each location first, since the line numbers come from the spec and may have shifted.
- [ ] **Step 2: Confirm nothing stale remains.** `grep -rn "Delivery" desktop/README.md .design/agent-chime/*.md` should list only places that name the view key or Go service on purpose; list those you left.
- [ ] **Step 3: CHANGELOG entry** under `[Unreleased]` in a new `### Changed` heading (it has only "Fixed"): one line, "The Delivery page is now Routing: Timing, Filters and Channels tabs and a Settings for menu; nothing you saved changes."

### Task 7: Final verification

- [ ] **Step 1:** `cd desktop/frontend && for f in checks/*.check.ts; do node "$f" || exit 1; done && npm run build`; expected PASS (spec criteria 1 to 3).
- [ ] **Step 2:** `cd desktop && go test -count=1 ./settings/`; expected PASS (a guard; no Go change). The `isolated` wrapper may be used locally.
- [ ] **Step 3: By hand in the built app** (criterion 5, light and dark): three tabs on All and Claude Code and two on Pi; at a 720 px wide window the heading, menu and tabs wrap and `main.scrollWidth <= main.clientWidth` (`main`, not `documentElement`: `body` is `overflow: hidden`, so the document can never overflow); by keyboard, Tab reaches the menu, changing the menu keeps focus on it, arrow keys move along the section radios and keep focus on the chosen one, and "Show Claude Code" and "Switch to All agents" leave focus on the menu (a mouse click in the web view leaves focus on `body`, so `main.ts` ignores the hint then, the same as "Use default" today); type 5 in "Wait before notifying", click Filters, click Timing, the field shows 5 and the settings file holds it. Record each result; anything not run is reported as not run.
- [ ] **Step 3b: Decision if the typing check fails.** If clicking a pill does not blur the number field in the web view (the 5 is not in the file), the fix is decided now: in the `delivery-section` branch of `change()`, before setting `section`, send each typed number that is valid through the same `typing(ctx, key, text, "change")` path, then add a check that a section switch saves it. Do not reopen the design.
- [ ] **Step 4:** `git status` shows only the files named in this plan plus the design and plan files. Report to the owner what they can do now and what was not checked.
