/* All the server logic. Each record has one writer, so nothing is ever merged:
   auth, config, switches, day/<date>  <- the parent's dashboard
   device, usage/<date>                <- the laptop                                  */
import { randomBytes, scryptSync, timingSafeEqual, createHmac, createHash } from "node:crypto";

const sha = s => createHash("sha256").update(String(s)).digest("hex");
const same = (a, b) => { const x = Buffer.from(sha(a)), y = Buffer.from(sha(b)); return timingSafeEqual(x, y); };
const isDate = s => typeof s === "string" && /^\d{4}-\d{2}-\d{2}$/.test(s);
const str = (s, n) => typeof s === "string" ? s.replace(/[\x00-\x1f]/g, " ").trim().slice(0, n) : "";
const int = (v, a, b, d) => Number.isFinite(+v) && v !== null && v !== "" ? Math.max(a, Math.min(b, Math.round(+v))) : d;
const isId = s => typeof s === "string" && /^[a-z0-9]{1,24}$/.test(s);
const clock = (s, d) => typeof s === "string" && /^([01]\d|2[0-3]):[0-5]\d$/.test(s) ? s : d;
const newCode = () => { const A = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"; let o = ""; while (o.length < 8) { const b = randomBytes(1)[0]; if (b < 248) o += A[b % 31]; } return o; };
const okTz = z => { try { new Intl.DateTimeFormat("en-US", { timeZone: z }); return typeof z === "string" && z.length < 60; } catch { return false; } };

export const DEFAULTS = {
  tz: "America/New_York", child: null,
  bedtime: { on: false, school: { off: "21:00", on: "06:30" }, weekend: { off: "22:30", on: "07:30" } },
  internet: { on: false, school: { off: "20:30", on: "06:30" }, weekend: { off: "22:00", on: "07:30" } },
  apps: [
    { id: "roblox", name: "Roblox", match: ["robloxplayer*", "windows10universal.exe"], school: 60, weekend: 120, chores: true },
    { id: "fortnite", name: "Fortnite", match: ["fortniteclient*", "fortnitelauncher*"], school: 60, weekend: 120, chores: true }
  ],
  chores: [{ id: "homework", name: "Homework", days: [1, 2, 3, 4, 5] }, { id: "chores", name: "Chores", days: [0, 1, 2, 3, 4, 5, 6] }]
};
function cleanSched(s, d) {
  const part = k => {
    const off = clock(s?.[k]?.off, d[k].off), on = clock(s?.[k]?.on, d[k].on);
    return { off: off < "12:00" ? "12:00" : off, on: on > "12:00" ? "12:00" : on };   // off in the evening, back on in the morning
  };
  return { on: !!s?.on, school: part("school"), weekend: part("weekend") };
}
export function cleanConfig(c) {
  c = c && typeof c === "object" ? c : {};
  const seen = new Set(), uniq = o => isId(o?.id) && !seen.has(o.id) && seen.add(o.id);
  return {
    tz: okTz(c.tz) ? c.tz : DEFAULTS.tz,
    child: c.child && /^S-1-[\d-]{5,180}$/.test(c.child.sid) ? { sid: c.child.sid, name: str(c.child.name, 60) } : null,
    bedtime: cleanSched(c.bedtime, DEFAULTS.bedtime), internet: cleanSched(c.internet, DEFAULTS.internet),
    apps: (Array.isArray(c.apps) ? c.apps : []).filter(uniq).slice(0, 30).map(a => ({
      id: a.id, name: str(a.name, 40) || "Game",
      match: (Array.isArray(a.match) ? a.match : []).map(m => str(m, 80).toLowerCase()).filter(m => m.replace(/[*.]/g, "").length > 2 && !/[\\/]/.test(m)).slice(0, 10),
      school: int(a.school, -1, 1440, 60), weekend: int(a.weekend, -1, 1440, 120), chores: !!a.chores
    })),
    chores: (Array.isArray(c.chores) ? c.chores : []).filter(uniq).slice(0, 30).map(x => ({
      id: x.id, name: str(x.name, 60) || "Chore", days: [...new Set((Array.isArray(x.days) ? x.days : []).filter(d => Number.isInteger(d) && d >= 0 && d <= 6))].sort()
    }))
  };
}
const blankDay = date => ({ date, approved: {}, rejected: {}, extra: {}, answers: {}, unlocked: false, free: false, bedExtra: 0, netExtra: 0 });
function cleanDevice(b) {
  const nums = (o, max) => Object.fromEntries(Object.entries(o && typeof o === "object" ? o : {}).filter(([k]) => isId(k)).slice(0, 40).map(([k, v]) => [k, int(v, 0, max, 0)]));
  return {
    seen: Date.now(), host: str(b.host, 60), version: str(b.version, 20), date: b.date, user: str(b.user, 60), childActive: !!b.childActive, childAdmin: b.childAdmin === true, error: str(b.error, 300),
    accounts: (Array.isArray(b.accounts) ? b.accounts : []).slice(0, 20).map(a => ({ sid: str(a?.sid, 190), name: str(a?.name, 60), admin: a?.admin === true })),
    usage: nums(b.usage, 86400), claims: nums(b.claims, 4e12), playing: str(b.playing, 24), internetOff: !!b.internetOff,
    requests: (Array.isArray(b.requests) ? b.requests : []).filter(r => isId(r?.id) && isId(r?.app)).slice(-10).map(r => ({ id: r.id, app: r.app, min: int(r.min, 5, 120, 15), at: int(r.at, 0, 4e12, 0) })),
    running: (Array.isArray(b.running) ? b.running : []).slice(0, 300).map(s => str(s, 80)).filter(Boolean)
  };
}

export async function handle(req, db, setupCode) {
  const out = (status, body) => new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json", "cache-control": "no-store" } });
  if (req.method !== "POST") return out(405, { error: "POST only" });
  const raw = await req.text(); if (raw.length > 60000) return out(413, { error: "Too large" });
  let b; try { b = JSON.parse(raw); } catch { return out(400, { error: "Bad request" }); }
  if (!b || typeof b !== "object") return out(400, { error: "Bad request" });
  const auth = await db.get("auth"), now = Date.now();
  const token = (req.headers.get("authorization") || "").replace(/^Bearer /, "");

  // Guessing a passcode or a pairing code: ten wrong tries, then a 15 minute wait.
  const tries = async kind => { const t = await db.get("tries/" + kind); return t && t.until > now ? t : { n: 0, until: now + 9e5 }; };
  const miss = async (kind, t) => { await db.set("tries/" + kind, { n: t.n + 1, until: t.until }); };
  const session = a => { const exp = now + 90 * 864e5; return `p.${exp}.${createHmac("sha256", a.secret).update("p" + exp).digest("hex")}`; };

  if (b.action === "status") return out(200, { ready: !!auth });
  if (b.action === "setup") {
    const t = await tries("setup"); if (t.n >= 10) return out(429, { error: "Too many tries. Wait 15 minutes." });
    if (auth) return out(409, { error: "This is already set up. Sign in instead." });
    if (!setupCode || !same(str(b.code, 40).toUpperCase().replace(/[^A-Z0-9]/g, ""), setupCode.replace(/[^A-Z0-9]/g, ""))) { await miss("setup", t); return out(403, { error: "That setup code is not right." }); }
    if (typeof b.passcode !== "string" || b.passcode.length < 8 || b.passcode.length > 200) return out(400, { error: "Use at least 8 characters." });
    const salt = randomBytes(16).toString("hex"), a = { salt, hash: scryptSync(b.passcode, salt, 32).toString("hex"), secret: randomBytes(32).toString("hex"), device: "" };
    await db.set("auth", a); await db.set("config", cleanConfig({ ...DEFAULTS, tz: b.tz }));
    return out(200, { token: session(a) });
  }
  if (!auth) return out(409, { error: "Not set up yet." });
  if (b.action === "reset") {   // forgotten passcode: the setup code sets a new one and signs every browser out
    const t = await tries("setup"); if (t.n >= 10) return out(429, { error: "Too many tries. Wait 15 minutes." });
    if (!setupCode || !same(str(b.code, 40).toUpperCase().replace(/[^A-Z0-9]/g, ""), setupCode.replace(/[^A-Z0-9]/g, ""))) { await miss("setup", t); return out(403, { error: "That setup code is not right." }); }
    if (typeof b.passcode !== "string" || b.passcode.length < 8 || b.passcode.length > 200) return out(400, { error: "Use at least 8 characters." });
    const salt = randomBytes(16).toString("hex"), a = { ...auth, salt, hash: scryptSync(b.passcode, salt, 32).toString("hex"), secret: randomBytes(32).toString("hex") };
    await db.set("auth", a); return out(200, { token: session(a) });
  }
  if (b.action === "login") {
    const t = await tries("login"); if (t.n >= 10) return out(429, { error: "Too many tries. Wait 15 minutes." });
    if (!same(scryptSync(str(b.passcode, 200) === b.passcode ? b.passcode : String(b.passcode).slice(0, 200), auth.salt, 32).toString("hex"), auth.hash)) { await miss("login", t); return out(403, { error: "That passcode is not right." }); }
    return out(200, { token: session(auth) });
  }
  if (b.action === "pair") {
    const t = await tries("pair"); if (t.n >= 10) return out(429, { error: "Too many tries. Wait 15 minutes." });
    const p = await db.get("pair"), code = str(b.code, 40).toUpperCase().replace(/[^A-Z0-9]/g, "");
    if (!p || p.until < now || !same(code, p.code)) { await miss("pair", t); return out(403, { error: "That code is wrong or has expired." }); }
    const tok = "d." + randomBytes(32).toString("hex");
    await db.del("pair"); await db.set("auth", { ...auth, device: sha(tok) });
    return out(200, { token: tok });
  }

  if (token.startsWith("d.")) {
    if (!auth.device || !same(sha(token), auth.device)) return out(401, { error: "This laptop is not paired." });
    if (b.action !== "sync" || !isDate(b.date)) return out(400, { error: "Bad request" });
    const d = cleanDevice(b); await db.set("device", d); await db.set("usage/" + d.date, d.usage);
    return out(200, { now, config: await db.get("config"), day: await db.get("day/" + d.date) || blankDay(d.date), switches: await db.get("switches") || {} });
  }

  const [k, exp, mac] = token.split(".");
  if (k !== "p" || !(+exp > now) || !same(mac || "", createHmac("sha256", auth.secret).update("p" + exp).digest("hex"))) return out(401, { error: "Please sign in." });
  if (b.action === "config") { const c = cleanConfig(b.config); await db.set("config", c); return out(200, { config: c }); }
  if (b.action === "paircode") { const code = newCode(); await db.set("pair", { code, until: now + 9e5 }); return out(200, { code }); }
  if (b.action === "switches") {
    const s = await db.get("switches") || {};
    if (typeof b.internetOff === "boolean") s.internetOff = b.internetOff;
    if (typeof b.gamesOff === "boolean") s.gamesOff = b.gamesOff;
    if (b.shutdown === true) s.cmd = { id: now, type: "shutdown", until: now + 180000 };   // a stale command must never fire later
    await db.set("switches", s); return out(200, { switches: s });
  }
  if (!isDate(b.date)) return out(400, { error: "Bad request" });
  if (b.action === "get") {
    const week = []; for (let i = 6; i >= 0; i--) { const d = new Date(Date.parse(b.date) - i * 864e5).toISOString().slice(0, 10); week.push(d); }
    const [config, device, day, switches, ...use] = await Promise.all([db.get("config"), db.get("device"), db.get("day/" + b.date), db.get("switches"), ...week.map(d => db.get("usage/" + d))]);
    return out(200, { now, config, device, paired: !!auth.device, day: day || blankDay(b.date), switches: switches || {}, week: week.map((d, i) => ({ date: d, usage: use[i] || {} })) });
  }
  if (b.action === "day") {
    const d = await db.get("day/" + b.date) || blankDay(b.date);
    if (isId(b.approve)) { d.approved[b.approve] = true; delete d.rejected[b.approve]; }
    if (isId(b.reject)) { delete d.approved[b.reject]; d.rejected[b.reject] = now; }
    if (isId(b.app) && b.min !== undefined) d.extra[b.app] = int((d.extra[b.app] || 0) + int(b.min, -240, 240, 0), -1440, 1440, 0);
    if (isId(b.answer)) d.answers[b.answer] = b.yes === true;
    for (const f of ["unlocked", "free"]) if (typeof b[f] === "boolean") d[f] = b[f];
    for (const f of ["bedExtra", "netExtra"]) if (b[f] !== undefined) d[f] = int(b[f], 0, 720, 0);
    await db.set("day/" + b.date, d); return out(200, { day: d });
  }
  return out(400, { error: "Bad request" });
}
