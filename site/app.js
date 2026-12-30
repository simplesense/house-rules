"use strict";
const app = document.getElementById("app"), DAYS = ["S", "M", "T", "W", "T", "F", "S"], DAYN = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
let token = localStorage.getItem("hr"), S = null, view = "home", draft = null, code = "", queue = Promise.resolve();
const h = (t, a, ...k) => { const e = document.createElement(t); for (const [n, v] of Object.entries(a || {})) { if (n === "on") e.onclick = v; else if (n in e && n !== "list") e[n] = v; else e.setAttribute(n, v); } e.append(...k.flat().filter(x => x !== null && x !== false && x !== undefined)); return e; };
const btn = (x, on, c) => h("button", { type: "button", className: c || "", on }, x);
let tt; const toast = m => { const t = document.getElementById("toast"); t.textContent = m; t.className = "on"; clearTimeout(tt); tt = setTimeout(() => t.className = "", 3500); };
const span = s => { const m = Math.round(s / 60); return m >= 60 ? Math.floor(m / 60) + " hr" + (m % 60 ? " " + m % 60 + " min" : "") : m + " min"; };
const today = tz => new Intl.DateTimeFormat("en-CA", { timeZone: tz, year: "numeric", month: "2-digit", day: "2-digit" }).format(new Date());
const tz = () => S?.config?.tz || Intl.DateTimeFormat().resolvedOptions().timeZone, wd = d => new Date(d + "T12:00:00Z").getUTCDay();
const clone = x => JSON.parse(JSON.stringify(x)), id = () => Math.random().toString(36).slice(2, 10) + "x";

async function api(action, body) {
  let r; try { r = await fetch("/api", { method: "POST", headers: { "content-type": "application/json", ...(token ? { authorization: "Bearer " + token } : {}) }, body: JSON.stringify({ action, ...body }) }); } catch { throw Error("No connection. Try again."); }
  const j = await r.json().catch(() => ({}));
  if (r.status === 401) { token = null; localStorage.removeItem("hr"); sign("login"); throw Error("Please sign in."); }
  if (!r.ok) throw Error(j.error || "Something went wrong."); return j;
}
async function load(quiet) {
  try { let d = today(tz()), s = await api("get", { date: d }); const d2 = today(s.config.tz); if (d2 !== d) s = await api("get", { date: d2 }); S = s; if (view === "home") home(); else if (view === "pair") pairView(); }
  catch (e) { if (!quiet) toast(e.message); }
}
// one at a time, so two quick taps cannot overwrite each other
const send = (a, b, msg) => queue = queue.then(async () => { try { const r = await api(a, a === "day" ? { date: today(tz()), ...b } : b); Object.assign(S, r); home(); if (msg) toast(msg); } catch (e) { toast(e.message); } });

function sign(mode) {
  view = "sign"; const p = h("input", { type: "password", autocomplete: mode === "login" ? "current-password" : "new-password", required: true }), c = h("input", { type: "text", autocapitalize: "characters", autocomplete: "off", required: true });
  const f = h("form", { className: "card" }, mode !== "login" && h("label", {}, "Setup code", c), h("label", {}, mode === "login" ? "Passcode" : "Choose a passcode (8 characters or more)", p), h("button", { className: "go", type: "submit" }, mode === "login" ? "Sign in" : "Save passcode"));
  f.onsubmit = async e => { e.preventDefault(); try { const r = await api(mode, { passcode: p.value, code: c.value, tz: tz() }); token = r.token; localStorage.setItem("hr", token); view = "home"; load(); } catch (x) { toast(x.message); } };
  app.replaceChildren(h("h1", {}, "House Rules"), h("p", { className: "mut" }, mode === "setup" ? "First time here. Keep the passcode to yourself." : mode === "reset" ? "Use your setup code to set a new passcode." : "Parent sign-in"), f, mode === "login" ? btn("Forgot passcode", () => sign("reset")) : mode === "reset" ? btn("Back", () => sign("login")) : "");
}

function home() {
  view = "home"; const { config: c, device: d, day, switches: sw } = S, date = day.date, w = wd(date), weekend = w === 0 || w === 6, fresh = d && d.date === date, ago = d ? S.now - d.seen : 0, on = d && ago < 120000;
  const use = fresh ? d.usage : {}, claims = fresh ? d.claims : {}, name = c.apps.reduce((o, a) => (o[a.id] = a.name, o), {});
  const list = c.chores.filter(x => x.days.includes(w)).map(x => ({ ...x, st: day.approved[x.id] ? "done" : (claims[x.id] || 0) > (day.rejected[x.id] || 0) ? "wait" : "todo" }));
  const asks = (fresh ? d.requests : []).filter(r => !(r.id in day.answers)), waiting = list.filter(x => x.st === "wait"), done = list.every(x => x.st === "done");
  const when = ms => ms < 36e5 ? Math.max(1, Math.round(ms / 6e4)) + " min ago" : ms < 1728e5 ? Math.round(ms / 36e5) + " hr ago" : Math.round(ms / 864e5) + " days ago";
  const status = !S.paired ? "Laptop not connected yet" : !d ? "Waiting for the laptop" : on ? (d.playing && name[d.playing] ? "Playing " + name[d.playing] + " now" : d.childActive ? "Laptop on, in use" : "Laptop on") : "Laptop off or offline. Last seen " + when(ago);
  const more = (label, f, base) => day[f] ? h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, label), h("span", { className: "mut" }, "+" + day[f] + " min tonight")), btn("+30 min", () => send("day", { [f]: day[f] + 30 })), btn("Undo", () => send("day", { [f]: 0 }))) : h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, label), h("span", { className: "mut" }, base)), btn("+30 min", () => send("day", { [f]: 30 }, "30 more minutes tonight")));
  const eve = s => { const t = (w === 5 || w === 6 ? s.weekend : s.school).off; return t; }, tog = (label, sub, v, fn) => h("label", { className: "ck row" }, h("input", { type: "checkbox", checked: v, onchange: e => fn(e.target.checked) }), h("span", { className: "g" }, h("b", {}, label), h("span", { className: "mut" }, sub)));
  app.replaceChildren(...[
    h("div", { className: "top" }, h("h1", {}, c.child?.name || "House Rules"), btn("Settings", () => { draft = clone(c); settings(); })), h("p", { className: "mut", id: "status" }, status),
    !S.paired && h("div", { className: "card warn" }, h("p", {}, "Next step: install House Rules on her laptop and connect it."), btn("Get a pairing code", () => pair(), "go")),
    S.paired && d && !c.child && h("div", { className: "card warn" }, h("p", {}, "Which Windows account is hers? Nothing is limited until you choose."), ...d.accounts.map(a => h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, a.name), a.admin && h("span", { className: "mut" }, "Administrator")), btn("This one", () => send("config", { config: { ...c, child: { sid: a.sid, name: a.name } } }, "Saved"), "go")))),
    c.child && d?.childAdmin && h("div", { className: "card err" }, h("b", {}, "Her account is an administrator"), h("p", {}, "She can turn House Rules off. On the laptop, use Windows Settings, Accounts, Other users to change her to a standard user.")),
    d?.error && h("div", { className: "card err" }, h("b", {}, "The laptop reported a problem"), h("p", {}, d.error)),
    (asks.length || waiting.length) && h("h2", {}, "Needs your OK"), (asks.length || waiting.length) && h("div", { className: "card" },
      ...waiting.map(x => h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, x.name), h("span", { className: "mut" }, "She says it's done")), btn("Not yet", () => send("day", { reject: x.id })), btn("Approve", () => send("day", { approve: x.id }), "go"))),
      ...asks.map(r => h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, r.min + " more min of " + (name[r.app] || r.app))), btn("No", () => send("day", { answer: r.id, yes: false })), btn("Give " + r.min + " min", () => send("day", { answer: r.id, yes: true, app: r.app, min: r.min }), "go")))),
    h("h2", {}, "Games"), h("div", { className: "card" }, c.apps.length ? c.apps.map(a => {
      const lim = weekend ? a.weekend : a.school, tot = lim < 0 || day.free ? -1 : Math.max(0, lim + (day.extra[a.id] || 0)), u = use[a.id] || 0;
      const st = sw.gamesOff ? "Paused" : day.free ? "Free day" : a.chores && !done && !day.unlocked ? "Locked until the list is approved" : tot >= 0 && u >= tot * 60 ? "Out of time" : "Unlocked";
      return h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, a.name), h("span", { className: "mut num" }, st + ". " + span(u) + (tot < 0 ? " played" : " of " + span(tot * 60))), tot > 0 && h("progress", { max: tot * 60, value: Math.min(u, tot * 60), "aria-label": a.name + " time used" })), tot >= 0 && btn("−15", () => send("day", { app: a.id, min: -15 })), tot >= 0 && btn("+15", () => send("day", { app: a.id, min: 15 })));
    }) : h("p", { className: "mut" }, "No games added yet.")),
    h("h2", {}, "Today's list"), h("div", { className: "card" }, list.length ? list.map(x => h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, x.name)), x.st === "done" ? h("span", { className: "pill ok" }, "Approved") : h("span", { className: "pill" + (x.st === "wait" ? " w" : "") }, x.st === "wait" ? "Waiting" : "Not done"), x.st === "done" ? btn("Undo", () => send("day", { reject: x.id })) : x.st === "todo" && btn("Approve", () => send("day", { approve: x.id })))) : h("p", { className: "mut" }, "Nothing on the list today.")),
    h("h2", {}, "Right now"), h("div", { className: "card" },
      tog("Internet off", "Her account only", !!sw.internetOff, v => send("switches", { internetOff: v }, v ? "Internet going off" : "Internet going back on")),
      tog("Pause all games", "Stays on until you turn it off", !!sw.gamesOff, v => send("switches", { gamesOff: v })),
      tog("Unlock games without the list", "Today only", day.unlocked, v => send("day", { unlocked: v })), tog("Free day", "No list and no game limits today", day.free, v => send("day", { free: v })),
      h("div", { className: "row" }, h("div", { className: "g" }, h("b", {}, "Turn off laptop"), h("span", { className: "mut" }, "She gets a one-minute warning")), btn("Turn off", () => { if (confirm("Turn off the laptop now?")) send("switches", { shutdown: true }, on ? "Turning off in about a minute" : "Sent. The laptop is offline, so it may already be off."); }, "bad"))),
    (c.internet.on || c.bedtime.on) && h("h2", {}, "Tonight"), (c.internet.on || c.bedtime.on) && h("div", { className: "card" }, c.internet.on && more("Internet off", "netExtra", "At " + t12(eve(c.internet))), c.bedtime.on && more("Laptop off", "bedExtra", "At " + t12(eve(c.bedtime)))),
    c.apps.length && h("h2", {}, "Last 7 days"), c.apps.length && h("div", { className: "card sc" }, h("table", {}, h("thead", {}, h("tr", {}, h("th", {}, "Day"), ...c.apps.map(a => h("th", {}, a.name)))), h("tbody", {}, ...S.week.slice().reverse().map(x => h("tr", {}, h("td", {}, x.date === date ? "Today" : DAYN[wd(x.date)]), ...c.apps.map(a => h("td", {}, x.usage[a.id] ? span(x.usage[a.id]) : "0 min")))))))
  ].filter(Boolean));
}
const t12 = t => { const [a, b] = t.split(":").map(Number); return (a % 12 || 12) + ":" + String(b).padStart(2, "0") + (a < 12 ? " AM" : " PM"); };

async function pair() { try { code = (await api("paircode")).code; view = "pair"; S.wasPaired = S.device?.seen; pairView(); } catch (e) { toast(e.message); } }
function pairView() {
  app.replaceChildren(h("div", { className: "top" }, h("h1", {}, "Connect the laptop"), btn("Done", () => { home(); load(); })), h("div", { className: "card" }, h("p", {}, "Type this code into the House Rules installer. It works once, for 15 minutes."), h("div", { className: "code", id: "code" }, code.slice(0, 4) + " " + code.slice(4))),
    S.paired && S.device && S.now - S.device.seen < 60000 ? h("div", { className: "card" }, h("span", { className: "pill ok" }, "Connected"), " " + S.device.host) : h("p", { className: "mut" }, "Waiting for the laptop."));
}

function settings() {
  view = "settings"; const d = draft, dev = S.device;
  const sched = (k, title, note) => { const s = d[k], t = (part, f, label) => h("label", {}, label, h("input", { type: "time", value: s[part][f], onchange: e => s[part][f] = e.target.value }));
    return h("div", { className: "card" }, h("label", { className: "ck" }, h("input", { type: "checkbox", checked: s.on, onchange: e => { s.on = e.target.checked; settings(); } }), h("b", {}, title)), h("p", { className: "mut" }, note), s.on && h("div", { className: "two" }, t("school", "off", "School nights, off"), t("school", "on", "Back on"), t("weekend", "off", "Friday and Saturday, off"), t("weekend", "on", "Back on"))); };
  const lim = (a, f, label) => h("label", {}, label, h("select", { onchange: e => a[f] = +e.target.value }, ...[...new Set([0, 15, 30, 45, 60, 75, 90, 120, 150, 180, 240, -1, a[f]])].map(m => h("option", { value: m, selected: m === a[f] }, m < 0 ? "No limit" : m === 0 ? "Not allowed" : span(m * 60)))));
  const run = (dev?.running || []).filter(x => !d.apps.some(a => a.match.includes(x)));
  app.replaceChildren(...[
    h("div", { className: "top" }, h("h1", {}, "Settings")),
    h("h2", {}, "Bedtimes"), sched("internet", "Turn the internet off", "Only her Windows account is blocked."), sched("bedtime", "Turn the laptop off", "She gets warnings at 10 minutes, 2 minutes and 1 minute."),
    h("h2", {}, "Games and apps"), ...d.apps.map((a, i) => h("div", { className: "card" }, h("label", {}, "Name", h("input", { type: "text", value: a.name, maxLength: 40, oninput: e => a.name = e.target.value })), h("div", { className: "two" }, lim(a, "school", "Monday to Friday"), lim(a, "weekend", "Weekend")),
      h("label", { className: "ck" }, h("input", { type: "checkbox", checked: a.chores, onchange: e => a.chores = e.target.checked }), "Locked until the list is approved"), h("p", { className: "mut" }, "Program: " + a.match.join(", ")), btn("Remove", () => { d.apps.splice(i, 1); settings(); }, "bad"))),
    h("div", { className: "card" }, h("label", {}, "Add a program she has run", h("select", { id: "add", onchange: e => { const x = e.target.value; if (x) { d.apps.push({ id: id(), name: x.replace(/\.exe$/, ""), match: [x], school: 60, weekend: 120, chores: true }); settings(); } } }, h("option", { value: "" }, run.length ? "Choose" : "Nothing seen yet"), ...run.map(x => h("option", { value: x }, x))))),
    h("h2", {}, "Chores and homework"), ...d.chores.map((x, i) => h("div", { className: "card" }, h("label", {}, "Name", h("input", { type: "text", value: x.name, maxLength: 60, oninput: e => x.name = e.target.value })), h("div", { className: "days" }, ...DAYS.map((l, n) => { const b = btn(l, () => { x.days = x.days.includes(n) ? x.days.filter(y => y !== n) : [...x.days, n]; b.setAttribute("aria-pressed", x.days.includes(n)); }); b.setAttribute("aria-label", DAYN[n]); b.setAttribute("aria-pressed", x.days.includes(n)); return b; })), h("p", {}), btn("Remove", () => { d.chores.splice(i, 1); settings(); }, "bad"))),
    btn("Add to the list", () => { d.chores.push({ id: id(), name: "", days: [0, 1, 2, 3, 4, 5, 6] }); settings(); }),
    h("h2", {}, "Laptop"), h("div", { className: "card" }, dev?.accounts?.length ? h("label", {}, "Her Windows account", h("select", { onchange: e => { const a = dev.accounts.find(y => y.sid === e.target.value); d.child = a ? { sid: a.sid, name: a.name } : null; } }, h("option", { value: "" }, "Not chosen (no limits)"), ...dev.accounts.map(a => h("option", { value: a.sid, selected: a.sid === d.child?.sid }, a.name + (a.admin ? " (administrator)" : ""))))) : h("p", { className: "mut" }, "No laptop connected."),
      h("label", {}, "Laptop time zone", h("select", { onchange: e => d.tz = e.target.value }, ...[...new Set([d.tz, ...(Intl.supportedValuesOf ? Intl.supportedValuesOf("timeZone") : [])])].map(z => h("option", { value: z, selected: z === d.tz }, z.replace(/_/g, " "))))), btn(S.paired ? "Connect a different laptop" : "Get a pairing code", () => pair())),
    btn("Sign out", () => { localStorage.removeItem("hr"); token = null; sign("login"); }),
    h("div", { className: "bar" }, btn("Cancel", () => home()), btn("Save", () => send("config", { config: d }, "Saved"), "go"))
  ].filter(Boolean));
}
(async () => { if (token) return load(); try { sign((await api("status")).ready ? "login" : "setup"); } catch (e) { toast(e.message); } })();
setInterval(() => { if (token && !document.hidden && (view === "home" || view === "pair")) load(true); }, 10000);
document.addEventListener("visibilitychange", () => { if (!document.hidden && token && view === "home") load(true); });
