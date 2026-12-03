import {State, type Install} from "../bindings/github.com/777genius/agent-notifications/desktop/engine/models";
import {icon} from "./icons";
import type {Ctx} from "./main";

const names: Record<string, string> = {claude: "Claude Code", codex: "Codex"};
const states: Record<string, [build: string, text: string, label: string, ok: boolean]> = {
    [State.Ready]: ["Agent Chime build", "Play and Send test work.", "Ready", true],
    [State.NoHelper]: ["Agent Chime build", "Sounds can be edited and played. Send test needs the notification helper, which isn't installed yet.", "Limited", false],
    [State.Original]: ["Older engine", "This engine predates Send test. Sounds can be edited and played. Send test needs the Agent Chime build.", "Limited", false],
    [State.Absent]: ["Not installed", "Sounds can be edited. Play and Send test need the engine.", "Not found", false],
};

/** Whether Setup shows the install as Ready; the sidebar counts with it too. */
export const ready = (i: Install) => (states[i.State] ?? states[State.Absent])[3];

function agent(i: Install) {
    const [build, text, label, ok] = states[i.State] ?? states[State.Absent];
    return `<div class="agent"><strong>${names[i.Agent] ?? i.Agent}</strong><span>${build}<br><span class="subtle">${text}</span></span>
      <span class="state ${ok ? "ok" : "limited"}">${icon(ok ? "check-circle-bold" : "danger-triangle-linear")}${label}</span></div>`;
}

export function render(ctx: Ctx): string {
    return `<div class="head"><h1>Setup</h1><button class="btn cta" data-act="check" ${ctx.checking ? "disabled" : ""}>${icon("refresh-linear")}${ctx.checking ? "Checking…" : "Check again"}</button></div>
      <div class="table" aria-busy="${ctx.checking}">${ctx.installs ? ctx.installs.map(agent).join("") : `<p class="subtle" role="status">Looking for installed engines…</p>`}</div>
      <p class="small subtle" style="margin-top:16px">Pi, Qoder, OpenCode, Gemini CLI and Cursor CLI are planned for a later release.</p>
      <p class="small subtle" style="margin-top:8px">Icons: Solar by 480 Design, CC BY 4.0</p>`;
}

export function click(ctx: Ctx, b: HTMLButtonElement) {
    if (b.dataset.act === "check") ctx.check();
}

export function change() {}
