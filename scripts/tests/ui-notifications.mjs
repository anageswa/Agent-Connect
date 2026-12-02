// The bell and the Notifications card in the web app (headless Chrome), against a fresh demo:
// unread badge, panel (laptop) / bottom sheet (phone), tap opens the right screen, mark all read.
// Usage: node scripts/tests/ui-notifications.mjs [screenshot-dir]
import { createRequire } from "module"; import { execFileSync } from "child_process";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const B = "http://127.0.0.1:8080", OUT = process.argv[2];
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const db = process.env.DEMO_DB || `postgres://${process.env.USER}@localhost:5432/agentlayer_demo?sslmode=disable`;
const note = (kind, url, body) => execFileSync("psql", ["-qAt", db, "-c", `INSERT INTO app.notifications (tenant_id, user_id, company_guid, kind, url, body)
  SELECT u.tenant_id, u.id, c.guid, '${kind}', ${url ? `'${url}'` : "NULL"}, '${body}' FROM app.users u JOIN app.companies c ON c.tenant_id = u.tenant_id WHERE u.email = 'rahul@acme.test' LIMIT 1`]);
execFileSync("psql", ["-qAt", db, "-c", "DELETE FROM app.notifications"]);
note("alert", null, '🔔 Payment received from Khan Hardware: ₹7,700.');
note("entry", "/#/entries", '📝 New entry from Priya (Accountant) needs your approval:\nPayment ₹12,500 · 2026-12-02\nKhan Hardware');

const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
for (const [name, vp, mobile] of [["laptop", { width: 1366, height: 860 }, false], ["phone", { width: 390, height: 844 }, true]]) {
  console.log("== " + name);
  const ctx = await browser.newContext({ viewport: vp, isMobile: mobile, hasTouch: mobile, deviceScaleFactor: mobile ? 3 : 1 });
  await ctx.addInitScript(() => { try { localStorage.setItem("ui-lang", "en"); localStorage.setItem("lang", "en"); } catch {} });
  const p = await ctx.newPage(); const errs = []; p.on("pageerror", (e) => errs.push(e.message));
  await p.goto(B + "/"); await p.fill("input[type=email]", "rahul@acme.test"); await p.fill("input[type=password]", "demo-owner-pass");
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  await p.waitForSelector(".topbar .bell .badge-count", { timeout: 8000 }).catch(() => {});
  const badge = await p.locator(".topbar .bell .badge-count").textContent().catch(() => "");
  badge === "2" ? ok("bell shows 2 unread") : bad("badge " + JSON.stringify(badge));
  const box = await p.locator(".topbar .bell").boundingBox();
  box && box.x + box.width <= vp.width && box.width >= 36 ? ok("bell visible in the top bar, ≥36px target") : bad("bell box " + JSON.stringify(box));
  await p.click(".topbar .bell"); await p.waitForSelector(".notif-sheet .notif-item"); await p.waitForTimeout(400); // let the sheet finish sliding in
  (await p.locator(".notif-item.unread").count()) === 2 ? ok("panel lists both, unread") : bad("items");
  const sheet = await p.locator(".notif-sheet").boundingBox();
  if (mobile) sheet && Math.abs(sheet.y + sheet.height - vp.height) < 2 && sheet.width === vp.width ? ok("phone: bottom sheet") : bad("sheet " + JSON.stringify(sheet));
  else sheet && sheet.width <= 420 && sheet.y < 120 && sheet.x > vp.width / 2 ? ok("laptop: panel under the bell") : bad("panel " + JSON.stringify(sheet));
  (await p.locator(".notif-sheet .notif-body").first().innerText()).includes("\n") ? ok("multi-line text kept") : bad("pre-line");
  const scrollW = await p.evaluate(() => document.documentElement.scrollWidth);
  scrollW <= vp.width ? ok("no sideways scroll") : bad("scrollWidth " + scrollW);
  if (OUT) await p.screenshot({ path: `${OUT}/notif-${name}.png` });
  await p.locator(".notif-item", { hasText: "needs your approval" }).click();
  await p.waitForFunction(() => location.hash === "#/entries");
  ok("tapping the entry update opens Entries");
  await p.waitForFunction(() => document.querySelector(".topbar .bell .badge-count")?.textContent === "1", null, { timeout: 8000 }).then(() => ok("badge drops to 1"), () => bad("badge after read"));
  await p.click(".topbar .bell"); await p.waitForSelector(".notif-sheet");
  await p.click(".notif-head .btn"); await p.waitForTimeout(800);
  (await p.locator(".notif-item.unread").count()) === 0 && (await p.locator(".topbar .bell .badge-count").count()) === 0 ? ok("mark all read clears the badge") : bad("mark all");
  await p.keyboard.press("Escape"); await p.waitForTimeout(200);
  (await p.locator(".notif-sheet").count()) === 0 ? ok("Esc closes the panel") : bad("esc");
  await p.goto(B + "/#/settings"); await p.waitForSelector("text=Notifications");
  await p.waitForSelector(".card:has(h2:text('Notifications')) .btn, .card:has(h2:text('Notifications')) .note");
  const card = await p.locator(".card", { has: p.locator("h2", { hasText: /^Notifications$/ }) }).innerText();
  /Turn on notifications|On for this device|can't show notifications/.test(card) ? ok("Settings has a Notifications card: " + card.split("\n")[1]) : bad("settings card " + card);
  errs.length ? bad("page errors: " + errs.join(" | ")) : ok("no page errors");
  await execFileSync("psql", ["-qAt", db, "-c", "UPDATE app.notifications SET read_at = NULL"]);
  await ctx.close();
}
await browser.close();
