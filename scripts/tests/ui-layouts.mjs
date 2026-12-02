// Every screen on phone (light + dark), iPad portrait, iPad landscape and laptop, in Tamil,
// against a running demo. Fails on page/console errors, sideways scrolling, Esc, the / shortcut
// and missing loading placeholders. Usage: node scripts/tests/ui-layouts.mjs <screenshot-dir> [phone,ipad,...]
import { createRequire } from "module";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
import { mkdtempSync } from "fs"; import { tmpdir } from "os"; import { join } from "path";
const OUT = process.argv[2] || mkdtempSync(join(tmpdir(), "ui-layouts-")), B = "http://127.0.0.1:8080"; // screenshots go to a temp folder unless one is given
const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true });
const devices = {
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 },
  ipad: { viewport: { width: 820, height: 1180 }, isMobile: true, hasTouch: true, deviceScaleFactor: 1 },
  ipadland: { viewport: { width: 1180, height: 820 }, isMobile: true, hasTouch: true, deviceScaleFactor: 1 },
  laptop: { viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1 },
};
const only = process.argv[3] ? process.argv[3].split(",") : Object.keys(devices);
const report = [];
for (const name of only) {
  for (const dark of name === "phone" ? [false, true] : [false]) {
    const ctx = await browser.newContext({ ...devices[name], colorScheme: dark ? "dark" : "light" });
    await ctx.addInitScript(() => { try { localStorage.setItem("ui-lang", "ta"); localStorage.setItem("lang", "ta"); } catch {} });
    const p = await ctx.newPage(); const errs = []; p.on("pageerror", (e) => errs.push(e.message)); p.on("console", (m) => { if (m.type() === "error" && !/401/.test(m.text())) errs.push(m.text().slice(0, 140)); });
    const tag = name + (dark ? "-dark" : "");
    await p.goto(B + "/"); await p.waitForTimeout(300); await p.screenshot({ path: `${OUT}/${tag}-0login.png` });
    await p.fill("input[type=email]", "rahul@acme.test"); await p.fill("input[type=password]", "demo-owner-pass");
    await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi"); await p.waitForTimeout(600);
    const wide = [];
    const vw = devices[name].viewport.width;
    const check = async (pg) => { const w = await p.evaluate(() => Math.max(window.innerWidth, document.documentElement.scrollWidth)); if (w > vw + 1) wide.push(pg + "(" + w + "px)");
      const big = await p.evaluate(() => [...document.querySelectorAll("svg.ico")].filter((x) => x.getBoundingClientRect().width > 40).length); if (big) errs.push(pg + ": " + big + " icon(s) drawn oversized"); };
    await p.screenshot({ path: `${OUT}/${tag}-1dashboard.png` }); await check("dashboard");
    await p.goto(B + "/#/ask"); await p.waitForSelector(".composer input"); await p.waitForTimeout(300);
    await p.screenshot({ path: `${OUT}/${tag}-2ask.png` }); await check("ask-empty");
    for (const qq of ["எவ்வளவு பாக்கி இருக்கு?", "இந்த மாதம் விற்பனை எவ்வளவு?"]) {
      const n = await p.locator(".msg.bot:not(.thinking)").count();
      await p.fill(".composer input", qq); await p.press(".composer input", "Enter");
      await p.waitForFunction((k) => document.querySelectorAll(".msg.bot:not(.thinking)").length > k, n, { timeout: 60000 });
    }
    await p.waitForTimeout(900); await p.screenshot({ path: `${OUT}/${tag}-3answers.png` }); await check("ask-answers");
    for (const [r, n] of [["entries", "4entries"], ["reports", "5reports"], ["cfo", "6cfo"], ["settings", "7settings"], ["bankrec", "7bankrec"], ["quotes", "7quotes"], ["packs", "7packs"], ["reminders", "7reminders"], ["audit", "7audit"]]) {
      await p.goto(B + "/#/" + r); await p.waitForTimeout(1300); await p.screenshot({ path: `${OUT}/${tag}-${n}.png` }); await check(r); }
    await p.goto(B + "/#/reports"); await p.waitForTimeout(800); await p.locator(".tabs button").last().scrollIntoViewIfNeeded(); await p.evaluate(() => [...document.querySelectorAll(".tabs button")].find((b) => /Ledger statement|லெட்ஜர்|கணக்கு அறிக்கை/.test(b.textContent))?.click()); await p.waitForTimeout(800); await p.evaluate(() => scrollTo(0, 0)); await check("reports-ledger"); await p.evaluate(() => document.querySelector(".tabs button")?.click()); await p.waitForTimeout(500);
    if (name === "phone" && !dark) { await p.click(".tabbar button"); await p.waitForTimeout(400); await p.screenshot({ path: `${OUT}/${tag}-8more.png` });
      await p.keyboard.press("Escape"); await p.waitForTimeout(200); if (await p.locator(".sheet").count()) errs.push("Esc did not close the sheet"); }
    if (name === "laptop") { await p.goto(B + "/#/dashboard"); await p.waitForSelector(".kpis .kpi"); await p.keyboard.press("/"); await p.waitForTimeout(600);
      if (!(await p.evaluate(() => location.hash === "#/ask" && document.activeElement && document.activeElement.closest(".composer")))) errs.push("/ shortcut did not open Ask");
      await p.route("**/api/reports/**", async (r) => { await new Promise((ok) => setTimeout(ok, 1200)); await r.continue(); });
      await p.evaluate(() => { location.hash = "#/reports"; }); await p.waitForTimeout(300);
      if (!(await p.locator(".sk").count())) errs.push("no skeleton while loading"); else await p.screenshot({ path: `${OUT}/laptop-9skeleton.png` }); }
    report.push(`${tag}: errors=${errs.length} ${JSON.stringify(errs)} sideways-scroll=${wide.join(",") || "none"}`);
    await ctx.close();
  }
}
console.log(report.join("\n")); if (report.some((r) => !/errors=0 \[\] sideways-scroll=none/.test(r))) process.exitCode = 1; await browser.close();
