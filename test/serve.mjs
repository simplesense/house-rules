// local stand-in for Netlify: same logic, records kept in memory
import http from "node:http"; import fs from "node:fs"; import { handle } from "../core.mjs";
const m = new Map(), db = { get: async k => m.has(k) ? JSON.parse(m.get(k)) : null, set: async (k, v) => void m.set(k, JSON.stringify(v)), del: async k => void m.delete(k) };
const csp = fs.readFileSync(new URL("../netlify.toml", import.meta.url), "utf8").match(/Content-Security-Policy = "(.*)"/)[1], ty = { html: "text/html", js: "text/javascript", css: "text/css", json: "application/json", png: "image/png" };
http.createServer(async (q, s) => {
  if (q.url === "/api") { const c = []; for await (const x of q) c.push(x); const r = await handle(new Request("http://x/api", { method: q.method, headers: q.headers, body: q.method === "POST" ? Buffer.concat(c) : undefined }), db, "TEST-CODE-1234"); s.writeHead(r.status, Object.fromEntries(r.headers)); return s.end(await r.text()); }
  const f = new URL("../site" + (q.url === "/" ? "/index.html" : q.url), import.meta.url); if (!fs.existsSync(f)) { s.writeHead(404); return s.end(); }
  s.writeHead(200, { "content-type": ty[f.pathname.split(".").pop()], "content-security-policy": csp }); s.end(fs.readFileSync(f));
}).listen(8899);
