# Agent Chime GitHub Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A one-page site for Agent Chime in Hallmark's Dusk theme, served by GitHub Pages at `k97.github.io/agent-chime`.

**Architecture:**
- The site is static: `site/index.html`, `site/styles.css` and Hallmark's generated `site/tokens.css` and `site/base.css`, plus images in `site/assets/`.
- There is no build step and no JavaScript.
- A Pages workflow publishes `site/` whenever it changes on main.

**Tech Stack:**
- HTML and CSS. Fonts are Wix Madefor from Google Fonts.
- `cwebp` and `sips` for images.
- Hallmark's `theme.mjs` and `sloplint.mjs`.
- A small Node script for the path check.
- GitHub Actions: `configure-pages`, `upload-pages-artifact`, `deploy-pages`.

**Spec:** `docs/superpowers/specs/2026-12-13-agent-chime-gh-page-design.md`. It holds every word of copy, every fact the page may state, and the decisions table.

## Global Constraints

- **Copy:** use the spec's "Page and copy" text exactly. Tighten if needed, but add no claim that isn't in the spec's Facts list.
- **Paths:** never start a `src`, `href` or `url()` with `/`. Use relative paths, or absolute `https://` URLs.
- **Size:** `site/` stays under 1 MB in total.
- **No JavaScript**, and no third-party requests other than Google Fonts.
- **The Hallmark Floor:**
  - all 16 rules in `~/.claude/skills/hallmark/SKILL.md` hold;
  - line 1 of `site/styles.css` is the stamp;
  - the stamp records the rule 81 waiver: "the owner's own brand image".
- **Hallmark layout picks:**
  - theme: `dusk` (by request);
  - draw: `230c7f`, with the shape swapped to a Counter hero, as the spec explains;
  - nav: slab, not sticky;
  - footer: statement.
- **Screenshots:**
  - each window is shown bare, with its shadow from CSS (`--shadow-card`);
  - no glass frame around a window.
- **Never show:** private repo names (`rkarthik-zehn`, `dock-tile`, `Recipe-Calculation-updates`) or the home folder path (`/Users/karthik`).
- **Don't commit `.hallmark/`.** Add it to `.git/info/exclude`.

## Review Focus

1. **Served under `/agent-chime/`.** A `/`-rooted path works on `localhost:<port>/` but 404s on Pages. Pinned in Task 2 by `scripts/check-site-paths.mjs` and by a dev server that mounts the site at `/agent-chime/`.
2. **Fold at 1280 × 800.** The headline, sentence and Download button must all be visible beside the wide Sounds window. Pinned in Task 2 by `sloplint --stage hero`, which runs Floor rule 12.
3. **Phone at 390px.** The window must stack under the actions with no sideways scroll. Pinned in Task 3 by the render tier at 390 and a check that `scrollWidth` equals 390.
4. **Wide screen at 1920.**
   - The 1600px wash scales up without visible banding, and the container stays capped.
   - The fade from wash to slate runs at least 160px.
   - Pinned in Task 3 by a render at 1920 and an eyeball check.
5. **Private data leaks.** The Sessions crop must end above row 2. Pinned in Task 1 by looking at the crop and running a `grep` for the private strings.

---

### Task 1: Page images

**Files:**
- Create: `site/assets/sounds.webp`, `site/assets/sessions.webp`, `site/assets/routing.webp`, `site/assets/hero-bg.webp`, `site/assets/icon.webp`, `site/assets/favicon.png`

**Interfaces:**
- **Produces:** the six files above. Tasks 2 and 3 refer to them by relative path, `assets/<name>`.

**Sources:**
- Karthik's dark screenshots:
  - `~/Desktop/Screenshot 2026-12-13 at 6.21.20 pm.png` (Sounds)
  - `… 6.21.28 pm.png` (Sessions)
  - `… 6.21.37 pm.png` (Routing)
  - Each name has a narrow no-break space before "pm", so match them with a `6.21.20*` glob.
  - Copies are in the session scratchpad as `shots/dark-1..3.png`.
- The folio background: `http://localhost:47820/work/bg/agent-chime-bg.webp`.
- The folio logo: `http://localhost:47820/work/logos/agent-chime-logo-dark.webp`, 256px. If the folio dev server is down, use the scratchpad copies in `shots/`.

- [ ] **Step 1: Crop each window and convert it to WebP.**
  - All three shots are 2222 × 1582, with a transparent shadow margin. The window box is `112 76 1998 1358`.
  - Sounds and Routing: `cwebp -q 82 -alpha_q 90 -crop 112 76 1998 1358 -resize 1600 0 <src> -o site/assets/<name>.webp`.
  - Sessions: the same, with crop height `516` (window top to the bottom rule of row 1), giving `-crop 112 76 1998 516`.
- [ ] **Step 2: Copy the background.** Copy the folio background to `site/assets/hero-bg.webp` unchanged.
- [ ] **Step 3: Copy the logo and make the favicon.**
  - Copy the logo to `site/assets/icon.webp`.
  - Convert it with `sips -s format png -Z 64 … --out site/assets/favicon.png`.
- [ ] **Step 4: Verify the crops by eye.**
  - Read `sessions.webp`. It must show "Sessions", "New sessions start as" and the `gh-pages · k97/gh-pages` row with its four levels. No text from row 2 may show.
  - Read `sounds.webp` and `routing.webp`. Each must be cut exactly at the window's edge: no black band, and no clipped title-bar buttons. If an edge is off, adjust the crop box and redo Step 1 for that file.
- [ ] **Step 5: Check size and private data.**
  - Run `du -sh site` and expect under 1 MB.
  - Run `grep -rl "rkarthik-zehn\|dock-tile\|/Users/karthik" site` and expect no output. WebP data can't contain these strings, so this is a guard for later tasks.
- [ ] **Step 6: Commit.** `git add site/assets && git commit -m "Site: page images from the alpha.12 dark screens"`

### Task 2: The path check, the dev server, the nav and the hero

**Files:**
- Create: `scripts/check-site-paths.mjs`, `site/index.html`, `site/styles.css`
- Generated: `site/tokens.css` and `site/base.css`, by `node ~/.claude/skills/hallmark/scripts/theme.mjs scaffold dusk --dir site`

**Interfaces:**
- **Consumes:** `site/assets/*` from Task 1.
- **Produces:**
  - The `index.html` skeleton (`<head>`, the nav and `<main>` with the hero section), which Task 3 appends sections to.
  - The class names `.btn` and `.btn--ghost`. Task 3 reuses them and defines no other button style (Hallmark F15: one primary button style).
  - The dev server at `http://localhost:4173/agent-chime/`.

- [ ] **Step 1: Write `scripts/check-site-paths.mjs`.**
  - It reads every `*.html` and `*.css` in `site/` and collects each `src=`, `href=`, `srcset` entry and `url()` value.
  - It **fails** (exit 1, one line per problem) when a value:
    - starts with `/`; or
    - is relative but its file doesn't exist under `site/` (ignore `#…`, `mailto:` and `https:`); or
    - matches `rkarthik-zehn|dock-tile|/Users/karthik`.
  - It **passes** with `site paths ok (<n> checked)`.
  - It also fails when `site/index.html` is missing.
- [ ] **Step 2: Run it before the page exists.** Run `node scripts/check-site-paths.mjs`. Expected: FAIL, because `site/index.html` is missing.
- [ ] **Step 3: Scaffold and exclude.**
  - Run the scaffold command above, with `--dealt "by request"`.
  - Add `.hallmark/` to `.git/info/exclude`.
- [ ] **Step 4: Start the dev server under the subpath.**
  - Create the folder `<scratchpad>/pages` and symlink `<scratchpad>/pages/agent-chime` to the repo's `site/`.
  - Run `python3 -m http.server 4173 -d <scratchpad>/pages` in the background.
  - Expected: `curl -sI http://localhost:4173/agent-chime/assets/sounds.webp` returns `200`.
- [ ] **Step 5: Write the head, nav and hero.**
  - **Head:**
    - `<title>Agent Chime: know when your coding agent needs you</title>`;
    - a meta description (the hero sentence);
    - `og:image` = `https://k97.github.io/agent-chime/assets/sounds.webp`;
    - favicon = `assets/favicon.png`;
    - the Wix Madefor link from the Dusk theme file's build hint.
  - **Stylesheet order:** `tokens.css`, then `base.css`, then `styles.css`.
  - **Nav (slab, not sticky):** `icon.webp` at 32px, then "Agent Chime", a "GitHub" link, and a "Download" `.btn`.
  - **Hero:** a Counter layout with the copy from spec § 1.
    - The background is `hero-bg.webp`, `object-fit: cover`. A bottom gradient fades it into `--color-paper` over at least 160px.
    - Head text is `--color-day-ink`.
    - The Sounds window sits at the right, over the apricot glow, with `--shadow-card` as a `filter: drop-shadow` and `--radius-card`. Give it `fetchpriority="high"` and its `width`/`height` (1600 × 1087).
  - **Download links** go to `https://github.com/k97/agent-chime/releases/latest`. GitHub links go to `https://github.com/k97/agent-chime`.
- [ ] **Step 6: Write the stamp.**
  - Line 1 of `site/styles.css` is the scaffold's stamp skeleton, filled in:
    - `theme: dusk (by request)`
    - `draw: 230c7f (shape → Counter hero, user picked screen beside head)`
    - `dusk: folio-wash/periwinkle-apricot/bare-window`
    - the signature: "Quiet this chat"
  - Then the critique line.
  - Then `waive 81: hero wash is the owner's own brand image (folio agent-chime-bg)`.
- [ ] **Step 7: Run the path check.** Run `node scripts/check-site-paths.mjs`. Expected: `site paths ok`.
- [ ] **Step 8: Run the hero lint.**
  - Run `node ~/.claude/skills/hallmark/scripts/sloplint.mjs site/index.html site/styles.css --genre modern-minimal --render --stage hero --url http://localhost:4173/agent-chime/`.
  - Expected: no `FAIL`. Fix or waive every `REFLEX` in the stamp.
- [ ] **Step 9: Hero review.** Run Hallmark's hero review in a fresh context (`gates.md` § 6). The reviewer reads `review-hero.md`, not you. Act on its first word.
- [ ] **Step 10: Commit.** `git add scripts/check-site-paths.mjs site/index.html site/styles.css site/tokens.css site/base.css && git commit -m "Site: nav and hero for the Agent Chime page"`

### Task 3: Sections 2 to 7

**Files:**
- Modify: `site/index.html`, `site/styles.css`

**Interfaces:**
- **Consumes:**
  - `.btn` and `.btn--ghost`, and the Dusk tokens, from Task 2;
  - `assets/sessions.webp` (1600 × 413) and `assets/routing.webp` (1600 × 1087) from Task 1;
  - `assets/icon.webp` for the download well.

- [ ] **Step 1: Write sections 2 to 7** with the spec's copy and compositions.
  - Each section is a `<section>` with an `<h2>`, on `--color-paper`.
  - **§3 account list:** a round initial in `--color-paper-3`, the status word in `--color-accent` for "Set up", and the closing strip in `--color-accent-2`.
  - **§4:**
    - The hand-off card is a bone well (`--color-well`) holding one `--color-card`, with the text in `--color-well-ink`.
    - The four levels are a `<dl>` with ruled rows.
  - **§6:** the download well holds the icon, the name, the platform line and `.btn`.
  - **§7:** the statement is set at `--text-section`. The links are separate `<a>`s; per Floor 10, nothing joins them with a middle dot.
  - Images below the hero get `loading="lazy"`, plus `width` and `height`.
- [ ] **Step 2: Run the path check.** Run `node scripts/check-site-paths.mjs`. Expected: `site paths ok`.
- [ ] **Step 3: Run the full lint.**
  - Run `node ~/.claude/skills/hallmark/scripts/sloplint.mjs site/index.html site/styles.css --genre modern-minimal --render --url http://localhost:4173/agent-chime/`.
  - Expected: no `FAIL`.
  - Walk `gates.md` § 5. Confirm or dismiss every `WARN`, and waive with a reason or fix every `REFLEX`.
- [ ] **Step 4: Check widths.**
  - Open the render tier's screenshots at 390, 1280 and 1920.
  - At 390: `document.documentElement.scrollWidth === 390`.
  - At 1920: the wash isn't banded, the container is capped, and the fade runs at least 160px.
  - Keyboard: Tab through the page. Every link and button shows its focus ring straight away.
- [ ] **Step 5: Finish review.** Run the finish review in a fresh context (`gates.md` § 6). Act on its first word and score the fixes. Then re-run Steps 2 and 3.
- [ ] **Step 6: Commit.** `git add site && git commit -m "Site: sections, download well and footer"`

### Task 4: Pages workflow

**Files:**
- Create: `.github/workflows/pages.yml`

**Interfaces:**
- **Consumes:** `site/` as built.
- **Produces:** a Pages deployment once Pages is set to "GitHub Actions" (Task 5).

- [ ] **Step 1: Write `pages.yml`.**
  - `name: Pages`
  - **Triggers:** `on.push.branches: [main]` with `paths: [site/**, .github/workflows/pages.yml]`, plus `workflow_dispatch`.
  - **Permissions:** `contents: read`, `pages: write`, `id-token: write`.
  - **Concurrency:** group `pages`, with `cancel-in-progress: false`.
  - **Job `deploy`:**
    - `runs-on: ubuntu-latest`
    - `environment: { name: github-pages, url: ${{ steps.deploy.outputs.page_url }} }`
    - steps: `actions/checkout@v4`, then `node scripts/check-site-paths.mjs`, then `actions/configure-pages@v5`, then `actions/upload-pages-artifact@v3` with `path: site`, then `actions/deploy-pages@v4` with `id: deploy`.
- [ ] **Step 2: Lint the workflow.** Run `go run github.com/rhysd/actionlint/cmd/actionlint@latest .github/workflows/pages.yml`. Expected: no output, exit 0.
- [ ] **Step 3: Commit.** `git add .github/workflows/pages.yml && git commit -m "Pages workflow: publish site/ from main"`

### Task 5: Ship (every step needs Karthik's yes at the time)

- [ ] **Step 1: Show Karthik the page.**
  - Show the local page at `http://localhost:4173/agent-chime/` and the 390, 1280 and 1920 renders.
  - Ask him to annotate it with `plannotator annotate http://localhost:4173/agent-chime/`.
  - Address his notes, then re-run Task 3 Steps 2 and 3.
- [ ] **Step 2: Open the PR** (with his OK). Push `k97/gh-pages` and open a PR to `main` with `gh pr create`.
- [ ] **Step 3: Turn on Pages** (with his OK). Run `gh api -X POST repos/k97/agent-chime/pages -f build_type=workflow`. Expected: JSON with `"build_type":"workflow"`.
- [ ] **Step 4: Verify the live page** after he merges.
  - `gh run watch` the Pages run.
  - `curl -sI https://k97.github.io/agent-chime/` returns `200`.
  - `curl -sI https://k97.github.io/agent-chime/assets/sounds.webp` returns `200`.
- [ ] **Step 5: Set the repo's homepage** (optional, with his OK). Run `gh repo edit k97/agent-chime --homepage https://k97.github.io/agent-chime/`.
