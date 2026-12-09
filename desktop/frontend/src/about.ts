import {Browser} from "@wailsio/runtime";
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import iconDark from "./assets/icon-dark.png";
import iconLight from "./assets/icon-light.png";
import {icon} from "./icons";
import {box, esc} from "./sounds";
import type {Ctx} from "./main";

// shortcut: kept equal to the Go build by version_test.go; bind it from Go if screens need more than this.
export const version = "0.1.0-alpha.7";
export const repo = "https://github.com/k97/agent-chime";
let failure = "";

const link = (url: string, text: string) => `<button class="linkbtn" data-url="${url}">${text}</button>`;
const line = (title: string, text: string, button = "") => `<div class="frow"><span><span class="name">${title}</span><span class="small subtle">${text}</span></span>${button}</div>`;
const open = (url: string, text: string) => `<button class="btn" data-url="${url}">${icon("square-top-down-linear")}${text}</button>`;

export function render(): string {
    return `<div class="head"><h1>About</h1></div>
      <div aria-live="polite">${failure ? box(failure, true) : ""}</div>
      <div class="group"><div class="frow app">
        <picture><source media="(prefers-color-scheme: dark)" srcset="${iconDark}"><img src="${iconLight}" alt="" width="64" height="64"></picture>
        <span><span class="name">Agent Chime</span><span class="small subtle">Version ${version} · Notification settings for coding agents</span></span>
        <button class="btn" data-act="update">${icon("refresh-linear")}Check for updates</button></div></div>
      <h2>Project</h2>
      <div class="group">
        ${line("Source code", "k97/agent-chime on GitHub, GPL-3.0-or-later", open(repo, "GitHub"))}
        ${line(`Built by ${link("https://www.rkarthik.co", "Karthik Rajendran")}`, "Happy Machines Company")}
      </div>
      <h2>Credits</h2>
      <div class="group">
        ${line("Engine", `Built on ${link("https://github.com/777genius/agent-notifications", "agent-notifications")} by 777genius. GPL-3.0-or-later.`)}
        ${line("Icons", `${link("https://icon-sets.iconify.design/solar/", "Solar")} by 480 Design, ${link("https://creativecommons.org/licenses/by/4.0/", "CC BY 4.0")}. ${link("https://github.com/box-icons/boxicons-core", "Boxicons")}, MIT. ${link("https://github.com/carbon-design-system/carbon", "Carbon")} by IBM, Apache-2.0.`)}
        ${line("Logos", `${link("https://github.com/lobehub/lobe-icons", "LobeHub icons")}, MIT. ${link("https://commons.wikimedia.org/wiki/File:Model_Context_Protocol_logo.svg", "MCP logo")}, MIT. Discord and Telegram logos from ${link("https://github.com/simple-icons/simple-icons", "Simple Icons")}, CC0 1.0. Names and logos are trademarks of their owners.`)}
        ${line("Sounds", `Chimes by Aarni Koskela, ${link("https://creativecommons.org/licenses/by/3.0/", "CC BY 3.0")}. Interface sounds by Kenney and Minimal sounds by Yuki Capital (UI SFX), CC0 1.0.`)}
      </div>`;
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    if (b.dataset.url) return void Browser.OpenURL(b.dataset.url);
    if (b.dataset.act !== "update") return;
    failure = "";
    ctx.render();
    // The updater shows its own window; only a refusal to start comes back here.
    void App.CheckForUpdates().catch((e: unknown) => { failure = esc(e instanceof Error ? e.message : String(e)); ctx.render(); });
}

export function change() {}
