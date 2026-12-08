# Agent Chime design

Visual reference: `mockups/index.html` (built on the approved wireframes in the plan,
section 3). Renders from macOS WebKit are in `mockups/shots/`.

## Basis and limits

Token values follow the Dropbox Interface Guidelines (DIG 7.2.0, `vis2023` theme), read from
stylesheets on dropbox.com on 2026-12-03. Public pages were inspected; the signed-in Dropbox
apps were not. Agent Chime uses no Dropbox code, logo, name, artwork or typeface. Sharp
Grotesk and Atlas Grotesk are proprietary.

## Tokens

The `:root` block of the mockup is the source; Task 6 copies it into `style.css`.

| Group | Values |
| --- | --- |
| Font | `-apple-system, "Segoe UI Variable", "Segoe UI", system-ui, sans-serif` |
| Type | Body 14/22, small 12/20, view title 22/28 semibold, button 13 semibold |
| Spacing | 4, 8, 12, 16, 24 |
| Radius | 6 fields, 8 buttons and nav items, 12 panels and window |
| Accent | `#0061fe` light, `#488eff` dark; one accent only |
| Primary button | Near-black on light, near-white on dark |
| Focus | 3px accent outline |
| Motion | 0.2s `cubic-bezier(.4,0,.6,1)`; none under reduced motion |
| Theme | Follows the system (`color-scheme: light dark`) |

## Controls: native first

| Control | Built as |
| --- | --- |
| Window | macOS: transparent title bar over full-size content, title hidden, native traffic lights kept; sidebar and content run to the top edge. A 28 px top strip drags the window (`--wails-draggable`) and holds no control; the icon rail is 84 px so the traffic lights stay over the sidebar. Windows: the system title bar |
| On/off | `<input type="checkbox" switch>`. A real switch on macOS; WebView2 shows a checkbox |
| Sound menu | Native `<select>` with `<optgroup>`; closed state is a bordered box (`appearance: none`, 1px `--border`, 8 px radius, `--bg`, 36 px high, `alt-arrow-down-linear` chevron on the right), "File missing" in the alert colour. The popup list is the system's own. Same on Windows |
| Sidebar | Full (icons and labels) or an icon rail, switched by a `panel-left-linear` button (`aria-expanded`) and remembered like the last view; below 720 px the rail is forced and the button hidden |
| Volume | `<input type="range">` with `accent-color` |
| Agent tabs, quiet levels | Radio group styled as a segmented control (the web view has no native one) |
| Routing section tabs | Timing, Filters and Channels: radios in a `<fieldset class="pills">` (legend "Section", `name="delivery-section"`) drawn as icon pills, the selected one filled. Not an ARIA tablist. A pill carries a dot, with a screen-reader label, when the chosen agent has an override on it |
| Settings for menu | Routing's agent picker, in place of agent tabs: a native `<select name="delivery-agent" data-act="scope">`, first option "All agents". Drawn only once the installed engines are known |
| Choose file… | Native open dialog through Wails |
| Title and Send test | Row that expands under the event; a native menu cannot hold a text field |
| Number | `<input type="number">` with the unit written after it |
| Settings groups | A small heading over a bordered group of rows: label and caption left, control right; the control wraps below when narrow |
| Webhook address | `<input type="password">`, always empty; the masked stored address is its placeholder |
| Launch screen | Fills the window while the app starts, with no sidebar: the app icon at 128 px (`desktop/frontend/src/assets/icon-light.png` or `icon-dark.png`), "Agent Chime" in the view title style, "Starting…" in subtle text and an indeterminate `<progress>` in the accent colour |
| Webhook events | Native `<details>` as the last row of the Webhooks group, summary "Choose events" with the system's own triangle, closed at first and kept open across redraws once opened. Summary in the row name style (500), 56 px high, `--hover` on hover, `--line` above it and between the event rows, focus ring drawn inward because the group clips; each row is the event icon, name and switch |
| Buttons | `<button>` |

## Overrides

On an agent tab an overridden control carries "Only <agent> · Use default" beneath its label.
The mockup shows this on an event row of Sounds and on Routing fields; volume and the master
switches use the same line. On Routing any field of a chosen agent can carry it, whether a switch,
number or menu, and it sits below the field's caption when there is one. "Use default" removes the
agent's value, so the row shows the value of `All agents` again. Mute rules and webhooks are on
`All agents` only and have no override. With Claude Code, Codex or Qoder chosen, Routing says the mute rules are set for all agents; with any agent that reads the shared settings file chosen, it says the same of webhooks. Pi has no mute-rules line, and with its own settings file it says "Pi uses its own settings file; webhooks are set there."

## Icons

[Solar](https://icon-sets.iconify.design/solar/) by 480 Design,
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The SVG bodies in use are vendored
in `mockups/solar-icons.json`; nothing is fetched at runtime. Sidebar icons are Linear when
idle and Bold when selected. Credit line, shown in the app and in third-party notices:
"Icons: Solar by 480 Design, CC BY 4.0".

| Use | Icon |
| --- | --- |
| Sounds | `bell-linear` / `bell-bold` |
| Preferences | `settings-linear` / `settings-bold` |
| Sessions (M2) | `chat-round-line-linear` / `-bold` |
| Routing | `tuning-2-linear` / `tuning-2-bold` |
| Routing section tabs | `clock-circle-linear` (Timing), `filter-linear` (Filters), `plain-linear` (Channels) |
| About | `info-circle-linear` / `info-circle-bold` |
| task_complete | `check-circle-linear` |
| review_complete | `eye-linear` |
| question | `question-circle-linear` |
| permission_request | `shield-keyhole-linear` |
| plan_ready | `document-text-linear` |
| session_limit_reached | `hourglass-linear` |
| api_error | `danger-triangle-linear` |
| api_error_overloaded | `cloud-linear` |
| agent_error ("Agent error", Routing webhook events) | `danger-triangle-linear` |
| agent_stopping ("Agent stopped", Routing webhook events) | `check-circle-linear` |
| Play, row menu | `play-bold`, `menu-dots-bold` |
| Notices, states | `info-circle-linear`, `check-circle-bold`, `danger-triangle-linear` |
| Volume, check again, open settings | `volume-loud-linear`, `refresh-linear`, `square-top-down-linear` |
| Sidebar toggle, sound menu chevron | `panel-left-linear`, `alt-arrow-down-linear` |
