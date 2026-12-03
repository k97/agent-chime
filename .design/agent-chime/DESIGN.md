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
| Window | The operating system's title bar; no custom chrome |
| On/off | `<input type="checkbox" switch>`. A real switch on macOS; WebView2 shows a checkbox |
| Sound menu | `<select>` with `<optgroup>`; appearance left to the system |
| Volume | `<input type="range">` with `accent-color` |
| Agent tabs, quiet levels | Radio group styled as a segmented control (the web view has no native one) |
| Choose file… | Native open dialog through Wails |
| Title and Send test | Row that expands under the event; a native menu cannot hold a text field |
| Buttons | `<button>` |

## Overrides

On an agent tab an overridden control carries "Only <agent> · Use default" beneath its label.
The mockup shows this on an event row; volume and the master switches use the same line.

## Icons

[Solar](https://icon-sets.iconify.design/solar/) by 480 Design,
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The SVG bodies in use are vendored
in `mockups/solar-icons.json`; nothing is fetched at runtime. Sidebar icons are Linear when
idle and Bold when selected. Credit line, shown in the app and in third-party notices:
"Icons: Solar by 480 Design, CC BY 4.0".

| Use | Icon |
| --- | --- |
| Sounds | `bell-linear` / `bell-bold` |
| Setup | `settings-linear` / `settings-bold` |
| Sessions (M2) | `chat-round-line-linear` / `-bold` |
| task_complete | `check-circle-linear` |
| review_complete | `eye-linear` |
| question | `question-circle-linear` |
| permission_request | `shield-keyhole-linear` |
| plan_ready | `document-text-linear` |
| session_limit_reached | `hourglass-linear` |
| api_error | `danger-triangle-linear` |
| api_error_overloaded | `cloud-linear` |
| Play, row menu | `play-bold`, `menu-dots-bold` |
| Notices, states | `info-circle-linear`, `check-circle-bold`, `danger-triangle-linear` |
| Volume, check again, open settings | `volume-loud-linear`, `refresh-linear`, `square-top-down-linear` |
