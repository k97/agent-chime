// The Preferences switch for usage counts (usage.go).
// No imports, so node can run checks/usage.check.ts.

export type UsageState = {Available: boolean; On: boolean};

const what = "the app version, your operating system and a random ID";
const never = "Never file paths, folder or project names, titles, agent output or anything about you.";

/** The Preferences row; disabled in a build that sends nothing. */
export function usageRow(u: UsageState | null): string {
    const text = !u ? "Checking…" : u.Available ? `Once per start: ${what}, to Google Analytics. ${never} Off also deletes the ID.`
        : "This build sends no usage counts. Only published releases do.";
    return `<div class="frow"><span><label class="name" for="usage">Send usage counts</label><span class="small subtle">${text}</span></span>
      <input type="checkbox" switch class="toggle" id="usage" data-act="usage" ${u?.Available && u.On ? "checked" : ""} ${u?.Available ? "" : "disabled"}></div>`;
}
