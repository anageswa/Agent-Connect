// Records a narrated walk-through of every feature, in dark mode, for one form factor and one
// language, against a freshly started demo (scripts/demo.sh). Frames come from Chrome's screencast
// at full device resolution; scripts/demo-videos.sh turns them into an MP4.
// Usage: node scripts/demo-video.mjs <frames-dir> <phone|tablet|laptop> <en|ta> [spoken-question.wav]
// The optional clip is played through Chrome's fake microphone for the voice scene (needs WEB_STT_URL).
import { createRequire } from "module";
import { mkdirSync, writeFileSync } from "fs";
import { join } from "path";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const [OUT, DEV = "phone", LANG = "en", CLIP] = process.argv.slice(2);
const B = "http://127.0.0.1:8080", FIX = new URL("./tests/fixtures/", import.meta.url).pathname, SAMPLES = new URL("../demo/samples/", import.meta.url).pathname;
const DEVICES = {
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2, label: ["Phone", "கைபேசி"] },
  tablet: { viewport: { width: 820, height: 1180 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2, label: ["Tablet", "டேப்லெட்"] },
  laptop: { viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1, label: ["Laptop", "லேப்டாப்"] },
};
const D = DEVICES[DEV], TA = LANG === "ta", L = (en, ta) => (TA ? ta : en);
mkdirSync(OUT, { recursive: true });

const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true,
  args: CLIP ? ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream", `--use-file-for-fake-audio-capture=${CLIP}%noloop`] : [] });
const setup = (lang) => { // runs in the page: gets its value as an argument, not a closure
  try { for (const k of ["ui-lang", "lang", "rem-lang"]) localStorage.setItem(k, lang); localStorage.setItem("theme", "dark"); } catch {}
};

// Priya (accountant) drafts an entry off camera, so the owner has something to approve on camera.
{
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 860 } });
  await ctx.addInitScript(setup, "en");
  const p = await ctx.newPage();
  await p.goto(B + "/"); await p.fill("input[type=email]", "priya@acme.test"); await p.fill("input[type=password]", "demo-accountant-pass");
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  await p.goto(B + "/#/entries"); await p.reload(); await p.waitForSelector("textarea", { timeout: 30000 }); await p.fill("textarea", "Received 1.2 lakh from Sharma Traders in HDFC");
  await p.click("text=Preview"); await p.click("text=Submit for approval"); await p.waitForSelector("text=Sent for approval");
  await ctx.close();
}

const { label: _l, ...DCTX } = D;
// bypassCSP: the app's strict CSP would block the injected caption styles (recording only).
const ctx = await browser.newContext({ ...DCTX, bypassCSP: true, colorScheme: "dark", locale: TA ? "ta-IN" : "en-IN", timezoneId: "Asia/Kolkata", permissions: CLIP ? ["microphone"] : [] });
await ctx.addInitScript(setup, LANG);
// Caption bar, title cards and a tap/cursor marker drawn into the page (pointer-events: none).
await ctx.addInitScript(({ phone, laptop }) => {
  const css = `
  #dv-cap{position:fixed;left:12px;right:12px;margin:0 auto;width:fit-content;bottom:${phone ? 92 : 28}px;z-index:2147483646;max-width:880px;
    padding:${phone ? "10px 14px" : "12px 20px"};border-radius:14px;background:rgba(12,14,20,.88);color:#fff;font:600 ${phone ? 14 : 18}px/1.4 Inter,"Noto Sans Tamil",system-ui,sans-serif;
    text-align:center;box-shadow:0 8px 28px rgba(0,0,0,.45);border:1px solid rgba(255,255,255,.12);pointer-events:none;transition:opacity .35s}
  #dv-cap small{display:block;font-weight:500;opacity:.75;font-size:.82em;margin-top:2px}
  #dv-card{position:fixed;inset:0;z-index:2147483647;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:14px;text-align:center;padding:24px;
    background:radial-gradient(circle at 50% 35%,#1d2a4a,#0b0e16 70%);color:#fff;font-family:Inter,"Noto Sans Tamil",system-ui,sans-serif;pointer-events:none;transition:opacity .5s}
  #dv-card h1{margin:0;font-size:${phone ? 30 : 46}px;letter-spacing:-.02em}#dv-card p{margin:0;font-size:${phone ? 16 : 22}px;opacity:.85;max-width:760px}
  #dv-card .pill{font-size:${phone ? 13 : 16}px;padding:6px 14px;border-radius:99px;background:rgba(255,255,255,.12)}
  .dv-tap{position:fixed;z-index:2147483645;width:38px;height:38px;margin:-19px 0 0 -19px;border-radius:50%;background:rgba(120,170,255,.45);border:2px solid rgba(170,200,255,.9);
    pointer-events:none;animation:dvtap .5s ease-out forwards}@keyframes dvtap{from{transform:scale(.4);opacity:1}to{transform:scale(1.4);opacity:0}}
  #dv-cur{position:fixed;z-index:2147483646;width:22px;height:22px;pointer-events:none;left:-40px;top:-40px;
    background:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24'%3E%3Cpath d='M4 2l15 11-7 1 4 8-3 1-4-8-5 5z' fill='white' stroke='black' stroke-width='1.2'/%3E%3C/svg%3E") no-repeat}`;
  const ready = () => {
    if (document.getElementById("dv-style")) return;
    const s = document.createElement("style"); s.id = "dv-style"; s.textContent = css; document.head.append(s);
    if (laptop) { const c = document.createElement("div"); c.id = "dv-cur"; document.body.append(c); addEventListener("mousemove", (e) => { c.style.left = e.clientX + "px"; c.style.top = e.clientY + "px"; }, true); }
    addEventListener("pointerdown", (e) => { const t = document.createElement("div"); t.className = "dv-tap"; t.style.left = e.clientX + "px"; t.style.top = e.clientY + "px"; document.body.append(t); setTimeout(() => t.remove(), 600); }, true);
  };
  window.__cap = (main, sub) => {
    ready(); let c = document.getElementById("dv-cap");
    if (!main) { if (c) c.style.opacity = "0"; return; }
    if (!c) { c = document.createElement("div"); c.id = "dv-cap"; document.body.append(c); }
    c.replaceChildren(document.createTextNode(main)); if (sub) { const s = document.createElement("small"); s.textContent = sub; c.append(s); }
    c.style.opacity = "1";
  };
  window.__card = (title, sub, pill) => {
    ready(); let c = document.getElementById("dv-card");
    if (!title) { if (c) { c.style.opacity = "0"; setTimeout(() => c.remove(), 500); } return; }
    if (!c) { c = document.createElement("div"); c.id = "dv-card"; document.body.append(c); }
    c.innerHTML = ""; const h = document.createElement("h1"); h.textContent = title; const p = document.createElement("p"); p.textContent = sub; c.append(h, p);
    if (pill) { const q = document.createElement("span"); q.className = "pill"; q.textContent = pill; c.append(q); }
    c.style.opacity = "1";
  };
  if (document.readyState !== "loading") ready(); else addEventListener("DOMContentLoaded", ready);
}, { phone: DEV === "phone", laptop: DEV === "laptop" });

const p = await ctx.newPage();
const problems = [];
p.on("pageerror", (e) => problems.push("pageerror: " + e.message));

// Screencast: every frame Chrome paints, with its timestamp.
const cdp = await ctx.newCDPSession(p);
const frames = []; let n = 0;
cdp.on("Page.screencastFrame", ({ data, metadata, sessionId }) => {
  const f = join(OUT, `f${String(++n).padStart(6, "0")}.jpg`);
  writeFileSync(f, Buffer.from(data, "base64")); frames.push([f, metadata.timestamp]);
  cdp.send("Page.screencastFrameAck", { sessionId }).catch(() => {});
});
const W = D.viewport.width * D.deviceScaleFactor, H = D.viewport.height * D.deviceScaleFactor;

const wait = (ms) => p.waitForTimeout(ms);
const cap = async (en, ta, ms = 0) => { await p.evaluate(([a]) => window.__cap(a), [L(en, ta)]); if (ms) await wait(ms); };
const tr = (s) => p.evaluate((x) => (typeof tr === "function" ? tr(x) : x), s);
// Move the visible cursor (laptop) to an element, then click it.
async function tap(loc) {
  loc = typeof loc === "string" ? p.locator(loc).first() : loc.first();
  await loc.scrollIntoViewIfNeeded({ timeout: 8000 }); await wait(250);
  const b = await loc.boundingBox();
  if (b && DEV === "laptop") { await p.mouse.move(b.x + b.width / 2, b.y + b.height / 2, { steps: 18 }); await wait(150); }
  await loc.click({ timeout: 8000 }); await wait(350);
}
const btn = async (en, scope = "") => tap(p.locator(`${scope} button:has-text("${await tr(en)}")`.trim()));
async function type(sel, text, delay = 40) { const l = p.locator(sel).first(); await tap(l); await l.pressSequentially(text, { delay }); }
async function scrollBy(px, steps = 12) { for (let i = 0; i < steps; i++) { await p.mouse.wheel(0, px / steps); await wait(45); } await wait(400); }
async function go(page) {
  const link = p.locator(`.nav a[href="#/${page}"]:visible, .tabbar a[href="#/${page}"]:visible`);
  if (await link.count()) await tap(link);
  else if (await p.locator(".tabbar button:visible").count()) { await tap(".tabbar button:visible"); await wait(500); await tap(`.sheet a[href="#/${page}"]`); }
  else await p.evaluate((x) => { location.hash = "#/" + x; }, page);
  await p.waitForFunction(() => !document.querySelector(".sk"), null, { timeout: 15000 }).catch(() => {});
  await p.evaluate(() => scrollTo(0, 0)); await wait(900);
}
async function closeDialogs() { for (const b of await p.locator(".modal-bg").all()) await b.click({ position: { x: 5, y: 5 } }).catch(() => {}); }
async function step(name, fn) { try { await fn(); await closeDialogs(); } catch (e) { await p.screenshot({ path: join(OUT, `fail-${name}.png`) }).catch(() => {}); await closeDialogs(); problems.push(`${name}: ${e.message.split("\n")[0]}`); await p.keyboard.press("Escape").catch(() => {}); await cap("", "", 0); } }

await p.goto(B + "/"); await p.waitForSelector("input[type=email]");
await cdp.send("Page.startScreencast", { format: "jpeg", quality: 88, maxWidth: W, maxHeight: H, everyNthFrame: 1 });
const t0 = Date.now();

// ---- title ----
await p.evaluate(([a, b, c]) => window.__card(a, b, c), ["AgentLayer", L("Your Tally books, answered — in your language", "உங்கள் Tally கணக்குகள் — உங்கள் மொழியில் பதில்கள்"),
  `${D.label[TA ? 1 : 0]} · ${L("Dark mode · English", "டார்க் மோட் · தமிழ்")}`]);
await wait(3200); await p.evaluate(() => window.__card()); await wait(600);

await step("login", async () => {
  await cap("Sign in. The accountant drafts entries; the owner approves them.", "உள்நுழையுங்கள். கணக்காளர் பதிவுகளை எழுதுவார்; உரிமையாளர் ஒப்புதல் தருவார்.", 1500);
  await type("input[type=email]", "rahul@acme.test", 35); await type("input[type=password]", "demo-owner-pass", 25);
  await tap("button[type=submit]"); await p.waitForSelector(".kpis .kpi"); await wait(800);
});

await step("dashboard", async () => {
  await cap("Dashboard: bank, dues and sales at a glance, synced live from Tally", "முகப்பு: வங்கி, நிலுவை, விற்பனை — Tally-இலிருந்து நேரடியாக, ஒரே பார்வையில்", 3200);
  await cap("Sales vs purchases by month, and how old your receivables are", "மாதவாரி விற்பனை, கொள்முதல் — நிலுவைகள் எவ்வளவு பழையவை");
  const bar = p.locator(".card svg rect, .card svg path").nth(3);
  if (DEV === "laptop" && await bar.count()) { const b = await bar.boundingBox(); if (b) await p.mouse.move(b.x + b.width / 2, b.y + 4, { steps: 20 }); }
  await scrollBy(DEV === "phone" ? 700 : 420); await wait(1800);
  await cap("Largest dues and recent entries", "அதிக நிலுவைகள், சமீபத்திய பதிவுகள்");
  await scrollBy(DEV === "phone" ? 900 : 500); await wait(2000);
});

await step("ask-home", async () => {
  await go("ask");
  await p.waitForSelector(".brief:not(.skeleton)", { timeout: 20000 }).catch(() => {});
  await cap("Ask opens on today: what needs your attention, found in your books", "இன்று கவனிக்க வேண்டியவை — உங்கள் கணக்குகளிலிருந்து கண்டறியப்பட்டவை", 3200);
  await cap("A bounced cheque, a bill paid twice, a supplier's price rise — before you ask", "திரும்பிய காசோலை, இருமுறை செலுத்திய பில், சப்ளையர் விலை ஏற்றம் — நீங்கள் கேட்கும் முன்பே");
  await scrollBy(DEV === "phone" ? 900 : 300); await wait(2200);
  await scrollBy(DEV === "phone" ? 900 : 400); await wait(1600);
});

await step("ask-card", async () => {
  await cap("Answers are short cards: the figure first, then up to three reasons", "பதில்கள் சுருக்கமான அட்டைகள்: முதலில் எண், பிறகு மூன்று காரணங்கள் வரை");
  await tap(p.locator(".starter-group").first().locator(".chip").nth(1));
  await p.waitForSelector(".msg.bot:not(.thinking) .ans-head", { timeout: 60000 }); await wait(2600);
  const row = p.locator(".msg.bot").last().locator(".ans-table tr.linked").nth(1);
  if (await row.count()) {
    await cap("Tap a name to see the entries behind the figure", "எண்ணுக்குப் பின்னால் உள்ள பதிவுகளைப் பார்க்கப் பெயரைத் தட்டுங்கள்");
    await tap(row); await p.waitForSelector(".sheet-modal .tbl", { timeout: 15000 }).catch(() => {}); await wait(3000);
    await closeDialogs(); await wait(600);
  }
  await cap("Follow-up questions are one tap away", "அடுத்த கேள்விகள் ஒரே தட்டலில்");
  const fu = p.locator(".msg.bot").last().locator(".suggest.follow .chip").first();
  await fu.scrollIntoViewIfNeeded(); await wait(800); await tap(fu);
  await p.waitForFunction(() => !document.querySelector(".msg.bot.thinking"), null, { timeout: 60000 }); await wait(2800);
});

await step("voice", async () => {
  if (!CLIP || !(await p.locator(".composer .btn.mic").count())) return;
  await cap("Or just speak — in Tamil, Hindi or English. Speech is turned into text on your own server.", "அல்லது பேசுங்கள் — தமிழ், இந்தி, ஆங்கிலம். பேச்சு உங்கள் சொந்த சர்வரில் எழுத்தாகிறது.", 1200);
  await tap(".composer .btn.mic"); await wait(5200); await tap(".composer .btn.mic.on");
  await p.waitForFunction(() => document.querySelector(".composer input").value.trim().length > 0, null, { timeout: 60000 }); await wait(1400);
  await cap("You check the text, then send it", "எழுத்தைச் சரிபார்த்து, பிறகு அனுப்புங்கள்", 1400);
  await tap(".composer .ask-send");
  await p.waitForFunction(() => !document.querySelector(".msg.bot.thinking"), null, { timeout: 60000 }); await wait(3200);
});

await step("ask-ai", async () => {
  await cap("Open questions get AI analysis, and every figure is checked against your books", "ஆழமான கேள்விகளுக்கு AI பகுப்பாய்வு — ஒவ்வொரு எண்ணும் உங்கள் கணக்குடன் சரிபார்க்கப்படும்");
  const k = await p.locator(".msg.bot:not(.thinking)").count();
  await type(".composer input", L("Why did profit change between September and October?", "செப்டம்பர், அக்டோபர் இடையே லாபம் ஏன் மாறியது?"), 28);
  await p.press(".composer input", "Enter");
  await p.waitForFunction((x) => document.querySelectorAll(".msg.bot:not(.thinking)").length > x, k, { timeout: 120000 }); await wait(2500);
  await scrollBy(500); await wait(2200); await scrollBy(500); await wait(1800);
});

await step("alert", async () => {
  await cap("Set an alert just by asking. It's read back to you and saved only when you confirm.", "கேட்டாலே அலர்ட் அமையும். உங்களுக்குப் படித்துக் காட்டி, நீங்கள் உறுதி செய்த பிறகே சேமிக்கப்படும்.");
  const k = await p.locator(".msg.bot:not(.thinking)").count();
  await type(".composer input", L("Notify me if bank balance falls below 2 lakh", "Sharma Traders-இடமிருந்து பணம் வந்தா சொல்லு"), 35);
  await p.press(".composer input", "Enter");
  await p.waitForFunction((x) => document.querySelectorAll(".msg.bot:not(.thinking)").length > x, k, { timeout: 60000 }); await wait(1800);
  await tap(p.locator(".msg.bot button.primary").last()); await wait(2400);
});

await step("draft", async () => {
  await go("entries");
  await cap("Write an entry the way you'd say it. Tally ledger names are suggested as you type.", "பேசுவது போலவே பதிவை எழுதுங்கள். தட்டச்சு செய்யும்போதே Tally லெட்ஜர் பெயர்கள் பரிந்துரைக்கப்படும்.", 1200);
  await type("textarea", "12500 for steel from Kha", 45);
  await p.waitForSelector(".ledger-sugg .chip", { timeout: 5000 }); await wait(1600);
  await tap(p.locator(".ledger-sugg .chip", { hasText: "Khan Hardware" }));
  await p.locator("textarea").pressSequentially("HDFC account debited", { delay: 35 }); await wait(500);
  await btn("Preview"); await p.waitForSelector(".vedit", { timeout: 60000 }); await wait(1200);
  await cap("Check and correct before submitting: every change is re-checked against your books", "அனுப்பும் முன் சரிபார்த்துத் திருத்துங்கள்: ஒவ்வொரு மாற்றமும் உங்கள் கணக்குகளுடன் மீண்டும் சரிபார்க்கப்படும்", 2200);
  const amt = p.locator('.vedit input[inputmode="decimal"]');
  await tap(amt); await amt.fill(""); await amt.pressSequentially("12000", { delay: 90 }); await wait(2600);
  await cap("A name that isn't in Tally is never guessed. You're told, with the nearest match.", "Tally-இல் இல்லாத பெயரை ஊகிப்பதில்லை — அருகிலுள்ள பெயருடன் தெரிவிக்கப்படும்.");
  await p.locator("textarea").fill(""); await type("textarea", "Paid Khan Enterprises 12000 for Steel from HDFC", 30);
  await btn("Preview"); await p.waitForFunction(() => /ledger in Tally|லெட்ஜராக இல்லை|Couldn't find|கண்டுபிடிக்க/.test(document.querySelector("textarea").closest(".card").innerText), null, { timeout: 60000 }); await wait(3800);
});

await step("approve", async () => {
  await cap("An accountant's entry is waiting. The owner reviews exactly what will be posted.", "கணக்காளரின் பதிவு காத்திருக்கிறது. பதிவாகப் போவதைச் சரியாக உரிமையாளர் பார்க்கிறார்.");
  await tap(p.locator(`button:has-text("${await tr("Review & approve")}")`)); await p.waitForSelector(".modal"); await wait(2600);
  await cap("Signed with this device's own key. Nothing reaches Tally without it.", "இந்தச் சாதனத்தின் சொந்தக் கீயால் கையொப்பம். அது இல்லாமல் எதுவும் Tally-க்குப் போகாது.", 1800);
  await tap(".modal button.primary"); await p.waitForSelector(".status.posted", { timeout: 45000 }); await wait(600);
  await p.locator(".status.posted").first().scrollIntoViewIfNeeded();
  await cap("Posted to Tally, and the connector reports back", "Tally-இல் பதிவாகிவிட்டது — கனெக்டர் உறுதிசெய்கிறது", 3000);
});

await step("bills", async () => {
  const file = p.locator('input[type=file][accept^="image"]');
  if (!(await file.count())) return;
  await file.scrollIntoViewIfNeeded().catch(() => {}); await p.evaluate(() => document.querySelector('input[type=file][accept^="image"]').closest(".card").scrollIntoView({ block: "start" })); await wait(600);
  await cap("Upload supplier bills, even phone photos. AI reads them; the maths is checked line by line.", "சப்ளையர் பில்களைப் பதிவேற்றுங்கள் — போன் புகைப்படமும் சரி. AI படிக்கும்; ஒவ்வொரு வரியும் சரிபார்க்கப்படும்.", 1500);
  await file.setInputFiles([join(SAMPLES, "02-lakshmi-chemicals-overcharged.png"), join(SAMPLES, "03-ganesh-packaging-photo.jpg")]); await wait(700);
  await btn("Read bills");
  await p.waitForFunction(() => [...document.querySelectorAll(".card")].some((c) => c.querySelector(".tbl") && /Ganesh|GST/i.test(c.textContent)), null, { timeout: 90000 }).catch(() => {});
  await p.waitForSelector(".note.warn", { timeout: 60000 }).catch(() => {});
  await p.locator(".note.warn").first().scrollIntoViewIfNeeded().catch(() => {});
  await cap("An overcharge is caught before you pay: ₹2,360 with GST", "பணம் கொடுக்கும் முன்பே அதிகக் கட்டணம் கண்டுபிடிக்கப்படுகிறது: GST உடன் ₹2,360", 3600);
  await scrollBy(500); await wait(2400);
});

await step("reports", async () => {
  await go("reports");
  await cap("Every Tally report, any date range", "எல்லா Tally அறிக்கைகளும், எந்தத் தேதி வரம்பிலும்", 2600);
  for (const t of ["Balance sheet", "GST", "Receivables", "Cash flow"]) {
    await tap(p.locator(`.tabs button:has-text("${await tr(t)}")`)); await wait(2000);
  }
  await tap(p.locator(`.tabs button:has-text("${await tr("Ledger statement")}")`)); await wait(800);
  const sel = p.locator('select[aria-label="Ledger"], select[aria-label="லெட்ஜர்"]').first();
  if (await sel.count()) { await sel.selectOption({ label: await sel.locator("option").nth(1).innerText() }).catch(() => {}); await sel.dispatchEvent("change"); }
  await wait(2400);
});

await step("cfo", async () => {
  await go("cfo");
  await cap("CFO desk: a 13-week cash forecast and a health check", "நிதி மேசை: 13 வார ரொக்க முன்னறிவிப்பும் நிதி நலச் சோதனையும்", 3000);
  await scrollBy(DEV === "phone" ? 900 : 500); await wait(1800);
  const what = p.locator(".card", { has: p.locator(`h2:has-text("${await tr("What if…")}")`) });
  await what.scrollIntoViewIfNeeded(); await wait(400);
  await cap("What if a customer pays four weeks late? Run the scenario.", "ஒரு வாடிக்கையாளர் நான்கு வாரம் தாமதமாகச் செலுத்தினால்? கணித்துப் பாருங்கள்.");
  const s = what.locator("select").first();
  if (await s.count()) await s.selectOption({ index: 1 });
  await tap(what.locator("button.primary")); await wait(1500); await p.evaluate(() => scrollTo({ top: 0, behavior: "smooth" })); await wait(2800);
});

await step("bankrec", async () => {
  await go("bankrec");
  await cap("Bank reconciliation: upload the statement; most lines match on their own", "வங்கி ஒத்திசைவு: அறிக்கையைப் பதிவேற்றுங்கள்; பெரும்பாலான வரிகள் தானாகப் பொருந்தும்", 1600);
  await p.locator('input[type=file][accept^=".csv"]').setInputFiles(join(SAMPLES, "08-hdfc-statement.csv")); await wait(700);
  await btn("Reconcile"); await p.waitForSelector(".rec-what", { timeout: 20000 }).catch(() => {}); await wait(2200);
  await cap("The rest is explained: a bounced cheque, a payment made twice, money from an unknown sender", "மீதி விளக்கப்படுகிறது: திரும்பிய காசோலை, இருமுறை செலுத்தியது, தெரியாத அனுப்புநர் பணம்");
  await p.locator(".rec-what").first().scrollIntoViewIfNeeded(); await wait(3000); await scrollBy(DEV === "phone" ? 900 : 450); await wait(3000);
});

await step("quotes", async () => {
  await go("quotes");
  await cap("Quotations from your stock items, with GST, ready to print or turn into a sales order", "சரக்குப் பொருட்களிலிருந்து GST உடன் விலைப்புள்ளி — அச்சிடலாம், விற்பனை ஆர்டராக மாற்றலாம்", 2200);
  const item = p.locator(".card .tbl tbody select").first();
  if (await item.count()) { await item.selectOption({ index: 1 }); await item.dispatchEvent("change"); await wait(900); }
  await btn("Save quotation"); await wait(1500); await scrollBy(400); await wait(2000);
});

await step("packs", async () => {
  await go("packs");
  await cap("Month-end packs: MIS in Excel, dunning letters, close checklist", "மாத இறுதித் தொகுப்புகள்: MIS எக்செல், நிலுவைக் கடிதங்கள், கணக்கு முடிப்புப் பட்டியல்", 3400);
});

await step("reminders", async () => {
  await go("reminders");
  await cap("Payment reminders for each customer, written in their language", "ஒவ்வொரு வாடிக்கையாளருக்கும் அவர் மொழியிலேயே கட்டண நினைவூட்டல்", 3000);
  await scrollBy(400); await wait(1500);
});

await step("audit", async () => {
  await go("audit");
  await cap("Audit trail: who did what, and when, including the approval you just signed", "தணிக்கைப் பதிவு: யார், என்ன, எப்போது — இப்போது கையொப்பமிட்ட ஒப்புதலும்", 3200);
});

await step("usage", async () => {
  if (!(await p.locator('a[href="#/usage"]').count()) && DEV !== "phone") return;
  await go("usage");
  await cap("AI usage: what each answer cost, and the monthly budget", "AI பயன்பாடு: ஒவ்வொரு பதிலுக்கான செலவும் மாத வரம்பும்", 3000);
});

await step("settings", async () => {
  await go("settings");
  await cap("Settings: notifications on this phone or laptop, your alerts, approval devices…", "அமைப்புகள்: இந்தச் சாதனத்தில் அறிவிப்புகள், உங்கள் அலர்ட்கள், ஒப்புதல் சாதனங்கள்…", 2600);
  await scrollBy(DEV === "phone" ? 800 : 500); await wait(2000);
  await cap("…WhatsApp, two-step login, and a read-only connector for Claude & ChatGPT", "…WhatsApp, இரு-படி உள்நுழைவு, Claude & ChatGPT-க்கான படிக்க மட்டுமான இணைப்பு");
  await scrollBy(DEV === "phone" ? 1200 : 700); await wait(2400);
});

await step("bell", async () => {
  await p.evaluate(() => scrollTo({ top: 0, behavior: "smooth" })); await wait(600);
  await cap("The bell keeps every alert and entry update, also sent as a push notification", "மணியில் எல்லா அலர்ட்களும் பதிவு அறிவிப்புகளும் — புஷ் அறிவிப்பாகவும் வரும்");
  await tap(".bell:visible"); await wait(3400); await p.keyboard.press("Escape"); await wait(500);
});

// ---- end ----
await cap("", "");
await p.evaluate(([a, b, c]) => window.__card(a, b, c), ["AgentLayer", L("Nothing reaches Tally until an owner approves and signs it.", "உரிமையாளர் ஒப்புதல் தந்து கையொப்பமிடும் வரை எதுவும் Tally-க்குப் போகாது."),
  L("Works with TallyPrime", "TallyPrime-உடன் இயங்கும்")]);
await wait(3500);
await cdp.send("Page.stopScreencast"); await wait(300);
const end = frames.length ? frames[frames.length - 1][1] + 0.5 : 0;
// ffmpeg concat list: each frame shown until the next one arrives.
let list = "";
frames.forEach(([f, t], i) => { const next = i + 1 < frames.length ? frames[i + 1][1] : end; list += `file '${f}'\nduration ${Math.max(0.001, next - t).toFixed(4)}\n`; });
if (frames.length) list += `file '${frames[frames.length - 1][0]}'\n`;
writeFileSync(join(OUT, "frames.txt"), list);
console.log(JSON.stringify({ device: DEV, lang: LANG, frames: frames.length, seconds: Math.round((Date.now() - t0) / 1000), problems }));
await browser.close();
