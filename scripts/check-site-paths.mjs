#!/usr/bin/env node
// Checks site/ before it ships to GitHub Pages, where it is served under /agent-chime/:
// no root-relative paths (they 404 there), no missing local files, no private strings.
import { readFileSync, readdirSync, existsSync } from "node:fs";
import { join, dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const site = resolve(dirname(fileURLToPath(import.meta.url)), "..", "site");
const privateText = /rkarthik-zehn|dock-tile|\/Users\/karthik/;
const problems = [];
let checked = 0;

if (!existsSync(join(site, "index.html"))) problems.push("site/index.html is missing");

const files = existsSync(site) ? readdirSync(site).filter((f) => /\.(html|css)$/.test(f)) : [];
for (const file of files) {
  const text = readFileSync(join(site, file), "utf8");
  if (privateText.test(text)) problems.push(`${file}: contains a private string`);
  const refs = [
    ...[...text.matchAll(/\b(?:src|href)="([^"]*)"/g)].map((m) => m[1]),
    ...[...text.matchAll(/\bsrcset="([^"]*)"/g)].flatMap((m) => m[1].split(",").map((s) => s.trim().split(/\s+/)[0])),
    ...[...text.matchAll(/url\(\s*['"]?([^'")]+)['"]?\s*\)/g)].map((m) => m[1]),
  ];
  for (const ref of refs) {
    checked++;
    if (ref.startsWith("/")) problems.push(`${file}: root-relative path ${ref}`);
    else if (/^(https:|mailto:|#|data:)/.test(ref) || ref === "") continue;
    else if (/^[a-z]+:/i.test(ref)) problems.push(`${file}: non-https URL ${ref}`);
    else if (!existsSync(join(site, ref.split(/[?#]/)[0]))) problems.push(`${file}: missing file ${ref}`);
  }
}

if (problems.length) {
  for (const p of problems) console.error(p);
  process.exit(1);
}
console.log(`site paths ok (${checked} checked)`);
