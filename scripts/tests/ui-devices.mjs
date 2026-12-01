// Approval devices in a real browser (headless Chrome), against a fresh demo.
// Each browser context has its own IndexedDB, i.e. its own device key.
// Usage: node scripts/tests/ui-devices.mjs [screenshot-dir]
import { createRequire } from "module";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const B = "http://127.0.0.1:8080", OUT = process.argv[2];
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
const errors = [];
const ANDROID = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36";
async function session(email, pw, opts = {}) {
  const ctx = await browser.newContext({ viewport: opts.viewport || { width: 1280, height: 860 }, userAgent: opts.ua });
  await ctx.addInitScript(() => { try { localStorage.setItem("ui-lang", "en"); localStorage.setItem("lang", "en"); } catch {} });
  const p = await ctx.newPage();
  p.on("pageerror", (e) => errors.push(email + ": " + e.message));
  await p.goto(B + "/"); await p.fill("input[type=email]", email); await p.fill("input[type=password]", pw);
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  return p;
}
async function draftAs(priya, text) {
  await priya.goto(B + "/#/entries"); await priya.fill("textarea", text);
  await priya.click("text=Preview"); await priya.waitForSelector("text=Submit for approval");
  await priya.click("text=Submit for approval"); await priya.waitForSelector("text=Sent for approval");
}
// Approve the newest pending entry; returns the dialog text if refused.
async function approveNewest(p) {
  await p.goto(B + "/#/entries"); await p.waitForSelector("text=Review & approve");
  await p.locator("text=Review & approve").first().click();
  await p.waitForSelector(".modal");
  const refused = await p.locator(".modal .note.bad").count();
  if (refused) { const t = await p.locator(".modal .note.bad").innerText(); await p.click(".modal button:has-text('OK')"); return t; }
  await p.click(".modal button:has-text('Sign & approve')");
  await p.waitForSelector(".status.posted", { timeout: 40000 });
  return "";
}
const shot = (p, n) => OUT ? p.screenshot({ path: `${OUT}/${n}.png`, fullPage: false }) : null;

const priya = await session("priya@acme.test", "demo-accountant-pass");
const laptop = await session("rahul@acme.test", "demo-owner-pass");
const phone = await session("rahul@acme.test", "demo-owner-pass", { viewport: { width: 390, height: 844 }, ua: ANDROID });
const inapp = await session("rahul@acme.test", "demo-owner-pass", { viewport: { width: 390, height: 844 }, ua: ANDROID.replace("Mobile Safari/537.36", "Mobile Safari/537.36 WhatsApp/2.24") });

console.log("== laptop becomes the primary device and approves");
await draftAs(priya, "Paid ₹4,100 to Om Logistics from HDFC for freight");
(await approveNewest(laptop)) === "" ? ok("laptop approved; posted to Tally") : bad("laptop approve");

console.log("== phone (a new device) is refused until added");
await draftAs(priya, "Paid ₹4,200 to Om Logistics from HDFC for freight");
let t = await approveNewest(phone);
/can't approve yet/.test(t) ? ok("phone refused with instructions: " + t.slice(0, 60) + "…") : bad("phone refusal: " + t);
await shot(phone, "phone-refused");

console.log("== WhatsApp's built-in browser is told to open a real browser");
t = await approveNewest(inapp);
/Open this page in Chrome or Safari/.test(t) ? ok("in-app browser guided to Chrome/Safari") : bad("in-app: " + t);

console.log("== laptop adds the phone from Settings");
await laptop.goto(B + "/#/settings"); await laptop.waitForSelector("text=Approval devices");
await laptop.waitForSelector("text=Add this device");
await shot(laptop, "settings-devices");
await laptop.click("text=Add this device"); await laptop.waitForSelector(".modal");
(await laptop.locator(".modal button:has-text('Sign & add device')").count()) ? ok("dialog button says “Sign & add device”") : bad("dialog label");
await laptop.click(".modal button:has-text('Sign & add device')");
await laptop.waitForFunction(() => !document.body.innerText.includes("Add this device"));
ok("phone added");

console.log("== phone approves; connector verifies the endorsement and posts");
(await approveNewest(phone)) === "" ? ok("phone approved; posted to Tally") : bad("phone approve after add");
await shot(phone, "phone-posted");

console.log("== laptop removes the phone");
await laptop.goto(B + "/#/settings"); await laptop.waitForSelector("text=Chrome on Android");
const row = laptop.locator(".row", { hasText: "Chrome on Android" });
await row.locator("button:has-text('Remove')").click(); await laptop.waitForSelector(".modal button.danger:has-text('Remove')");
await laptop.click(".modal button.danger:has-text('Remove')");
await laptop.waitForFunction(() => !document.body.innerText.includes("Chrome on Android"));
ok("phone removed");
await draftAs(priya, "Paid ₹4,300 to Om Logistics from HDFC for freight");
t = await approveNewest(phone);
/can't approve yet/.test(t) ? ok("removed phone can't approve; it gets a new key that must be added again") : bad("removed phone: " + t);
await laptop.reload(); await laptop.waitForSelector("text=Add this device");
ok("its new key shows on the laptop as waiting to be added");

errors.length ? bad("page errors: " + errors.join(" | ")) : ok("no page errors");
await browser.close();
