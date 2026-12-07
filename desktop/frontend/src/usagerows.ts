// The first-run notice and the Preferences switch for usage counts (usage.go).
// No imports, so node can run checks/usage.check.ts.

export type UsageState = {Available: boolean; On: boolean; Noticed: boolean};

const what = "the app version, your operating system and a random ID";
const never = "Never file paths, folder or project names, titles, agent output or anything about you.";

/** Shown above every screen until answered; a build that sends nothing shows none. */
export function usageNotice(u: UsageState | null): string {
    if (!u?.Available || u.Noticed) return "";
    return `<div class="banner usage-notice" role="region" aria-label="Usage counts">
        <span><strong>Usage counts are on.</strong> Each time Agent Chime starts, it sends Google Analytics ${what}, to count how many people use each version. ${never} Nothing has been sent yet. You can change this later in Preferences.</span>
        <span class="actions"><button class="btn" data-act="usage-off">Turn off</button><button class="btn cta" data-act="usage-on">OK</button></span></div>`;
}

/** The Preferences row; disabled in a build that sends nothing. */
export function usageRow(u: UsageState | null): string {
    const text = !u ? "Checking…" : u.Available ? `Once per start: ${what}, to Google Analytics. ${never} Off also deletes the ID.`
        : "This build sends no usage counts. Only published releases do.";
    return `<div class="frow"><span><label class="name" for="usage">Send usage counts</label><span class="small subtle">${text}</span></span>
      <input type="checkbox" switch class="toggle" id="usage" data-act="usage" ${u?.Available && u.On ? "checked" : ""} ${u?.Available ? "" : "disabled"}></div>`;
}

/** Every screen but the first-launch picker shows the notice above it, so the picker's Done or Not now always leads to it. */
export const withUsageNotice = (u: UsageState | null, screen: string) => usageNotice(u) + screen;
