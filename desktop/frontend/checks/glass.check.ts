// Run: node checks/glass.check.ts (Node 23.6+ strips the types). Outside tsconfig: no @types/node.
// The page is see-through only under html.glass; without the class the body stays opaque and the sidebar tinted.
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");
const html = read("../index.html");
const css = read("../src/style.css");

// 1. index.html sets the class in one place, and only from ?glass. Which builds add ?glass is glass_test.go's job.
assert.equal(html.match(/classList\.add\("glass"\)/g)?.length, 1, "index.html sets html.glass in one place");
assert.match(html, /new URLSearchParams\(location\.search\)\.has\("glass"\)\) document\.documentElement\.classList\.add\("glass"\)/);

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
// More contrast or forced colours: a solid sidebar, no material.
assert.match(css, /@media \(prefers-contrast: more\), \(forced-colors: active\) \{[^@]*html\.glass nav \{ background: linear-gradient\(var\(--hover\), var\(--hover\)\) var\(--bg\); \}/);
// 3. A notice's icon and close button sit centred on its text, one line or wrapped.
assert.match(css, /^\.notice \{[^}]*align-items: center;/m, "notices centre their icon and close button");
assert.doesNotMatch(css, /^\.notice > \.i \{[^}]*margin-top/m, "no nudge off the centre");
console.log("glass: ok");
