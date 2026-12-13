# Agent Chime GitHub page: design

Agreed with Karthik on 2026-12-13 in the Plannotator Inbox thread "agent-chime-gh-page". His answers are marked **(Karthik)**. Calls Claude made are marked **(call)** and are open to correction in this review.

## Intent

A one-page site for Agent Chime at `k97.github.io/agent-chime`. A developer who runs Claude Code or Codex on a Mac should understand what the app does within one screen, see it working, scan its features, and download the alpha.

The tone is calm and exact. It should not sound pretentious, and it should not undersell the app.

**What it competes with:** not another app. It competes with the agents' own terminal bell, and with the habit of checking back.

### Goals

- Say what Agent Chime does in the hero.
- Show the real app: alpha.12 screens in dark mode.
- List the features fast, with the per-chat quieting as the one thing a visitor remembers.
- Make Download the main action.

### Non-goals

- No docs site, blog, changelog, pricing or second page.
- No analytics on the site.
- No custom domain.
- No JavaScript (the page needs none).

### Anti-goals (it fails if it does any of these)

- States a fact the alpha.12 code contradicts, such as Windows support or the agents it sets up.
- Invents a number, quote, logo or user.
- Shows the names of Karthik's private repos.
- Breaks once it is served under the `/agent-chime/` path.

## Facts the page may state (checked against the code at `5048740a`, alpha.12)

- **Platform:** macOS 12 or later, a universal `.dmg` for Apple silicon and Intel. There is no Windows build.
- **Set up for you:** Codex, OpenCode, Gemini CLI, Antigravity and Claude Code. Claude Code is set up as a plugin from Agent Chime's marketplace.
- **Not set up yet:** Cursor CLI, Pi and Qoder.
- **Events on the Sounds screen:** Task complete, Review ready, Question, Permission request, Plan ready, Session limit, Agent error, API error, API overloaded.
- **Sounds:** only Claude Code and Codex have a sound of their own per event. The other agents play the system's default sound.
- **Chat levels:**
  - Notify: alerts as you set them up.
  - Sound off: alerts without sound.
  - Quiet: stops "done", "review" and "agent stopping" alerts; questions, permission requests and errors still arrive.
  - Mute all: nothing alerts, not even permission requests.
- **MCP tools:** `notify`, `notification_status`, `set_session_quiet`. Agent Chime doesn't install the MCP server. Quieting a chat from inside it hasn't been tried widely with real agents.
- **Webhooks:**
  - Destinations: Slack, Discord, Telegram, Lark or a custom address.
  - They stay off until you add an address, and the saved address is masked.
  - Quiet holds back routine webhooks, and Mute all stops them.
- **Usage counts:** sent once per start to Google Analytics: app version, operating system and a random ID. You can turn this off in Preferences.
- **Origin:** a fork of agent-notifications by 777genius, under GPL-3.0. The engine does the notifying, and Agent Chime adds the app.
- **The Download link** is `https://github.com/k97/agent-chime/releases/latest`.
  - Release file names change with each version, so the page links to the release page, not the `.dmg`.
  - `/releases/latest` skips releases marked as pre-release. Alpha.12 isn't marked, so the link works today. If alphas are ever marked as pre-release, this link must change.

## Decisions

| Decision | Choice | Who |
| --- | --- | --- |
| Theme | Hallmark **Dusk**, dark slate | Karthik |
| Hero visual | The real Sounds screen beside the headline | Karthik |
| Screenshot mode | Dark, alpha.12 (Karthik's captures from 2026-12-13, 18:21) | Karthik ("whatever goes well") |
| Headline | **Know when your agent needs you.** | Karthik |
| Hero background | The folio's `agent-chime-bg.webp` (1600 × 900), not a stock photo | Karthik |
| Build and publish | Plain HTML and CSS in `site/` on main, published by a GitHub Pages workflow | Karthik ("looks good") |
| Screenshot framing | Each window shown bare, with its own macOS shadow. No glass card around it (that would be glass on a window). Glass is used only behind content, never as a frame | call |
| Sessions screen | Cropped to row 1 (the `gh-pages` session). Rows below show private repo names | call |
| Preferences screen | Not used: it shows the home folder's path | call |
| Hero layout | Counter hero: the download beside the screen, filling the screen under the nav. The draw's Marquee Hero is swapped out because it allows no product in the fold | call |
| Nav | Slab, one line: the dark app-icon tile and "Agent Chime", a GitHub link, and a Download pill. Dark ink over the pale wash. It scrolls away with the page and is not sticky, so the hero needs no script and no slate glass | call |
| Footer | Statement: one closing line large, the links under it, then the credit line | call |
| Brand mark | The folio's `agent-chime-logo-dark.webp`, a dark tile that reads on the pale wash and on slate. It is also the favicon | call |
| Credit line | "By Karthik Rajendran. Built on agent-notifications by 777genius, under GPL-3.0." The name links to `https://www.rkarthik.co/work/agent-chime` | call |
| Usage counts | Stated in one line in the alpha section | call |

**The wash.** Hallmark normally flags a plain wash behind the hero (rule 81). It is waived on record in the CSS stamp, because the wash is the owner's own brand image.

The hero puts the headline in `--color-day-ink` on the pale left of the wash. The Sounds window sits on the right, over the apricot glow. The hero's foot fades into `--color-paper` across at least 160px.

## Page and copy

Every visible word is fixed here, about 400 in total. The builder may tighten wording but must not add claims.

**Nav.** Agent Chime · GitHub · [Download]

### 1. Hero (Counter)

- **Headline:** Know when your agent needs you.
- **Sentence:** Choose which agent events reach you, how they sound, and where.
- **Actions:** [Download for macOS] (primary) and [View on GitHub] (ghost).
- **Under the actions, small:** Free and open source. Early alpha for macOS 12 or later.
- **Visual:** the Sounds window (dark-1). Alt text: "Agent Chime's Sounds screen in dark mode: a tab per agent, switches for notifications and sound, a volume slider, and a row per event, each with its own sound, a play button and an on switch."

### 2. Looking away is the point. (Rows)

- **Lead:** Coding agents work on their own for minutes at a time. When one finishes, asks or gets stuck, it waits in a terminal you aren't watching.
- **Body:** the nine events in a ruled list three columns wide: Task complete, Review ready, Question, Permission request, Plan ready, Session limit, Agent error, API error, API overloaded.
- **Caption:** Each event gets its own switch and title. In Claude Code and Codex, it gets its own sound too, and that can be one of your own audio files.

### 3. One screen sets it up. (Dusk account list)

- **Lead:** Tick the agents you use and press Set up. No terminal, no JSON.
- **Rows** (a round initial, the name, a note in muted ink, and a status word):

| Agent | Note | Status |
| --- | --- | --- |
| Claude Code | Installed as a plugin from Agent Chime's marketplace | Set up (periwinkle) |
| Codex | Asks you to trust the new hooks once | Set up |
| OpenCode | A Restart button reloads the desktop app | Set up |
| Gemini CLI | | Set up |
| Antigravity | Alerts when a task finishes | Set up |

- **Closing strip, in apricot:** Cursor CLI, Pi and Qoder can't be set up yet.
- **Tally line:** macOS 12 or later. Apple silicon and Intel.

### 4. Quiet this chat. (Split, the signature)

- **Lead:** On a migration you want every question. On a chore, silence until something needs you.
- **Hand-off card** (a bone well holding one white card):
  - "keep this chat quiet"
  - under it, muted: "The agent calls `set_session_quiet` through the notifier's MCP server."
- **Right column:**
  - the Sessions strip (dark-2, row 1). Alt text: "One chat in the Sessions screen with its four levels: Notify, Sound off, Quiet and Mute all."
  - under it, the four levels as a ruled list, using the wording from Facts.
- **Note, muted:** New in this alpha, and not yet tried widely with real agents.

### 5. Out to Slack. (Showcase)

- **Lead:** Send the same events past your desk: to Slack, Discord, Telegram, Lark or your own address.
- **Line:** Webhooks stay off until you add an address, and the saved address is masked. Quiet chats hold back routine webhooks too.
- **Visual:** the Routing window (dark-3). Alt text: "The Routing screen's Channels tab: click a notification to return to the terminal, and webhooks with a service menu, an address field and an Enabled switch."

### 6. Still an early alpha. (Split, closing on the download)

- **Lines:**
  - It runs on macOS today, and Windows isn't built yet. The next job is testing it widely and making it stable.
  - It sends usage counts once per start: the app version, operating system and a random ID. You can turn this off in Preferences.
  - Agent Chime is a fork of agent-notifications by 777genius. That engine does the notifying, and Agent Chime adds the app.
- **Beside the lines, a download well:** the app icon, "Agent Chime", "Latest alpha for macOS 12 or later, Apple silicon and Intel", and [Download for macOS].
  - No version number, because it would go stale with each release.

### 7. Footer (Statement)

- **Statement:** Look away. It'll chime.
- **Links:** GitHub · Releases · Report a bug (`/issues/new/choose` if it exists, otherwise `/issues`) · License (GPL-3.0)
- **Credit line:** as in Decisions.

## Constraints

- **No `/`-rooted URLs.** The site is served at `/agent-chime/`, so every `src` and `href` is relative, or an absolute `https://` URL.
- **The Hallmark Floor holds** (the 16 rules in `~/.claude/skills/hallmark/SKILL.md`). `sloplint --render` must be clean.
- **Plugin installs copy the whole repo** (marketplace `source: "./"`), and `site/` ships with them, like `docs/` already does. Keep `site/` under 1 MB.
- **Fonts:** Wix Madefor Display and Text, from Google Fonts. These are the only third-party requests.
- **Head tags:** `<title>`, a meta description, `og:image` (the Sounds screenshot) and a favicon.

## Approaches considered

1. **`site/` on main, published by a Pages workflow (chosen).** It has no build step, edits ship with normal PRs, and the stale `gh-pages` branch is left alone.
2. **Push to the `gh-pages` branch.** This replaces the branch's stale 2025 code, and the site's files would live apart from the app's code.
3. **Astro or Vite.** A build step and dependencies for one page, with nothing gained.

## Left to the builder

- Exact spacing and sizes inside the Dusk tokens and Hallmark's scale.
- The responsive behaviour at 390, 768, 1280 and 1920.
- How the footer links are separated. They are separate links on the page, never joined by middle dots (Floor 10).
