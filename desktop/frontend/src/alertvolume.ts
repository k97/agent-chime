// The warning that macOS alert volume is 0: notification sounds play at it, so every banner is silent.
// Sounds and the picker's test result both show it. Closed, it stays hidden until the next app update.
import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";
import {version} from "./about";
import {box} from "./cues";
import type {Ctx} from "./main";

export const soundAct = "pk-sound"; // pk-: Preferences passes only picker actions on to the picker
export const closeKey = "alert-volume-closed"; // holds the app version it was closed on
const text = `Your Mac's alert volume is 0, so notification sounds are silent. <button class="linkbtn" data-act="${soundAct}">Open Sound Settings</button>`;

/** Whether alert volume is 0; a failed read is unknown, which shows nothing. */
export const readSilent = () => App.AlertVolumeSilent().catch(() => false);

/** The warning, or "" while it is closed on this version. */
export const silentNotice = (ctx: Ctx) => ctx.remember(closeKey) === version ? "" : box(text, false, closeKey);

/** The warning's close button: remembers this version, and puts focus on `next`, since the button goes away. */
export function closeWarning(ctx: Ctx, b: HTMLButtonElement, next: string): boolean {
    if (b.dataset.act !== "close-note" || b.dataset.note !== closeKey) return false;
    ctx.remember(closeKey, version);
    ctx.focus = next;
    ctx.render();
    return true;
}
