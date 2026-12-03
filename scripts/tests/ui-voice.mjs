// Voice input end to end: Chrome's fake microphone plays a recorded clip, the
// page records it, the server forwards it to the speech service (WEB_STT_URL),
// and the text lands in the box for the user to check. Needs the demo running
// with WEB_STT_URL set (scripts/stt-dev.py works).
// Usage: node scripts/tests/ui-voice.mjs <clips-dir with en.wav ta.wav hi.wav draft.wav> [screenshot-dir]
import { createRequire } from "module";
const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_CORE || "/opt/homebrew/lib/node_modules/rea-agents/node_modules/playwright-core");
const B = "http://127.0.0.1:8080", CLIPS = process.argv[2], OUT = process.argv[3];
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const errors = [];

async function withClip(clip, lang, fn, opts = {}) {
  const browser = await chromium.launch({ executablePath: process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: true,
    args: ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream", `--use-file-for-fake-audio-capture=${CLIPS}/${clip}.wav%noloop`] });
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 900 }, permissions: ["microphone"], ...opts });
  await ctx.addInitScript((l) => { try { localStorage.setItem("ui-lang", l); localStorage.setItem("lang", l); } catch {} }, lang);
  const p = await ctx.newPage(); p.on("pageerror", (e) => errors.push(e.message));
  await p.goto(B + "/"); await p.fill("input[type=email]", "priya@acme.test"); await p.fill("input[type=password]", "demo-accountant-pass");
  await p.click("button[type=submit]"); await p.waitForSelector(".kpis .kpi");
  try { await fn(p); } finally { await browser.close(); }
}
async function speak(p, field, secs) {
  await p.click(`${field} ~ .btn.mic, ${field} + .btn.mic, .btn.mic`);
  await p.waitForSelector(".btn.mic.on", { timeout: 5000 });
  await p.waitForTimeout(secs * 1000);
  await p.click(".btn.mic.on");
  await p.waitForFunction((f) => document.querySelector(f).value.trim().length > 0, field, { timeout: 60000 });
  return p.inputValue(field);
}

console.log("server speech service");
await withClip("en", "en", async (p) => {
  const me = await p.evaluate(() => S.me.voice);
  me === "server" ? ok("server reports voice mode \"server\"") : bad("voice mode " + me);
  await p.goto(B + "/#/ask"); await p.waitForSelector(".composer input");
  const t = await speak(p, ".composer input", 4);
  /sharma traders/i.test(t) && /owe/i.test(t) ? ok(`English question heard: "${t}"`) : bad("heard " + JSON.stringify(t));
  (await p.locator(".msg.user").count()) === 0 ? ok("not sent until the user presses Ask") : bad("sent automatically");
  (await p.locator(".mic-status").innerText()).includes("Check the text") ? ok("asks the user to check the text") : bad("status " + await p.locator(".mic-status").innerText());
  if (OUT) await p.screenshot({ path: OUT + "/voice-en.png" });
  const r = await p.evaluate(async () => { const fd = new FormData(); fd.append("audio", new Blob(["<html>not audio</html>"], { type: "audio/webm" }), "x");
    return (await fetch("/api/voice/transcribe", { method: "POST", body: fd, headers: { "X-Requested-With": "agentlayer" } })).status; });
  r === 415 ? ok("a non-audio upload is refused (415)") : bad("non-audio " + r);
});
await withClip("ta", "ta", async (p) => {
  await p.goto(B + "/#/ask"); await p.waitForSelector(".composer input");
  const t = await speak(p, ".composer input", 5);
  /[஀-௿]/.test(t) ? ok(`Tamil question heard in Tamil script: "${t}"`) : bad("heard " + JSON.stringify(t));
  if (OUT) await p.screenshot({ path: OUT + "/voice-ta.png" });
});
await withClip("hi", "hi", async (p) => {
  await p.goto(B + "/#/ask"); await p.waitForSelector(".composer input");
  const t = await speak(p, ".composer input", 4);
  /[ऀ-ॿ]/.test(t) ? ok(`Hindi question heard in Devanagari: "${t}"`) : bad("heard " + JSON.stringify(t));
});
await withClip("draft", "en", async (p) => {
  await p.goto(B + "/#/entries"); await p.waitForSelector("textarea");
  const t = await speak(p, "textarea", 5);
  /om logistics/i.test(t) && /12[,.]?500|twelve thousand five hundred/i.test(t) ? ok(`entry dictated: "${t}"`) : bad("heard " + JSON.stringify(t));
  await p.locator("textarea").evaluate((x) => x.closest(".card").querySelector("button.primary").click());
  await p.waitForSelector(".vedit, .note", { timeout: 60000 });
  const party = await p.locator('.vedit [aria-label="Party"]').inputValue().catch(() => "");
  party === "Om Logistics" ? ok("the dictated entry previews against Om Logistics") : bad("party " + party);
  if (OUT) await p.screenshot({ path: OUT + "/voice-draft.png" });
}, { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 });

errors.length ? bad("page errors: " + errors.join(" | ")) : ok("no page errors");
