// Drafting an entry in a real browser, against a fresh demo: ledger suggestions while typing,
// never posting to a party that merely shares a word with the one named, and the editable preview
// (re-checked on every change and again by the server). Usage: node scripts/tests/ui-drafting.mjs [screenshot-dir]
import { createRequire } from "module";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const B = "http://127.0.0.1:8080", OUT = process.argv[2];
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
const errors = [];
async function session(lang, opts = {}) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, ...opts });
  await ctx.addInitScript((l) => { try { localStorage.setItem("ui-lang", l); localStorage.setItem("lang", l); } catch {} }, lang);
  const p = await ctx.newPage();
  p.on("pageerror", (e) => errors.push(e.message));
  await p.goto(B + "/"); await p.fill("input[type=email]", "priya@acme.test"); await p.fill("input[type=password]", "demo-accountant-pass");
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  await p.goto(B + "/#/entries"); await p.waitForSelector("textarea");
  return p;
}
const shot = (p, n) => OUT ? p.screenshot({ path: `${OUT}/${n}.png` }) : null;
const preview = async (p, text) => {
  await p.fill("textarea", text); await p.click(".card button.primary:has-text('Preview'), .card button.primary >> nth=1").catch(() => {});
  await p.waitForFunction(() => { const c = document.querySelector("textarea").closest(".card"); return c.querySelector(".vedit, .note"); }, null, { timeout: 60000 });
};

const p = await session("en");
const co = await p.evaluate(() => S.company);
const call = (path, body) => p.evaluate(async ([u, b]) => { const r = await fetch(u, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-Requested-With": "agentlayer" }, body: JSON.stringify(b) }); return { status: r.status, body: await r.json().catch(() => null) }; }, [path, body]);

console.log("suggestions while typing");
await p.click("textarea"); await p.keyboard.type("Paid Khan", { delay: 20 });
await p.waitForSelector(".ledger-sugg .chip", { timeout: 3000 }).catch(() => {});
const chips = await p.locator(".ledger-sugg .chip").allInnerTexts();
chips.some((c) => c.startsWith("Khan Hardware")) ? ok(`typing "Paid Khan" suggests ${chips.map((c) => c.split(" · ")[0]).join(", ")}`) : bad("no Khan suggestion: " + JSON.stringify(chips));
await shot(p, "draft-1-suggest");
await p.locator(".ledger-sugg .chip", { hasText: "Khan Hardware" }).click();
let tv = await p.inputValue("textarea");
tv === "Paid Khan Hardware " ? ok("tapping it inserts the exact ledger name") : bad("inserted: " + JSON.stringify(tv));
(await p.locator(".ledger-sugg .chip").count()) === 0 ? ok("suggestions close once the name is complete") : bad("suggestions still open");
await p.keyboard.type("12000 for steel", { delay: 10 });
(await p.locator(".ledger-sugg .chip").count()) === 0 ? ok("no suggestions for the amount or the item bought") : bad("suggested for: " + (await p.locator(".ledger-sugg .chip").allInnerTexts()));
await p.fill("textarea", ""); await p.click("textarea"); await p.keyboard.type("Received from shar", { delay: 10 });
(await p.locator(".ledger-sugg .chip", { hasText: "Sharma Traders" }).count()) ? ok("a half-typed name (\"shar\") is suggested") : bad("no suggestion for shar");
await p.locator(".ledger-sugg .chip", { hasText: "Sharma Traders" }).click();
tv = await p.inputValue("textarea");
tv === "Received from Sharma Traders " ? ok("the half-typed word is replaced, not appended to") : bad("got " + JSON.stringify(tv));

console.log("the reported sentence");
await preview(p, "Paid Khan Enterprises 12000 for Steel from HDFC");
const out1 = await p.evaluate(() => document.querySelector("textarea").closest(".card").innerText);
/Bharat Steel/.test(await p.evaluate(() => { const s = document.querySelector(".vedit select[aria-label=Party]"); return s ? s.value : ""; })) ? bad("still posted to Bharat Steel Supplies")
  : ok("not drafted against Bharat Steel Supplies");
/isn't a ledger in Tally|Couldn't find the party/.test(out1) ? ok("says the party isn't in Tally: " + out1.split("\n").find((l) => /ledger in Tally|Couldn't find/.test(l)).slice(0, 110)) : bad("message: " + out1.slice(0, 300));
(await p.locator(".vedit").count()) === 0 && !(await p.locator("button:has-text('Submit for approval')").count()) ? ok("nothing to submit") : bad("a voucher was offered");
await shot(p, "draft-2-unknown");

console.log("editable preview");
await preview(p, "Paid 12000 to Bharat Steel Supplies from HDFC");
(await p.locator(".vedit").count()) ? ok("preview opens as an editor") : bad("no editor");
const val = (l) => p.locator(`.vedit [aria-label="${l}"]`).inputValue();
(await val("Party")) === "Bharat Steel Supplies" && (await val("Amount")) === "12000" && (await val("Type")) === "Payment" ? ok("fields filled from the note") : bad(`fields ${await val("Party")} ${await val("Amount")} ${await val("Type")}`);
await p.selectOption('.vedit [aria-label="Party"]', "Khan Hardware");
await p.fill('.vedit [aria-label="Amount"]', "12,500");
await p.waitForFunction(() => /12,500/.test(document.querySelector(".vedit").parentElement.querySelector(".tbl").innerText) && /Khan Hardware/.test(document.querySelector(".vedit").parentElement.querySelector(".tbl").innerText), null, { timeout: 5000 }).then(() => ok("voucher table follows the edits (Khan Hardware, ₹12,500)"), () => bad("table not updated"));
(await p.locator("text=Edited — re-checked against your books").count()) ? ok("marked as edited") : bad("no edited tag");
await p.waitForSelector(".note.warn:has-text('exceeds the outstanding balance of Khan Hardware')", { timeout: 5000 }).then(() => ok("re-checked against the books (advance warning for Khan Hardware)"), () => bad("no re-check warning"));
await p.fill('.vedit [aria-label="Date"]', "2099-01-01"); await p.dispatchEvent('.vedit [aria-label="Date"]', "change");
await p.waitForSelector(".note.bad:has-text('date is in the future')", { timeout: 5000 }).then(() => ok("a future date is refused live"), () => bad("future date not caught"));
(await p.locator("button:has-text('Submit for approval')").isDisabled()) ? ok("submit disabled while there's an error") : bad("submit enabled with an error");
await p.fill('.vedit [aria-label="Date"]', await p.evaluate(() => S.me.today)); await p.dispatchEvent('.vedit [aria-label="Date"]', "change");
await p.waitForFunction(() => !document.querySelector(".vedit").parentElement.querySelector(".note.bad"), null, { timeout: 5000 });
await shot(p, "draft-3-edited");
await p.click("button:has-text('Submit for approval')"); await p.waitForSelector("text=Sent for approval");
const drafts = await p.evaluate(async (c) => (await (await fetch("/api/drafts?company=" + c, { headers: { "X-Requested-With": "agentlayer" } })).json()), co);
const d0 = drafts[0];
d0.voucher.party === "Khan Hardware" && d0.voucher.entries.some((e) => e.ledger === "Khan Hardware" && e.amount === -12500) ? ok("the edited voucher is what was saved") : bad("saved " + JSON.stringify(d0.voucher));

console.log("server never trusts the browser's copy");
let r = await call("/api/drafts/check", { company: co, voucher: { type: "Payment", date: d0.voucher.date, entries: [{ ledger: "Khan Enterprises", amount: -100 }, { ledger: "HDFC Bank Current A/c", amount: 100 }] } });
r.body.errors.some((e) => /Khan Enterprises.*does not exist/.test(e)) ? ok("check refuses a ledger that isn't in Tally") : bad("check " + JSON.stringify(r.body));
r = await call("/api/drafts", { company: co, text: "x", method: "rules", edited: true, voucher: { type: "Payment", date: d0.voucher.date, party: "Sharma Traders", entries: [{ ledger: "Om Logistics", amount: -100 }, { ledger: "HDFC Bank Current A/c", amount: 100 }] } });
const saved = (await p.evaluate(async (c) => (await (await fetch("/api/drafts?company=" + c, { headers: { "X-Requested-With": "agentlayer" } })).json()), co))[0];
r.status === 200 && saved.voucher.party === "Om Logistics" ? ok("party is re-derived from the entries (a stale party field is ignored)") : bad(`party ${r.status} ${saved.voucher.party}`);
r = await call("/api/drafts", { company: co, text: "x", method: "rules", voucher: { type: "Payment", date: d0.voucher.date, entries: [{ ledger: "Khan Enterprises", amount: -100 }, { ledger: "HDFC Bank Current A/c", amount: 100 }] } });
r.status === 422 ? ok("submitting an unknown ledger directly -> 422") : bad("submit unknown " + r.status);

console.log("phone, Tamil");
const t = await session("ta", { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 });
await t.click("textarea"); await t.keyboard.type("Paid Gupta", { delay: 10 });
await t.waitForSelector(".ledger-sugg .chip", { timeout: 3000 }).catch(() => {});
(await t.locator(".ledger-sugg").innerText()).includes("Tally லெட்ஜர்கள்") ? ok("suggestions labelled in Tamil") : bad("label: " + (await t.locator(".ledger-sugg").innerText()));
await t.locator(".ledger-sugg .chip").first().click();
await t.keyboard.type("5000 from HDFC", { delay: 5 });
await t.locator("textarea").evaluate((x) => x.closest(".card").querySelector("button.primary").click());
await t.waitForSelector(".vedit", { timeout: 60000 });
const w = await t.evaluate(() => Math.max(innerWidth, document.documentElement.scrollWidth));
w <= 391 ? ok("editor fits a phone (no sideways scroll)") : bad("page " + w + "px wide");
(await t.locator(".vedit").innerText()).includes("தரப்பு") ? ok("editor labels in Tamil") : bad("labels not translated");
await t.locator(".vedit").scrollIntoViewIfNeeded(); await shot(t, "draft-4-phone-ta");

errors.length ? bad("page errors: " + errors.join(" | ")) : ok("no page errors");
await browser.close();
