// Alerts in the web app (headless Chrome), against a fresh demo:
// Ask → "Create alert" → listed in Settings → fired alert on the dashboard → Dismiss → Stop.
// Usage: node scripts/tests/ui-alerts.mjs [screenshot-dir]
import { createRequire } from "module"; import { execFileSync } from "child_process";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const B = "http://127.0.0.1:8080", OUT = process.argv[2];
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 } });
await ctx.addInitScript(() => { try { localStorage.setItem("ui-lang", "en"); localStorage.setItem("lang", "en"); } catch {} });
const p = await ctx.newPage(); const errs = []; p.on("pageerror", (e) => errs.push(e.message));
await p.goto(B + "/"); await p.fill("input[type=email]", "rahul@acme.test"); await p.fill("input[type=password]", "demo-owner-pass");
await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
const items = await p.evaluate(async () => (await (await fetch("/api/items?company=" + (await (await fetch("/api/me")).json()).companies[0].guid)).json()));
const item = items[0].name || items[0].item;
console.log("== create an alert from Ask");
await p.goto(B + "/#/ask"); await p.waitForSelector(".composer input");
await p.fill(".composer input", `alert me if stock of ${item} drops below 100000`); await p.press(".composer input", "Enter");
await p.waitForSelector(".msg.bot:not(.thinking) button:has-text('Create alert')");
(await p.locator(".msg.bot").last().innerText()).includes(item) ? ok("read-back names the real item: " + item) : bad("readback");
await p.click(".msg.bot button:has-text('Create alert')");
await p.waitForSelector(".msg.bot .note.good");
/already true right now/.test(await p.locator(".msg.bot .note.good").innerText()) ? ok("saved; told it's already true now") : bad("saved note");
if (OUT) await p.screenshot({ path: OUT + "/alerts-ask.png" });
console.log("== Settings lists it");
await p.goto(B + "/#/settings"); await p.waitForSelector("text=My alerts"); await p.waitForSelector(".alert-row");
(await p.locator(".alert-row").count()) === 1 ? ok("My alerts shows the alert") : bad("settings list");
console.log("== a fired alert shows on the dashboard");
const db = process.env.DEMO_DB || `postgres://${process.env.USER}@localhost:5432/agentlayer_demo?sslmode=disable`;
execFileSync("psql", ["-qAt", db, "-c", `INSERT INTO app.notifications (tenant_id, user_id, company_guid, body)
  SELECT u.tenant_id, u.id, c.guid, '🔔 Payment received from Khan Hardware: ₹7,700.' FROM app.users u JOIN app.companies c ON c.tenant_id = u.tenant_id WHERE u.email = 'rahul@acme.test' LIMIT 1`]);
await p.goto(B + "/#/dashboard"); await p.waitForSelector(".alerts-card");
(await p.locator(".alerts-card").innerText()).includes("Khan Hardware") ? ok("dashboard shows the fired alert") : bad("banner");
if (OUT) await p.screenshot({ path: OUT + "/alerts-dashboard.png" });
await p.click(".alerts-card button:has-text('Dismiss')"); await p.waitForTimeout(300);
await p.reload(); await p.waitForSelector(".kpis .kpi"); await p.waitForTimeout(500);
(await p.locator(".alerts-card").count()) === 0 ? ok("Dismiss clears it (stays cleared after reload)") : bad("dismiss");
console.log("== stop it");
await p.goto(B + "/#/settings"); await p.waitForSelector(".alert-row");
await p.click(".alert-row button:has-text('Stop')"); await p.waitForSelector("text=No alerts yet.");
ok("alert stopped from Settings");
errs.length ? bad("page errors: " + errs.join(" | ")) : ok("no page errors");
await browser.close();
