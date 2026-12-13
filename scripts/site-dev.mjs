#!/usr/bin/env node
// Dev server for the GitHub Pages site: serves site/ at /agent-chime/ (the Pages subpath)
// and adds the Agentation toolbar to every page it serves. Agentation is PolyForm Shield,
// so it never goes into site/: only this server injects it, loaded from esm.sh.
// Usage: node scripts/site-dev.mjs [port]   (port 0 or none picks a free one)
import http from "node:http";
import fs from "node:fs";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "../site");
const base = "/agent-chime/";
const types = {".html": "text/html; charset=utf-8", ".css": "text/css", ".webp": "image/webp", ".png": "image/png", ".svg": "image/svg+xml", ".js": "text/javascript"};
const agentation = `<script type="module">
import {createElement} from "https://esm.sh/react@19.3.1";
import {createRoot} from "https://esm.sh/react-dom@19.3.1/client";
import {Agentation} from "https://esm.sh/agentation@3.1.2?deps=react@19.3.1,react-dom@19.3.1";
createRoot(document.body.appendChild(document.createElement("div"))).render(createElement(Agentation));
</script>`;

const server = http.createServer((req, res) => {
  const url = decodeURIComponent(new URL(req.url, "http://x").pathname);
  if (url === "/" || url === base.slice(0, -1)) { res.writeHead(302, {Location: base}); return res.end(); }
  if (!url.startsWith(base)) { res.writeHead(404); return res.end("not found"); }
  let file = path.join(root, url.slice(base.length));
  if (!file.startsWith(root)) { res.writeHead(403); return res.end(); }
  if (fs.existsSync(file) && fs.statSync(file).isDirectory()) file = path.join(file, "index.html");
  if (!fs.existsSync(file)) { res.writeHead(404); return res.end("not found"); }
  const ext = path.extname(file);
  let body = fs.readFileSync(file);
  if (ext === ".html") body = body.toString().replace("</body>", `${agentation}\n</body>`);
  res.writeHead(200, {"Content-Type": types[ext] ?? "application/octet-stream", "Cache-Control": "no-store"});
  res.end(body);
});
server.listen(Number(process.argv[2] ?? 0), "127.0.0.1", () => console.log(`http://localhost:${server.address().port}${base}`));
