// Run: node checks/glass.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
// The page is see-through only under html.glass, and the class only appears where a system material is behind the
// web view: macOS built with -tags private_mac_apis, and Windows 11 with Mica. Everywhere else the body stays opaque.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");
const html = read("../index.html");
const css = read("../src/style.css");
const go = read("../../main.go");

// 1. The class comes only from main.go's ?glass, which only withGlass adds, only when hasGlass().
assert.equal(html.match(/classList\.add\("glass"\)/g)?.length, 1, "index.html sets html.glass in one place");
assert.match(html, /new URLSearchParams\(location\.search\)\.has\("glass"\)\) document\.documentElement\.classList\.add\("glass"\)/);
assert.equal(go.match(/"\?glass"/g)?.length, 1, "main.go adds ?glass in one place");
assert.match(go, /func withGlass\([^)]*\) \{\n\to\.URL \+= "\?glass"/);
assert.match(go, /if hasGlass\(\) \{\n\t\twithGlass\(&options\)\n\t\}/);
// hasGlass is true only on macOS with the private tag and on Windows (where it asks for Mica support).
const constraint = (f: string) => read(`../../${f}`).match(/^\/\/go:build (.*)$/m)?.[1];
assert.equal(constraint("glass_darwin.go"), "darwin && private_mac_apis");
assert.match(read("../../glass_darwin.go"), /func hasGlass\(\) bool \{ return true \}/);
assert.match(read("../../glass_windows.go"), /func hasGlass\(\) bool \{ return w32\.SupportsBackdropTypes\(\) \}/);
assert.equal(constraint("glass_other.go"), "!windows && !(darwin && private_mac_apis)");
assert.match(read("../../glass_other.go"), /func hasGlass\(\) bool \{ return false \}/);

// 2. Without the class: an opaque body and a tinted sidebar. Only html.glass rules may clear a background.
assert.match(css, /^body \{[^}]*background: var\(--bg\);/m);
assert.match(css, /^nav \{[^}]*background: var\(--hover\);/m);
assert.match(css, /^main \{[^}]*background: var\(--bg\);[^}]*border-top: var\(--bar\) solid var\(--bg\);/m);
assert.doesNotMatch(css, /^main \{[^}]*margin-top/m, "a margin would show the clear body above main");
const rules = css.replace(/\/\*[\s\S]*?\*\//g, "");
for (const [, selector] of rules.matchAll(/(?:^|[{}])\s*([^{}]+)\{[^}]*background(?:-color)?:\s*(?:none|transparent)/g)) {
    const s = selector.trim();
    if (/(^|\s)(html|body|nav|main)$/.test(s)) assert.match(s, /^html\.glass /, `"${s}" clears a page surface outside html.glass`);
}
assert.doesNotMatch(css, /^\s*(html|:root)\s*\{[^}]*background/m, "html must stay clear for body to decide");
// Heavier labels over glass must not out-rank the selected item's weight.
for (const [, selector] of rules.matchAll(/(?:^|[{}])\s*(html\.glass nav button[^{}]*)\{[^}]*font-weight/g)) {
    assert.match(selector, /:not\(\[aria-current="page"\]\)/, `"${selector.trim()}" would override the selected item's weight`);
}
assert.match(rules, /^nav button\[aria-current="page"\] \{[^}]*font-weight: 600/m);
// More contrast or forced colours: a solid sidebar, no material.
assert.match(css, /@media \(prefers-contrast: more\), \(forced-colors: active\) \{[^@]*html\.glass nav \{ background: linear-gradient\(var\(--hover\), var\(--hover\)\) var\(--bg\); \}/);
console.log("glass: ok");
