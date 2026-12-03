// The new Ask and bank reco against a fresh demo: the morning briefing, short
// answer cards (headline, points, table you can tap through, follow-ups),
// insight questions, party names in Tamil script, and bank lines explained
// instead of drafted blindly. Rules only, no AI cost.
// Usage: node scripts/tests/ui-ask.mjs [statement.csv] [screenshot-dir]
import { createRequire } from "module";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const B = "http://127.0.0.1:8080", STATEMENT = process.argv[2], OUT = process.argv[3];
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
const errors = [];
async function session(user, lang, opts = {}) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, ...opts });
  await ctx.addInitScript((l) => { try { localStorage.setItem("ui-lang", l); localStorage.setItem("lang", l); } catch {} }, lang);
  const p = await ctx.newPage(); p.on("pageerror", (e) => errors.push(e.message));
  const pw = user === "rahul" ? "demo-owner-pass" : "demo-accountant-pass";
  await p.goto(B + "/"); await p.fill("input[type=email]", user + "@acme.test"); await p.fill("input[type=password]", pw);
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  return p;
}
async function ask(p, q) {
  const n = await p.locator(".msg.bot:not(.thinking)").count();
  await p.fill(".composer input", q); await p.press(".composer input", "Enter");
  await p.waitForFunction((n) => document.querySelectorAll(".msg.bot:not(.thinking)").length > n && !document.querySelector(".msg.bot.thinking"), n, { timeout: 60000 });
  return p.locator(".msg.bot").last();
}

console.log("briefing");
const p = await session("rahul", "en");
await p.goto(B + "/#/ask"); await p.waitForSelector(".brief:not(.skeleton)", { timeout: 20000 });
const titles = await p.locator(".brief .brief-title").allInnerTexts();
titles.length >= 4 ? ok(`${titles.length} cards: ${titles.map((t) => t.slice(0, 38)).join(" | ")}`) : bad("cards " + JSON.stringify(titles));
titles.some((t) => /Iyer & Sons' cheque bounced/.test(t)) ? ok("bounced cheque found in the books") : bad("no bounce card");
titles.some((t) => /Ganesh Packaging may have been paid twice/.test(t)) ? ok("duplicate payment found") : bad("no duplicate card");
titles.some((t) => /Lakshmi Chemicals raised prices 8%/.test(t)) ? ok("supplier price rise found") : bad("no price card");
(await p.locator(".brief.bad").count()) >= 2 ? ok("serious items first, marked red") : bad("status colours");
(await p.locator(".starter-group").count()) === 6 ? ok("starter questions grouped by worry (6 groups)") : bad("starter groups");
if (OUT) await p.screenshot({ path: OUT + "/ask-home.png", fullPage: true });
await p.locator(".brief", { hasText: "paid twice" }).locator("button").click();
await p.waitForFunction(() => document.querySelector(".msg.user") && !document.querySelector(".msg.bot.thinking"), null, { timeout: 30000 });
/Ganesh Packaging/.test(await p.locator(".msg.user").last().innerText()) ? ok("a card's button asks the follow-up question") : bad("card action");

console.log("answer cards");
await p.click("button:has-text('New conversation')");
let a = await ask(p, "Who should I call today?");
const head = await a.locator(".ans-head").innerText();
/^Call .+ first: ₹/.test(head) && head.length < 80 ? ok(`short headline with the figure: "${head}"`) : bad("headline " + head);
(await a.locator(".ans-points li").count()) <= 3 ? ok("at most 3 points") : bad("points");
(await a.locator(".ans-table tr.linked").count()) >= 2 ? ok("table rows link to the entries") : bad("no linked rows");
const first = (await a.locator(".ans-table tr.linked td").first().innerText()).trim();
await a.locator(".ans-table tr.linked").first().click();
await p.waitForSelector(".sheet-modal .tbl", { timeout: 15000 });
(await p.locator(".sheet-modal h2").innerText()).includes(first) && (await p.locator(".sheet-modal tbody tr").count()) > 0 ? ok(`tapping ${first} shows its entries`) : bad("ledger sheet");
await p.click(".sheet-modal button:has-text('Close')");
(await a.locator(".suggest.follow .chip").count()) >= 2 ? ok("follow-up questions offered") : bad("no follow-ups");
(await a.locator("button:has-text('Share')").count()) === 1 ? ok("Share button") : bad("no share");
!/\$|tokens|in \/ /.test(await a.locator(".meta").innerText()) ? ok("no cost or token noise on the card itself") : bad("tech line visible");
await a.locator(".suggest.follow .chip").first().click();
await p.waitForFunction(() => !document.querySelector(".msg.bot.thinking") && document.querySelectorAll(".msg.user").length >= 2, null, { timeout: 30000 });
ok("follow-up chip asks: " + (await p.locator(".msg.user").last().innerText()));

for (const [q, re, what] of [
  ["Did I pay anyone twice?", /paid twice/, "duplicates"],
  ["Is any supplier charging me more?", /Lakshmi Chemicals raised Industrial Adhesive 5L by 8%/, "price rise"],
  ["Which customers are paying slower?", /Iyer & Sons is paying much slower/, "slower payers"],
  ["Cash payments above 10,000", /2 cash payments over ₹10,000/, "s.40A(3) cash payments"],
  ["Which supplier bills are over 45 days (MSME)?", /supplier bills are over 45 days old/, "MSME 45-day dues"],
  ["What stock isn't moving?", /tied up in stock that isn't selling/, "dead stock"],
  ["Can I pay salaries and GST this month?", /Cash covers salaries|cash goes negative/, "can I afford it"],
  ["How much does Iyer & Sons owe?", /Iyer & Sons owes you ₹/, "one party's dues"],
]) {
  a = await ask(p, q);
  const h = await a.locator(".ans-head").innerText().catch(() => "");
  re.test(h) ? ok(`${what}: "${h}"`) : bad(`${what}: ${h || (await a.innerText()).slice(0, 120)}`);
}


console.log("Tamil, phone");
const t = await session("rahul", "ta", { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 });
await t.goto(B + "/#/ask"); await t.waitForSelector(".brief:not(.skeleton)", { timeout: 20000 });
/காசோலை திரும்பியது/.test(await t.locator(".briefing").innerText()) ? ok("briefing in Tamil") : bad("briefing language");
a = await ask(t, "சர்மா Traders எவ்வளவு பாக்கித் தரண்ணும்.");
/Sharma Traders/.test(await a.locator(".ans-head").innerText()) ? ok("Tamil-script name matched to Sharma Traders: " + await a.locator(".ans-head").innerText()) : bad("spoken name " + await a.innerText());
a = await ask(t, "இன்னிக்கு யாருக்கு போன் பண்ணனும்?");
/அழையுங்கள்/.test(await a.locator(".ans-head").innerText()) ? ok("call list in Tamil") : bad("ta call list");
const w = await t.evaluate(() => document.documentElement.scrollWidth);
w <= 391 ? ok("no sideways scroll on a phone") : bad("page " + w + "px wide");
const send = await t.locator(".ask-send").boundingBox();
send && send.x + send.width <= 390 ? ok("send button fits on screen") : bad("send button off screen " + JSON.stringify(send));
if (OUT) await t.screenshot({ path: OUT + "/ask-ta-phone.png" });

if (STATEMENT) {
  console.log("bank reco");
  const b = await session("priya", "en");
  await b.goto(B + "/#/bankrec"); await b.waitForSelector("input[type=file]");
  await b.setInputFiles("input[type=file]", STATEMENT); await b.locator("main button.primary").first().click();
  await b.waitForSelector(".rec-what", { timeout: 20000 });
  const rows = await b.locator(".rec-what").allInnerTexts();
  const has = (re) => rows.some((r) => re.test(r));
  has(/Bounced cheque[\s\S]*cancel out, so there's nothing to post/) ? ok("bounced cheque paired, nothing posted") : bad("bounce " + JSON.stringify(rows));
  has(/Possible duplicate[\s\S]*Copy message/) ? ok("second payment flagged as a possible duplicate") : bad("duplicate");
  has(/Unknown sender/) ? ok("money from someone not in Tally flagged") : bad("unknown");
  !rows.some((r) => /Bounced cheque/.test(r) && /Draft entry/.test(r)) ? ok("no 'Draft entry' offered for a bounce") : bad("bounce draftable");
  if (OUT) await b.screenshot({ path: OUT + "/bankrec.png", fullPage: true });
}

errors.length ? bad("page errors: " + errors.join(" | ")) : ok("no page errors");
await browser.close();
