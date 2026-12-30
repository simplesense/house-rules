const { chromium } = require("playwright"), { spawn, execFileSync } = require("child_process"), fs = require("fs"), assert = require("assert");
const D = "/tmp/hr-e2e"; fs.rmSync(D, { recursive: true, force: true }); fs.mkdirSync(D); const SIM = D + "/sim.json", env = { ...process.env, HR_DATA: D + "/data", HR_SIM: SIM, HR_TICK: "500ms" };
const pc = (busy, exe) => fs.writeFileSync(SIM, JSON.stringify({ Sid: "S-1-5-21-1-1001", Name: "Kid", Procs: [{ PID: 7, Exe: exe || "RobloxPlayerBeta.exe", Busy: busy }, { PID: 8, Exe: "chrome.exe" }] }));
const log = () => fs.existsSync(SIM + ".log") ? fs.readFileSync(SIM + ".log", "utf8") : "", wait = async (f, n) => { for (let i = 0; i < 60; i++) { if (await f()) return console.log("ok  " + n); await new Promise(r => setTimeout(r, 250)); } throw Error("FAILED " + n); };
(async () => {
  const kids = [spawn("node", [__dirname + "/serve.mjs"], { stdio: "inherit" })]; await new Promise(r => setTimeout(r, 700)); let b;
  try {
    b = await chromium.launch(); const cx = await b.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 1, timezoneId: "Asia/Tokyo" }), p = await cx.newPage(), errs = [];
    p.on("pageerror", e => errs.push(e.message)); p.on("console", m => { if (m.type() === "error" && !/40[13]|CONNECTION_REFUSED/.test(m.text())) errs.push(m.text()); }); p.on("dialog", d => d.accept());
    const click = n => p.getByRole("button", { name: n, exact: true }).first().click(), text = async s => (await p.textContent("main")).includes(s);
    await p.goto("http://127.0.0.1:8899/"); await p.fill("input[type=text]", "WRONG"); await p.fill("input[type=password]", "correct horse"); await click("Save passcode"); await wait(async () => /not right/.test(await p.textContent("#toast")), "wrong setup code refused");
    await p.fill("input[type=text]", "test code 1234"); await click("Save passcode"); await wait(() => text("not connected yet"), "setup and sign in");
    await click("Get a pairing code"); const code = (await p.textContent("#code")).trim();
    let bad = 0; try { execFileSync("/tmp/hr-sim", ["pair", "NOPE"], { env }); } catch { bad = 1; } assert(bad); execFileSync("/tmp/hr-sim", ["pair", code], { env });
    bad = 0; try { execFileSync("/tmp/hr-sim", ["pair", code], { env }); } catch { bad = 1; } assert(bad, "code reused"); console.log("ok  pairing code works once");
    pc(true); kids.push(spawn("/tmp/hr-sim", [], { env, stdio: "inherit" })); await click("Done"); const sync = () => p.evaluate(() => load(true));
    await wait(async () => { await sync(); return text("Which Windows account"); }, "laptop reports its accounts"); assert(!log().includes("kill")); await p.screenshot({ path: D + "/1.png", fullPage: true });
    await click("This one"); await wait(() => log().includes("kill 7"), "game closed while the list is not done");
    const k = await (await b.newContext({ viewport: { width: 700, height: 640 } })).newPage(); k.on("pageerror", e => errs.push(e.message)); await k.goto("http://127.0.0.1:47613/");
    for (let i = 0; i < 2; i++) { await k.getByRole("button", { name: "I did it" }).first().click(); await k.waitForTimeout(300); }
    await wait(async () => { await sync(); return text("She says it's done"); }, "claims reach the dashboard"); await p.screenshot({ path: D + "/2.png", fullPage: true });
    await click("Not yet"); await wait(async () => (await k.textContent("main")).includes("I did it"), "rejected chore goes back to her"); await k.getByRole("button", { name: "I did it" }).first().click();
    await wait(async () => { await sync(); return (await p.getByRole("button", { name: "Approve" }).count()) === 2; }, "she marks it again"); await click("Approve"); await wait(async () => (await p.getByRole("button", { name: "Approve" }).count()) === 1, "one approved"); await click("Approve");
    await wait(async () => (await k.textContent("main")).includes("Ready to play"), "games unlock after approval"); await new Promise(r => setTimeout(r, 1000)); const n = log().split("kill").length; await new Promise(r => setTimeout(r, 1500)); assert.equal(log().split("kill").length, n); console.log("ok  game left alone while allowed");
    for (let i = 0; i < 4; i++) await click("−15"); await wait(async () => (await k.textContent("main")).includes("All used up"), "limit removed: time is up"); await k.screenshot({ path: D + "/k1.png" });
    await k.getByRole("button", { name: "Ask for 15 min" }).first().click(); await wait(async () => { await sync(); return text("15 more min of Roblox"); }, "request for time arrives"); await p.screenshot({ path: D + "/3.png", fullPage: true });
    await click("Give 15 min"); await wait(() => log().includes("You got 15 more minutes"), "she is told yes"); await k.screenshot({ path: D + "/k2.png" });
    await p.getByLabel("Internet off").check(); await wait(() => log().includes("internet off=true"), "internet off from the dashboard"); await p.getByLabel("Internet off").uncheck(); await wait(() => /off=true[\s\S]*off=false/.test(log()), "internet back on");
    await click("Turn off"); await wait(() => /^shutdown$/m.test(log()), "remote turn-off");
    await click("Settings"); await p.getByText("Turn the internet off").click(); await p.locator("input[type=time]").first().fill("12:00"); await p.screenshot({ path: D + "/4.png", fullPage: true }); await p.selectOption("#add", "chrome.exe"); await click("Save"); await wait(() => text("chrome"), "settings saved, app added");
    await wait(async () => { await sync(); return log().trim().split("internet off=").pop().startsWith("true"); }, "scheduled internet cut-off");
    // offline: the rules must keep working with the server gone and after a restart
    kids[0].kill(); kids[1].kill(); await new Promise(r => setTimeout(r, 500)); fs.writeFileSync(SIM + ".log", ""); pc(false, "FortniteClient-Win64-Shipping.exe"); kids.push(spawn("/tmp/hr-sim", [], { env, stdio: "inherit" }));
    await wait(() => log().includes("internet off=true"), "offline after restart: internet still cut"); await wait(async () => { await k.reload().catch(() => {}); return (await k.textContent("main")).includes("Can't reach"); }, "her page says it is offline");
    const evil = await fetch("http://127.0.0.1:47613/done", { method: "POST", body: '{"id":"homework"}' }); assert.equal(evil.status, 403);
    assert.deepEqual(errs, []); console.log("ALL PASSED");
  } catch (e) { console.log(e.message, "\nLOG", log().slice(-600)); process.exitCode = 1; } finally { await b?.close(); kids.forEach(c => c.kill()); }
})();
