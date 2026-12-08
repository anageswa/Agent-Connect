// Records a narrated phone walk-through of every feature for the UAE demo company (Bayan Trading
// LLC, Dubai: dirhams, 5% VAT), in English first and then switched to Arabic on camera, against a freshly started demo (scripts/demo.sh). Before uploading a bill or a
// bank statement it opens the file itself, so viewers see the details the upload then reflects.
// The English voice-over is made with macOS `say`; scripts/demo-video-mobile.sh mixes it in.
// Usage: node scripts/demo-video-mobile.mjs <work-dir> [android|iphone]
// Writes <work-dir>/frames.txt (ffmpeg concat list) and <work-dir>/voiceover.json ([{file, at}]).
import { createRequire } from "module";
import { mkdirSync, writeFileSync, readFileSync } from "fs";
import { execFileSync } from "child_process";
import { join } from "path";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const [OUT, DEV = "android"] = process.argv.slice(2);
const B = "http://127.0.0.1:8080", SAMPLES = new URL("../demo/samples/uae/", import.meta.url).pathname;
// The UAE demo company (scripts/demo.sh); mock Tally numbers companies in the order they are listed.
const COMPANY = process.env.DEMO_COMPANY || "a1b2c3d4-0000-4000-8000-000000000002";
const BILL = "02-al-waha-chemicals-overcharged.png", STATEMENT = "08-emirates-nbd-statement.csv";
const VOICE = process.env.VO_VOICE || "Samantha", RATE = process.env.VO_RATE || "172";
const DEVICES = {
  android: { viewport: { width: 412, height: 915 }, deviceScaleFactor: 2.625, userAgent: "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36" },
  iphone: { viewport: { width: 390, height: 844 }, deviceScaleFactor: 3, userAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1" },
};
const D = { ...DEVICES[DEV], isMobile: true, hasTouch: true };
mkdirSync(join(OUT, "vo"), { recursive: true });

// ---- the voice-over script (English throughout) ----
const N = {
  intro: "This is AgentLayer: your Tally books, answered on your phone, in your language. Meet Bayan Trading, a Dubai trading company keeping its books in Tally, in dirhams, with UAE VAT. We'll walk through every feature, first in English, then in Arabic.",
  login: "The owner signs in. Accountants draft entries; only the owner can approve them.",
  dash1: "The dashboard shows bank and cash, what customers owe you, what you owe suppliers, and sales for the year, all in dirhams, synced from Tally every few minutes.",
  dash2: "Below that: sales against purchases by month, how old your receivables are, the largest dues, and recent entries.",
  askhome: "Ask opens on today's highlights, found in your books before you even ask: a bounced cheque, a bill paid twice, who to call first, and a supplier's price rise.",
  askcard: "Tap a question. Standard questions are answered instantly from the books, at no AI cost: the figure first, then the reasons.",
  drill: "Tap any name to see the entries behind the figure.",
  today: "The day's highlights stay one tap away, at the top of the conversation.",
  ai: "Open-ended questions get AI analysis, and every figure in the answer is checked against your books.",
  alert: "Set an alert just by asking. It's read back to you, and saved only when you confirm.",
  draft: "Write an entry the way you'd say it. Tally ledger names are suggested as you type, and you check the voucher before it's submitted.",
  bill1: "Now a supplier bill. Here's the tax invoice from Al Waha Chemicals in Jebel Ali, number A W C 2456, with the supplier's TRN, the tax registration number for UAE VAT.",
  bill2: "Forty cans of industrial adhesive at ninety-eight dirhams each, plus handling, five percent VAT, and a total of four thousand, three hundred and ninety-four dirhams, twenty-five fils.",
  bill3: "But look closely: forty cans at ninety-eight is three thousand nine hundred and twenty, not four thousand one hundred and twenty.",
  billup: "Upload the photo. AI reads it into a purchase entry: the same supplier, invoice number, five percent input VAT, and total, matched to the Tally ledger.",
  billwarn: "And the overcharge is caught before you pay: two hundred and ten dirhams including VAT. Ask the supplier for a credit note.",
  approve1: "The accountant has drafted a receipt: twelve thousand dirhams from Falcon Building Systems into Emirates NBD. The owner reviews exactly what will be posted.",
  approve2: "It's signed with a key that never leaves this phone. The connector on the Tally PC checks that signature, and only then posts to Tally.",
  switch1: "Now let's switch the app to Arabic. Open More, and choose Arabic.",
  switch2: "The whole interface turns right to left. Names, amounts in dirhams, and Tally ledgers stay exactly as they are.",
  stmt1: "Bank reconciliation. Here's the Emirates NBD statement exactly as downloaded from online banking: three weeks of transactions.",
  stmt2: "A few lines need attention. Marina Electromech's cheque for three thousand eight hundred dirhams came back unpaid, with charges. One supplier was paid the same amount twice. And fifteen hundred dirhams arrived by instant payment from someone who isn't in Tally.",
  stmtup: "Upload the same file. Most lines match Tally on their own, even when the bank's date is a day or two off.",
  stmtres: "The rest are explained, now in Arabic: the bounced cheque, the double payment with a ready message asking for a refund, the unknown sender, and the bank charges, drafted in one tap.",
  askar: "Ask in Arabic, and the answer comes back in Arabic, worked out from the same books.",
  reports: "Every Tally report, for any date range: profit and loss, the balance sheet, a VAT summary with each quarter's return due by the twenty-eighth, receivables, and cash flow.",
  cfo: "The CFO desk: a thirteen-week cash forecast that includes the quarterly VAT payment, a health check, and what-if scenarios, such as a big customer paying four weeks late.",
  quotes: "Quotations from your stock items, with five percent VAT, ready to print or turn into a sales order.",
  packs: "Month-end packs: the management report in Excel, payment reminder letters, and a close checklist.",
  reminders: "Payment reminders for each customer, in their language, ready to send on WhatsApp.",
  audit: "The audit trail: who drafted each entry, who approved it, and when it reached Tally.",
  settings: "Settings: notifications on this phone, your alerts, approval devices, WhatsApp, and two-step login.",
  bell: "And the bell keeps every alert and entry update, also sent as a push notification.",
  outro: "AgentLayer. Nothing reaches Tally until the owner approves and signs it.",
};
const DUR = {};
for (const [k, text] of Object.entries(N)) {
  const f = join(OUT, "vo", k + ".aiff");
  execFileSync("say", ["-v", VOICE, "-r", RATE, "-o", f, text]);
  DUR[k] = parseFloat(execFileSync("ffprobe", ["-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", f]).toString());
}

// Forcing the scale factor makes Chrome's screencast deliver full phone resolution, not CSS pixels.
const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true,
  args: [`--force-device-scale-factor=${D.deviceScaleFactor}`] });
// Language and theme are set once; after that the on-camera switch must stick.
const setup = (co) => { try { if (!localStorage.getItem("dv-init")) { for (const k of ["ui-lang", "lang", "rem-lang"]) localStorage.setItem(k, "en"); localStorage.setItem("theme", "dark"); localStorage.setItem("company", co); localStorage.setItem("dv-init", "1"); } } catch {} };

// Priya (accountant) drafts a receipt off camera, so the owner has something to approve on camera.
{
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 } });
  await ctx.addInitScript(setup, COMPANY);
  const p = await ctx.newPage();
  await p.goto(B + "/"); await p.fill("input[type=email]", "priya@acme.test"); await p.fill("input[type=password]", "demo-accountant-pass");
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  await p.goto(B + "/#/entries"); await p.reload(); await p.waitForSelector("textarea", { timeout: 30000 }); await p.fill("textarea", "Received 12000 from Falcon Building Systems in Emirates NBD");
  await p.click("text=Preview"); await p.click("text=Submit for approval"); await p.waitForSelector("text=Sent for approval");
  await ctx.close();
}

// bypassCSP: the app's strict CSP would block the injected caption styles (recording only).
const ctx = await browser.newContext({ ...D, bypassCSP: true, colorScheme: "dark", locale: "en-IN", timezoneId: "Asia/Kolkata" });
await ctx.addInitScript(setup, COMPANY);
// Subtitle bar, title cards and a tap marker drawn into every page (pointer-events: none).
await ctx.addInitScript(() => {
  const css = `
  #dv-cap{position:fixed;left:10px;right:10px;bottom:150px;margin:0 auto;width:fit-content;max-width:calc(100% - 20px);z-index:2147483646;padding:8px 12px;border-radius:12px;
    background:rgba(8,10,16,.86);color:#fff;font:600 13px/1.4 Inter,system-ui,sans-serif;text-align:center;direction:ltr;box-shadow:0 8px 28px rgba(0,0,0,.45);border:1px solid rgba(255,255,255,.12);pointer-events:none;transition:opacity .3s}
  #dv-card{position:fixed;inset:0;z-index:2147483647;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:14px;text-align:center;padding:28px;direction:ltr;
    background:radial-gradient(circle at 50% 35%,#1d2a4a,#0b0e16 70%);color:#fff;font-family:Inter,"Noto Sans Arabic",system-ui,sans-serif;pointer-events:none;transition:opacity .5s}
  #dv-card h1{margin:0;font-size:34px;letter-spacing:-.02em}#dv-card p{margin:0;font-size:17px;opacity:.85;max-width:340px;line-height:1.45}
  #dv-card .pill{font-size:14px;padding:6px 14px;border-radius:99px;background:rgba(255,255,255,.12)}
  .dv-tap{position:fixed;z-index:2147483645;width:40px;height:40px;margin:-20px 0 0 -20px;border-radius:50%;background:rgba(120,170,255,.45);border:2px solid rgba(170,200,255,.9);
    pointer-events:none;animation:dvtap .5s ease-out forwards}@keyframes dvtap{from{transform:scale(.4);opacity:1}to{transform:scale(1.4);opacity:0}}`;
  const ready = () => {
    if (document.getElementById("dv-style") || !document.head) return;
    const s = document.createElement("style"); s.id = "dv-style"; s.textContent = css; document.head.append(s);
    addEventListener("pointerdown", (e) => { const t = document.createElement("div"); t.className = "dv-tap"; t.style.left = e.clientX + "px"; t.style.top = e.clientY + "px"; document.body.append(t); setTimeout(() => t.remove(), 600); }, true);
  };
  window.__cap = (text) => {
    ready(); let c = document.getElementById("dv-cap");
    if (!text) { if (c) c.style.opacity = "0"; return; }
    if (!c) { c = document.createElement("div"); c.id = "dv-cap"; document.body.append(c); }
    c.textContent = text; c.style.opacity = "1";
  };
  window.__card = (title, sub, pill) => {
    ready(); let c = document.getElementById("dv-card");
    if (!title) { if (c) { c.style.opacity = "0"; setTimeout(() => c.remove(), 500); } return; }
    if (!c) { c = document.createElement("div"); c.id = "dv-card"; document.body.append(c); }
    c.replaceChildren(); const h = document.createElement("h1"); h.textContent = title; const p = document.createElement("p"); p.textContent = sub; c.append(h, p);
    if (pill) { const q = document.createElement("span"); q.className = "pill"; q.textContent = pill; c.append(q); }
    c.style.opacity = "1";
  };
  if (document.readyState !== "loading") ready(); else addEventListener("DOMContentLoaded", ready);
});

const p = await ctx.newPage();
const problems = [];
p.on("pageerror", (e) => problems.push("pageerror: " + e.message));
const cdp = await ctx.newCDPSession(p);
const frames = []; let n = 0;
cdp.on("Page.screencastFrame", ({ data, metadata, sessionId }) => {
  const f = join(OUT, `f${String(++n).padStart(6, "0")}.jpg`);
  writeFileSync(f, Buffer.from(data, "base64")); frames.push([f, metadata.timestamp]);
  cdp.send("Page.screencastFrameAck", { sessionId }).catch(() => {});
});

const wait = (ms) => p.waitForTimeout(ms);
// Narration: say(k) starts line k (after the previous one has finished) and shows it as a subtitle;
// the scene's actions run while it plays. hush() waits for the current line to end.
const voiceover = []; let voEnd = 0;
async function say(k) {
  const left = voEnd - Date.now(); if (left > 0) await wait(left);
  await wait(250);
  voiceover.push({ file: join(OUT, "vo", k + ".aiff"), at: Date.now() / 1000 });
  voEnd = Date.now() + DUR[k] * 1000;
  await p.evaluate((t) => window.__cap && window.__cap(t), N[k]).catch(() => {});
}
async function hush(extra = 400) { const left = voEnd - Date.now(); if (left > 0) await wait(left); await wait(extra); await p.evaluate(() => window.__cap && window.__cap("")).catch(() => {}); }
const tr = (s) => p.evaluate((x) => (typeof tr === "function" ? tr(x) : x), s);
async function tap(loc) {
  loc = typeof loc === "string" ? p.locator(loc).first() : loc.first();
  await loc.scrollIntoViewIfNeeded({ timeout: 8000 }); await wait(250);
  await loc.click({ timeout: 8000 }); await wait(350);
}
const btn = async (en, scope = "") => tap(p.locator(`${scope} button:has-text("${await tr(en)}")`.trim()));
async function type(sel, text, delay = 40) { const l = p.locator(sel).first(); await tap(l); await l.pressSequentially(text, { delay }); }
async function scrollBy(px, steps = 14) { for (let i = 0; i < steps; i++) { await p.mouse.wheel(0, px / steps); await wait(45); } await wait(400); }
async function go(page) {
  const link = p.locator(`.tabbar a[href="#/${page}"]:visible`);
  if (await link.count()) await tap(link);
  else if (await p.locator(".tabbar button:visible").count()) { await tap(".tabbar button:visible"); await wait(600); await tap(`.sheet a[href="#/${page}"]`); }
  else await p.evaluate((x) => { location.hash = "#/" + x; }, page);
  await p.waitForFunction(() => !document.querySelector(".sk"), null, { timeout: 15000 }).catch(() => {});
  await p.evaluate(() => scrollTo(0, 0)); await wait(900);
}
async function closeDialogs() { for (const b of await p.locator(".modal-bg").all()) await b.click({ position: { x: 5, y: 5 } }).catch(() => {}); }
async function step(name, fn) {
  try { await fn(); await closeDialogs(); }
  catch (e) { await p.screenshot({ path: join(OUT, `fail-${name}.png`) }).catch(() => {}); await closeDialogs(); problems.push(`${name}: ${e.message.split("\n")[0]}`); await p.keyboard.press("Escape").catch(() => {}); }
}

// ---- file viewers: the bill and the statement as the owner would open them on the phone ----
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
const viewerCSS = `body{margin:0;background:#000;color:#fff;font:15px/1.4 Inter,system-ui,sans-serif}
.bar{position:sticky;top:0;z-index:3;display:flex;align-items:center;gap:10px;padding:14px 14px 12px;background:#111;border-bottom:1px solid #222}
.bar b{flex:1;font-size:14px;font-weight:600;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.bar span{color:#8ab4ff;font-size:15px}
.meta{padding:8px 14px;color:#9aa;font-size:12px;background:#111}`;
async function openBill(file) {
  const data = readFileSync(join(SAMPLES, file)).toString("base64");
  await p.goto("about:blank"); // a real navigation, so going back to the app later reloads it
  await p.setContent(`<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"><style>${viewerCSS}
  .stage{position:relative;overflow:hidden;background:#000;height:calc(100vh - 80px);display:flex;align-items:center}
  .pic{position:relative;width:100%;transform-origin:0 0;transition:transform 1.1s cubic-bezier(.3,.7,.2,1)}
  .pic img{display:block;width:100%}.hl{position:absolute;border:3px solid #ffb020;border-radius:6px;box-shadow:0 0 0 2000px rgba(0,0,0,.35);opacity:0;transition:opacity .5s}</style></head>
  <body><div class="bar"><span>‹ Files</span><b>${esc(file)}</b><span>⋯</span></div><div class="meta">Downloads · image/png · received on WhatsApp</div>
  <div class="stage"><div class="pic" id="pic"><img src="data:image/png;base64,${data}"><div class="hl" id="hl"></div></div></div></body></html>`);
  await p.waitForFunction(() => document.querySelector("img").complete);
}
// Zoom the bill onto a box given as fractions of the image (x, y, w, h), outlined.
async function focusBill(x, y, w, h, zoom) {
  await p.evaluate(([x, y, w, h, zoom]) => {
    const pic = document.getElementById("pic"), stage = pic.parentElement, hl = document.getElementById("hl");
    const W = pic.offsetWidth, H = pic.offsetHeight, SW = stage.clientWidth, SH = stage.clientHeight;
    const z = zoom || 1, cx = (x + w / 2) * W, cy = (y + h / 2) * H;
    const tx = Math.min(0, Math.max(SW - W * z, SW / 2 - cx * z)), ty = (SH - H) / 2 * 0 + Math.min(0, SH / 2 - cy * z) + (z === 1 ? 0 : 0);
    pic.style.transform = z === 1 ? "none" : `translate(${tx}px, ${ty}px) scale(${z})`;
    Object.assign(hl.style, { left: x * 100 + "%", top: y * 100 + "%", width: w * 100 + "%", height: h * 100 + "%", opacity: w ? 1 : 0 });
  }, [x, y, w, h, zoom]);
  await wait(1300);
}
function statementRows() {
  const lines = readFileSync(join(SAMPLES, STATEMENT), "utf8").trim().split("\n");
  const head = lines.findIndex((l) => /date/i.test(l.split(",")[0])); // "Date," (HDFC) or "Transaction Date," (Emirates NBD)
  const rows = lines.slice(head + 1).map((l) => { const [date, desc, ref, wd, dep, bal] = l.split(","); return { date, desc, ref, wd, dep, bal }; });
  // Mark the planted stories: the bounced cheque, its charges, the payment that went out twice, the unknown UPI credit.
  const seen = {};
  for (const r of rows) {
    if (/CHQ RETURN [A-Z]|CHQ DEPOSIT/.test(r.desc)) r.tag = "bounce";
    else if (/CHARGES/.test(r.desc)) r.tag = "charges";
    else if (/^AANI|^UPI CR/.test(r.desc)) r.tag = "unknown";
    else if (r.wd) { const k = r.desc + "|" + r.wd; if (seen[k]) { r.tag = "twice"; seen[k].tag = "twice"; } else seen[k] = r; } // same payment line twice (as the app flags it)
  }
  return { title: lines.slice(0, head), rows };
}
async function openStatement() {
  const { title, rows } = statementRows();
  const amt = (v) => v ? Number(v).toLocaleString("en-IN", { minimumFractionDigits: 2 }) : "";
  await p.goto("about:blank");
  await p.setContent(`<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1"><style>${viewerCSS}
  body{background:#fff;color:#111}.bar{background:#0f9d58;color:#fff;border:0}.bar span{color:#fff}.meta{background:#e8f5ec;color:#245}
  table{border-collapse:collapse;width:100%;font-size:11.5px}th{position:sticky;top:50px;background:#f1f3f4;color:#444;text-align:left;font-weight:600;padding:6px 5px;border-bottom:1px solid #ccc}
  td{padding:6px 5px;border-bottom:1px solid #eee;vertical-align:top}td.n{text-align:right;white-space:nowrap;font-variant-numeric:tabular-nums}td.d{white-space:nowrap;color:#555}
  tr.on{transition:background .5s}tr.on.bounce{background:#fde2e1}tr.on.twice{background:#fff1c9}tr.on.unknown{background:#dbe9ff}tr.on.charges{background:#eee6ff}
  .tag{display:none;font-size:10px;font-weight:700;margin-top:2px}tr.on .tag{display:block}.bounce .tag{color:#b3261e}.twice .tag{color:#8a5a00}.unknown .tag{color:#1a56c4}.charges .tag{color:#6a3fb5}</style></head>
  <body><div class="bar"><span>‹</span><b>${STATEMENT}</b><span>⋯</span></div><div class="meta">${esc(title.join(" · "))}</div>
  <table><thead><tr><th>Date</th><th>Narration</th><th style="text-align:right">Debit</th><th style="text-align:right">Credit</th></tr></thead><tbody>
  ${rows.map((r) => `<tr class="${r.tag || ""}"><td class="d">${esc(r.date)}</td><td>${esc(r.desc)}<div class="tag">${{ bounce: "Cheque bounced", twice: "Same amount paid twice", unknown: "Sender not in Tally", charges: "Bank charges" }[r.tag] || ""}</div></td><td class="n">${amt(r.wd)}</td><td class="n">${amt(r.dep)}</td></tr>`).join("")}
  </tbody></table></body></html>`);
}
async function markRows(tag) {
  await p.evaluate((t) => { const rs = [...document.querySelectorAll("tr." + t)]; rs.forEach((r) => r.classList.add("on")); if (rs[0]) rs[0].scrollIntoView({ block: "center", behavior: "smooth" }); }, tag);
  await wait(1700);
}

// ================= recording =================
await p.goto(B + "/"); await p.waitForSelector("input[type=email]");
await cdp.send("Page.startScreencast", { format: "jpeg", quality: 88, maxWidth: Math.round(D.viewport.width * D.deviceScaleFactor), maxHeight: Math.round(D.viewport.height * D.deviceScaleFactor), everyNthFrame: 1 });
const t0 = Date.now();

await p.evaluate(() => window.__card("AgentLayer", "Your Tally books, answered on your phone, in your language", "Bayan Trading LLC · Dubai · AED · VAT 5%"));
await wait(600); await say("intro"); await hush(300);
await p.evaluate(() => window.__card()); await wait(500);

await step("login", async () => {
  await say("login");
  await type("input[type=email]", "rahul@acme.test", 35); await type("input[type=password]", "demo-owner-pass", 25);
  await tap("button[type=submit]"); await p.waitForSelector(".kpis .kpi"); await hush();
});

await step("dashboard", async () => {
  await say("dash1"); await wait(2500); await scrollBy(560); await hush(200);
  await say("dash2"); await scrollBy(700); await wait(2200); await scrollBy(900); await hush();
});

await step("ask-home", async () => {
  await go("ask");
  await p.waitForSelector(".brief:not(.skeleton)", { timeout: 20000 }).catch(() => {});
  await say("askhome"); await wait(3500); await scrollBy(700); await wait(2500); await scrollBy(700); await hush();
});

await step("ask-card", async () => {
  await say("askcard");
  await tap(p.locator(".starter-group").nth(1).locator(".chip").first());
  await p.waitForSelector(".msg.bot:not(.thinking) .ans-head", { timeout: 60000 }); await hush(800);
  const row = p.locator(".msg.bot").last().locator(".ans-table tr.linked").first();
  if (await row.count()) {
    await say("drill"); await tap(row); await p.waitForSelector(".sheet-modal .tbl", { timeout: 15000 }).catch(() => {}); await hush(1500);
    await closeDialogs(); await wait(500);
  }
  await p.evaluate(() => scrollTo({ top: 0, behavior: "smooth" })); await wait(700);
  await say("today"); await tap(".today-bar > summary"); await wait(2500); await tap(".today-bar > summary"); await hush();
});

await step("ask-ai", async () => {
  await say("ai");
  const k = await p.locator(".msg.bot:not(.thinking)").count();
  await type(".composer input", "Why did profit change between September and October?", 26);
  await p.press(".composer input", "Enter");
  await p.waitForFunction((x) => document.querySelectorAll(".msg.bot:not(.thinking)").length > x, k, { timeout: 120000 }); await wait(1800);
  await scrollBy(450); await wait(1800); await hush();
});

await step("alert", async () => {
  await say("alert");
  const k = await p.locator(".msg.bot:not(.thinking)").count();
  await type(".composer input", "Notify me if bank balance falls below 200000", 32);
  await p.press(".composer input", "Enter");
  await p.waitForFunction((x) => document.querySelectorAll(".msg.bot:not(.thinking)").length > x, k, { timeout: 60000 }); await wait(1500);
  await tap(p.locator(".msg.bot button.primary").last()); await hush(1200);
});

await step("draft", async () => {
  await go("entries");
  await say("draft");
  await type("textarea", "1250 for steel brackets to Gul", 45);
  await p.waitForSelector(".ledger-sugg .chip", { timeout: 5000 }); await wait(1200);
  await tap(p.locator(".ledger-sugg .chip", { hasText: "Gulf Steel Supplies" }));
  await p.locator("textarea").pressSequentially(" paid from Emirates NBD", { delay: 35 }); await wait(400);
  await btn("Preview"); await p.waitForSelector(".vedit", { timeout: 60000 }); await p.locator(".vedit").scrollIntoViewIfNeeded(); await hush(1500);
});

// ---- the bill: open it, read the details, then upload it ----
await step("bill", async () => {
  await openBill(BILL);
  await say("bill1");
  await focusBill(0.04, 0.05, 0.38, 0.16, 2.1); await wait(1600);  // supplier and TRN
  await focusBill(0.5, 0.255, 0.45, 0.16, 2.0); await hush(300);  // invoice number and date
  await say("bill2");
  await focusBill(0.04, 0.43, 0.92, 0.165, 1.7); await wait(2600); // line items
  await focusBill(0.52, 0.6, 0.43, 0.14, 2.0); await hush(300);    // total excl. VAT, VAT 5%, total
  await say("bill3");
  await focusBill(0.04, 0.485, 0.92, 0.055, 2.0); await hush(600); // 40 × 98 = 4,120
  await focusBill(0, 0, 0, 0, 1); await wait(600);
  // back to the app with the file, as if shared from Files
  await p.goto(B + "/#/entries"); await p.waitForSelector("textarea", { timeout: 30000 });
  const file = p.locator('input[type=file][accept^="image"]');
  await p.evaluate(() => document.querySelector('input[type=file][accept^="image"]').closest(".card").scrollIntoView({ block: "start" })); await wait(600);
  await say("billup");
  await file.setInputFiles([join(SAMPLES, BILL)]); await wait(600);
  await btn("Read bills");
  await p.waitForFunction(() => [...document.querySelectorAll(".card")].some((c) => c.querySelector(".tbl") && /Al Waha/i.test(c.textContent)), null, { timeout: 90000 }).catch(() => {});
  const card = p.locator(".card", { hasText: "AWC/2456" }).last();
  if (await card.count()) await card.scrollIntoViewIfNeeded();
  await wait(1500); await scrollBy(350); await hush(800);
  await p.waitForSelector(".note.warn", { timeout: 30000 }).catch(() => {});
  await p.locator(".note.warn").first().scrollIntoViewIfNeeded().catch(() => {});
  await say("billwarn"); await hush(1200);
});

await step("approve", async () => {
  await go("entries");
  await say("approve1");
  const review = p.locator(`button:has-text("${await tr("Review & approve")}")`).first();
  await review.scrollIntoViewIfNeeded(); await wait(1200);
  await tap(review); await p.waitForSelector(".modal"); await hush(800);
  await say("approve2");
  await tap(".modal button.primary"); await p.waitForSelector(".status.posted", { timeout: 45000 }); await wait(500);
  await p.locator(".status.posted").first().scrollIntoViewIfNeeded(); await hush(1200);
});

// ---- switch to Arabic on camera ----
await step("switch", async () => {
  await p.evaluate(() => scrollTo(0, 0)); await wait(400);
  await say("switch1");
  await tap(".tabbar button:visible"); await wait(900);
  const sel = p.locator(".sheet select.lang-sel");
  await sel.scrollIntoViewIfNeeded(); await wait(700);
  await Promise.all([p.waitForEvent("load"), sel.selectOption("ar")]);
  await p.waitForSelector(".kpis .kpi, .tabbar", { timeout: 30000 }); await wait(800);
  await hush(300);
  await say("switch2"); await scrollBy(500); await wait(1500); await p.evaluate(() => scrollTo({ top: 0, behavior: "smooth" })); await hush();
});

// ---- the bank statement: open it, see the lines, then upload it ----
await step("bankrec", async () => {
  await openStatement(); await wait(400);
  await say("stmt1"); await scrollBy(600); await wait(1200); await p.evaluate(() => scrollTo({ top: 0, behavior: "smooth" })); await hush(200);
  await say("stmt2");
  await markRows("bounce"); await wait(1800); await markRows("twice"); await wait(1800); await markRows("unknown"); await wait(1200); await markRows("charges");
  await hush(800);
  await p.goto(B + "/#/bankrec"); await p.waitForSelector('input[type=file][accept^=".csv"]', { timeout: 30000 }); await wait(800);
  await say("stmtup");
  await p.locator('input[type=file][accept^=".csv"]').setInputFiles(join(SAMPLES, STATEMENT)); await wait(700);
  await btn("Reconcile"); await p.waitForSelector(".rec-what", { timeout: 30000 }).catch(() => {}); await wait(1500); await hush(300);
  await say("stmtres");
  await p.locator(".rec-what").first().scrollIntoViewIfNeeded(); await wait(2500); await scrollBy(650); await wait(2500); await scrollBy(650); await hush(1200);
});

await step("ask-ar", async () => {
  await go("ask");
  await say("askar");
  const k = await p.locator(".msg.bot:not(.thinking)").count();
  await tap(p.locator(".starter-group").nth(4).locator(".chip").first()); // "لماذا تغيّر الربح بين سبتمبر وأكتوبر؟"
  await p.waitForFunction((x) => document.querySelectorAll(".msg.bot:not(.thinking)").length > x, k, { timeout: 120000 }).catch(() => {});
  await wait(1500); await p.locator(".msg.bot").last().scrollIntoViewIfNeeded(); await scrollBy(400); await hush(1500);
});

await step("reports", async () => {
  await go("reports");
  await say("reports");
  for (const t of ["Balance sheet", "GST", "Receivables", "Cash flow"]) { await tap(p.locator(`.tabs button:has-text("${await tr(t)}")`)); await wait(t === "GST" ? 3000 : 1500); } // GST reads "VAT" for a UAE company
  await hush();
});

await step("cfo", async () => {
  await go("cfo");
  await say("cfo"); await wait(2500); await scrollBy(800); await wait(1200);
  const what = p.locator(".card", { has: p.locator(`h2:has-text("${await tr("What if…")}")`) });
  await what.scrollIntoViewIfNeeded(); await wait(400);
  const s = what.locator("select").first();
  if (await s.count()) await s.selectOption({ index: 1 });
  await tap(what.locator("button.primary")); await wait(1200); await p.evaluate(() => scrollTo({ top: 0, behavior: "smooth" })); await hush(1500);
});

await step("quotes", async () => {
  await go("quotes");
  await say("quotes");
  const item = p.locator(".card .tbl tbody select").first();
  if (await item.count()) { await item.selectOption({ index: 1 }); await item.dispatchEvent("change"); await wait(800); }
  await btn("Save quotation"); await wait(1200); await scrollBy(400); await hush();
});

await step("packs", async () => { await go("packs"); await say("packs"); await hush(800); });
await step("reminders", async () => { await go("reminders"); await say("reminders"); await wait(2000); await scrollBy(400); await hush(); });
await step("audit", async () => { await go("audit"); await say("audit"); await hush(800); });
await step("settings", async () => { await go("settings"); await say("settings"); await wait(2200); await scrollBy(900); await wait(1500); await scrollBy(1200); await hush(); });
await step("bell", async () => {
  await p.evaluate(() => scrollTo({ top: 0, behavior: "smooth" })); await wait(600);
  await say("bell"); await tap(".bell:visible"); await hush(800); await p.keyboard.press("Escape"); await wait(400);
});

await p.evaluate(() => window.__cap(""));
await p.evaluate(() => window.__card("AgentLayer", "Nothing reaches Tally until the owner approves and signs it.", "English · हिन्दी · தமிழ் · മലയാളം · العربية"));
await say("outro"); await hush(1500);
await cdp.send("Page.stopScreencast"); await wait(300);

// ffmpeg concat list (each frame shown until the next), and narration offsets from the first frame.
const start = frames.length ? frames[0][1] : Date.now() / 1000, end = frames.length ? frames[frames.length - 1][1] + 0.5 : 0;
let list = "";
frames.forEach(([f, t], i) => { const next = i + 1 < frames.length ? frames[i + 1][1] : end; list += `file '${f}'\nduration ${Math.max(0.001, next - t).toFixed(4)}\n`; });
if (frames.length) list += `file '${frames[frames.length - 1][0]}'\n`;
writeFileSync(join(OUT, "frames.txt"), list);
writeFileSync(join(OUT, "voiceover.json"), JSON.stringify(voiceover.map((v) => ({ file: v.file, at: Math.max(0, v.at - start) })), null, 1));
console.log(JSON.stringify({ device: DEV, frames: frames.length, seconds: Math.round((Date.now() - t0) / 1000), narration: voiceover.length, problems }));
await browser.close();
