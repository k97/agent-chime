// The markup of the Sessions page rows. No bindings, so node can run checks/sessions.check.ts.
import {esc} from "./esc";

export type Row = {key: string; agent: string; name: string; branch: string; level: string; lastSeen: number};

/** The four levels, as stored and as shown. */
export const levels: [value: string, label: string][] = [["notify", "Notify"], ["sound_off", "Sound off"], ["quiet", "Quiet"], ["mute_all", "Mute all"]];

export function ago(then: number, now: number): string {
    const minutes = Math.floor((now - then) / 60_000);
    if (minutes < 1) return "now";
    if (minutes < 60) return `${minutes} min ago`;
    return minutes < 24 * 60 ? `${Math.floor(minutes / 60)} h ago` : `${Math.floor(minutes / (24 * 60))} d ago`;
}

export function title(row: Row): string {
    if (!row.name) return `Session ${row.key.slice(0, 6)}`;
    return row.branch ? `${row.name} · ${row.branch}` : row.name;
}

/** Everything from disk is escaped. data-seen lets the age be refreshed without redrawing the row. */
export function rowHTML(row: Row, now: number): string {
    const key = esc(row.key), name = esc(title(row));
    const choices = levels.map(([value, label]) =>
        `<label><input type="radio" name="level-${key}" value="${value}" ${value === row.level ? "checked" : ""}>${label}</label>`).join("");
    return `<li class="session" data-key="${key}"><strong>${esc(row.agent)}</strong><span class="name" translate="no">${name}</span>
      <span class="subtle small" data-seen="${Number(row.lastSeen)}">${ago(row.lastSeen, now)}</span>
      <fieldset class="seg"><legend>Level for ${name}</legend>${choices}</fieldset></li>`;
}
