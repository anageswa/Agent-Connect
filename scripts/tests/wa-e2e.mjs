// WhatsApp end to end, against a fresh demo started with the WA_* test settings
// and graphmock.mjs (see run-wa-tests.sh). Two linked phones: Rahul (owner)
// and Priya (accountant). Every step goes through the signed webhook, and taps
// use the real button/list ids the bot sent back.
// Usage: node wa-e2e.mjs <sent.jsonl>     (the bill step makes one Claude call)
import crypto from "crypto"; import fs from "fs";
const B = "http://127.0.0.1:8080", SENT = process.argv[2], PUBLIC = process.env.WEB_PUBLIC_URL || "http://127.0.0.1:8080";
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
function client() { let cookie = ""; return async (path, { method, body } = {}) => {
  const h = { "X-Requested-With": "agentlayer" }; if (cookie) h.cookie = cookie; if (body) h["Content-Type"] = "application/json";
  const r = await fetch(B + path, { method: method || (body ? "POST" : "GET"), headers: h, body: body ? JSON.stringify(body) : undefined });
  const sc = r.headers.get("set-cookie"); if (sc) cookie = sc.split(";")[0];
  const t = await r.text(); let j; try { j = JSON.parse(t); } catch { j = t; } return { status: r.status, body: j }; }; }

// ---- webhook & outbox helpers ----
let seq = 0;
async function hook(from, msg, secret = "test-app-secret") {
  const body = JSON.stringify({ object: "whatsapp_business_account", entry: [{ changes: [{ value: { messages: [{ id: "wa" + Date.now() + "-" + seq++, from, ...msg }] } }] }] });
  const sig = "sha256=" + crypto.createHmac("sha256", secret).update(body).digest("hex");
  return (await fetch(B + "/webhooks/whatsapp", { method: "POST", headers: { "Content-Type": "application/json", "X-Hub-Signature-256": sig }, body })).status;
}
const all = () => fs.readFileSync(SENT, "utf8").trim().split("\n").filter(Boolean).map((l) => JSON.parse(l));
const out = () => all().filter((m) => m.body);
const textOf = (m) => m.body.text?.body ?? m.body.interactive?.body?.text ?? m.body.document?.caption ?? JSON.stringify(m.body.template ?? "");
const idsOf = (m) => m.body.interactive?.action?.buttons?.map((b) => b.reply.id) ?? m.body.interactive?.action?.sections?.[0]?.rows?.map((r) => r.id) ?? [];
// Send a message and collect what the bot sends back to that phone (it replies asynchronously).
async function say(phone, msg, { wait = 1500, min = 1, max = 25000 } = {}) {
  const n = out().length;
  await hook(phone, typeof msg === "string" ? { type: "text", text: { body: msg } } : msg);
  const t0 = Date.now(); let got = [], last = 0;
  while (Date.now() - t0 < max) {
    await sleep(250);
    const fresh = out().slice(n).filter((m) => m.body.to === phone);
    if (fresh.length !== got.length) { got = fresh; last = Date.now(); }
    if (got.length >= min && Date.now() - last > wait) break;
  }
  return got;
}
const LIST = ["rep:", "menu:", "pack:", "bank:", "bx:", "rj:", "co:", "lang:", "qo:"]; // ids that come from list rows
const tap = (phone, id, title = "x") => {
  const kind = LIST.some((p) => id.startsWith(p)) ? "list_reply" : "button_reply";
  return say(phone, { type: "interactive", interactive: { type: kind, [kind]: { id, title } } });
};
const findId = (msgs, prefix) => msgs.flatMap(idsOf).find((i) => i.startsWith(prefix));
const joined = (msgs) => msgs.map(textOf).join("\n---\n");
const docs = (msgs) => msgs.filter((m) => m.body.type === "document").map((m) => m.body.document.filename);
async function waitFor(phone, pred, ms = 40000) { const t0 = Date.now(); while (Date.now() - t0 < ms) { const m = out().filter((x) => x.body.to === phone).find(pred); if (m) return m; await sleep(500); } return null; }

const RAHUL = "919800000001", PRIYA = "919800000002", STRANGER = "919800000099";
const owner = client(), acct = client();
await owner("/api/login", { body: { email: "rahul@acme.test", password: "demo-owner-pass" } });
await acct("/api/login", { body: { email: "priya@acme.test", password: "demo-accountant-pass" } });
const co = (await owner("/api/me")).body.companies[0].guid;

console.log("== linking");
(await hook(RAHUL, { type: "text", text: { body: "hi" } }, "wrong-secret")) === 401 ? ok("forged webhook signature rejected") : bad("signature");
let r = await say(STRANGER, "hi");
/isn't linked|लिंक|இணைக்கப்படவில்லை/.test(joined(r)) ? ok("unlinked number told to link; no data shared") : bad("unlinked " + joined(r));
for (const [c, phone] of [[owner, RAHUL], [acct, PRIYA]]) {
  const code = (await c("/api/whatsapp/link", { body: { phone: "+" + phone } })).body.code;
  r = await say(phone, "LINK " + code);
  /^✅/.test(textOf(r[0] || { body: {} })) && findId(r, "menu:") ? ok(`${phone === RAHUL ? "owner" : "accountant"} linked; reply offers the menu`) : bad("link " + joined(r));
}

console.log("== menu and roles");
r = await say(RAHUL, "menu");
let rows = r.flatMap(idsOf);
rows.includes("menu:approvals") && rows.includes("menu:cfo") ? ok(`owner menu: ${rows.length} options incl. Approvals`) : bad("owner menu " + rows);
/[஀-௿]/.test(textOf(r[0])) ? ok("menu in Tamil (Tamil-first for a bare command)") : bad("menu lang " + textOf(r[0]));
r = await say(PRIYA, "menu");
rows = r.flatMap(idsOf);
rows.includes("menu:entries") && !rows.includes("menu:approvals") ? ok("accountant menu has My entries, no Approvals") : bad("acct menu " + rows);

console.log("== language");
r = await tap(RAHUL, "lang:en");
/I'll reply in English/.test(joined(r)) ? ok("owner switched to English") : bad("lang " + joined(r));

console.log("== summary and reports (with Excel)");
r = await tap(RAHUL, "menu:summary");
/Bank & cash: ₹/.test(joined(r)) ? ok("summary: " + textOf(r[0]).split("\n").slice(1, 3).join(" · ")) : bad("summary " + joined(r));
for (const [id, re] of [["rep:bs", /Balance sheet/], ["rep:tb", /Trial balance/], ["rep:cf", /Cash flow/], ["rep:gst", /GST payable/], ["rep:stock", /Stock/]]) {
  r = await tap(RAHUL, id);
  re.test(joined(r)) && docs(r).some((d) => d.endsWith(".xlsx")) ? ok(`${id}: text + ${docs(r)[0]}`) : bad(id + " " + joined(r).slice(0, 200) + " docs=" + docs(r));
}
r = await tap(RAHUL, "rep:pnl");
/₹/.test(joined(r)) ? ok("P&L answered by the free rules tier") : bad("pnl " + joined(r));
r = await say(RAHUL, "GST last quarter");
/GST payable/.test(joined(r)) ? ok("typed report with a period: GST last quarter") : bad("typed gst " + joined(r));
const up = all().filter((m) => m.kind === "upload");
up.length >= 5 && up.every((u) => u.xlsx && u.auth === "Bearer test-access") ? ok(`${up.length} Excel files uploaded to WhatsApp with the access token`) : bad("uploads " + JSON.stringify(up.slice(0, 2)));

console.log("== CFO desk, close, packs, schedules");
r = await tap(RAHUL, "menu:cfo");
/CFO desk/.test(joined(r)) && docs(r).includes("cash-forecast-13-weeks.xlsx") ? ok("CFO desk + 13-week forecast in Excel") : bad("cfo " + joined(r).slice(0, 200));
r = await say(RAHUL, "close");
/Month-end close/.test(joined(r)) && findId(r, "pack:close") ? ok("month-end checklist with an Excel button") : bad("close " + joined(r));
r = await tap(RAHUL, "pack:mis:last");
docs(r).length === 1 && findId(r, "sched:mis") ? ok("MIS pack sent: " + docs(r)[0]) : bad("pack " + joined(r));
r = await tap(RAHUL, "sched:mis");
/1st of every month/.test(joined(r)) ? ok("MIS scheduled monthly to WhatsApp") : bad("sched " + joined(r));
r = await tap(RAHUL, "sched:mis");
/already scheduled/.test(joined(r)) ? ok("duplicate schedule refused") : bad("sched dup " + joined(r));
r = await tap(PRIYA, "sched:mis");
/role doesn't allow|भूमिका|பொறுப்பில்/.test(joined(r)) ? ok("accountant can't create schedules") : bad("acct sched " + joined(r));

console.log("== reminders with statement links");
r = await say(RAHUL, "reminders");
const link = joined(r).match(/https?:\/\/\S+\/s\/\S+/);
r.length >= 2 && link && link[0].startsWith(PUBLIC) ? ok(`${r.length - 1} forwardable reminders; statement link on ${PUBLIC}`) : bad("reminders " + joined(r).slice(0, 300));
if (link) { const page = await (await fetch(link[0].replace(PUBLIC, B))).text(); /<table/.test(page) ? ok("statement link opens the customer's statement") : bad("share page"); }

console.log("== drafting an entry, notifications, approval link, reject");
r = await say(PRIYA, "Paid 12,500 to Om Logistics from HDFC for freight");
let sub = findId(r, "dsub:");
sub && /Om Logistics/.test(joined(r)) ? ok("accountant's entry previewed with Submit/Cancel") : bad("preview " + joined(r));
r = await tap(RAHUL, sub);
/expired/.test(joined(r)) ? ok("someone else's Submit button doesn't work for the owner") : bad("foreign pending " + joined(r));
r = await tap(PRIYA, sub);
/Sent for approval|मंज़ूरी|ஒப்புதலுக்கு/.test(joined(r)) ? ok("draft sent for approval") : bad("submit " + joined(r));
r = await tap(PRIYA, sub);
/expired|समाप्त|காலாவதி/.test(joined(r)) ? ok("Submit works once only") : bad("resubmit " + joined(r));
const note = await waitFor(RAHUL, (m) => m.body.interactive?.type === "cta_url" && /Om Logistics/.test(textOf(m)));
note && note.body.interactive.action.parameters.url === PUBLIC + "/#/entries" ? ok("owner notified with a secure Review & approve link → " + note.body.interactive.action.parameters.url) : bad("owner notice " + JSON.stringify(note && note.body));
r = await say(RAHUL, "approvals");
const rj = findId(r, "rj:");
rj && r.some((m) => m.body.interactive?.type === "cta_url") ? ok("approvals list: approve by link, reject by list") : bad("approvals " + joined(r));
r = await tap(PRIYA, "rjy:" + rj.slice(3));
/role doesn't allow|भूमिका|பொறுப்பில்/.test(joined(r)) ? ok("accountant can't reject (forged button refused)") : bad("acct reject " + joined(r));
r = await tap(RAHUL, rj);
const yes = findId(r, "rjy:");
r = await tap(RAHUL, yes);
/Rejected/.test(joined(r)) ? ok("owner rejected after confirming") : bad("reject " + joined(r));
const rej = await waitFor(PRIYA, (m) => /✖️/.test(textOf(m)));
rej ? ok("accountant told it was rejected") : bad("rejected notice");

console.log("== approval in the app → posted notification on WhatsApp");
r = await say(PRIYA, "Paid 9,900 to Om Logistics from HDFC for loading");
await tap(PRIYA, findId(r, "dsub:"));
const pend = (await owner(`/api/drafts?company=${co}`)).body.find((d) => d.status === "pending" && d.voucher.entries.some((e) => Math.abs(e.amount) === 9900));
const kp = await crypto.webcrypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
const spki = Buffer.from(await crypto.webcrypto.subtle.exportKey("spki", kp.publicKey)).toString("base64");
await owner("/api/keys", { body: { spki, label: "Test laptop" } });
const pl = (await owner(`/api/drafts/${pend.id}/payload`, { body: { spki } })).body.payload;
const sig = Buffer.from(await crypto.webcrypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, kp.privateKey, new TextEncoder().encode(pl))).toString("base64");
(await owner(`/api/drafts/${pend.id}/approve`, { body: { signature: sig } })).body.status === "approved" ? ok("owner signed in the app") : bad("approve");
const posted = await waitFor(PRIYA, (m) => /✅ Posted in Tally|Tally में दर्ज|Tally-இல் பதிவானது/.test(textOf(m)) && /9,900/.test(textOf(m)), 60000);
posted ? ok("accountant told it was posted in Tally") : bad("posted notice");

console.log("== alerts (watches)");
r = await say(RAHUL, "remind me when I receive payment from Khan Hardware");
const wcr = findId(r, "wcr:");
wcr && /Khan Hardware/.test(joined(r)) && /Once only/.test(joined(r)) ? ok("alert read back for confirmation: " + textOf(r[0]).split("\n")[0]) : bad("alert readback " + joined(r));
r = await say(RAHUL, "send payment reminders");
!findId(r, "wcr:") ? ok("'send payment reminders' stays a dunning request, not an alert") : bad("dunning misrouted " + joined(r));
r = await tap(PRIYA, wcr);
/expired/.test(joined(r)) ? ok("someone else's Create alert button doesn't work") : bad("foreign wcr " + joined(r));
r = await tap(RAHUL, wcr);
/Alert saved/.test(joined(r)) ? ok("alert saved after confirming") : bad("alert save " + joined(r));
r = await say(RAHUL, "alert me if bank balance falls below 10 crore");
r = await tap(RAHUL, findId(r, "wcr:"));
/already true right now/.test(joined(r)) ? ok("condition already true is reported, and the alert waits for the next time") : bad("already-true " + joined(r));
r = await say(RAHUL, "alerts");
/Your alerts\* \(2\)/.test(joined(r)) && r.flatMap(idsOf).filter((i) => i.startsWith("wstop:")).length === 2 ? ok("alerts list with Stop choices") : bad("alerts list " + joined(r));
// a real receipt: drafted, approved with the device key, posted by the connector, synced back
r = await say(PRIYA, "Received 7,700 from Khan Hardware into HDFC");
await tap(PRIYA, findId(r, "dsub:"));
const rc = (await owner(`/api/drafts?company=${co}`)).body.find((d) => d.status === "pending" && d.voucher.entries.some((e) => Math.abs(e.amount) === 7700));
const rpl = (await owner(`/api/drafts/${rc.id}/payload`, { body: { spki } })).body.payload;
const rsig = Buffer.from(await crypto.webcrypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, kp.privateKey, new TextEncoder().encode(rpl))).toString("base64");
await owner(`/api/drafts/${rc.id}/approve`, { body: { signature: rsig } });
const fired = await waitFor(RAHUL, (m) => /🔔/.test(textOf(m)) && /Khan Hardware/.test(textOf(m)), 90000);
fired && /7,700/.test(textOf(fired)) ? ok("payment alert fired after the sync: " + textOf(fired).split("\n")[0]) : bad("alert didn't fire " + JSON.stringify(fired && fired.body));
const notes = (await owner(`/api/notifications?company=${co}`)).body;
notes.some((n) => /Khan Hardware/.test(n.body)) ? ok("in-app notification stored too") : bad("in-app note " + JSON.stringify(notes));
await sleep(45000); // at least two more sync + check cycles
const firedCount = out().filter((m) => m.body.to === RAHUL && /🔔/.test(textOf(m)) && /Khan Hardware/.test(textOf(m))).length;
firedCount === 1 ? ok("fired once only (no repeat on later syncs)") : bad("fired " + firedCount + " times");
r = await say(RAHUL, "alerts");
/\(1\)/.test(joined(r)) && !/Khan Hardware/.test(joined(r)) ? ok("the once-only alert switched itself off") : bad("after fire " + joined(r));
r = await say(RAHUL, "stop alert 1");
/Alert stopped/.test(joined(r)) ? ok("stop alert 1") : bad("stop " + joined(r));
r = await say(RAHUL, "alerts");
/no alerts/.test(joined(r)) ? ok("no alerts left") : bad("alerts empty " + joined(r));

console.log("== quotes → sales order");
const items = (await owner(`/api/items?company=${co}`)).body;
const item = (items[0] && (items[0].name || items[0].item)) || "";
r = await say(PRIYA, `quote Khan Hardware 4 ${item} @ 450`);
const qc = findId(r, "qc:");
qc && /Khan Hardware/.test(joined(r)) ? ok(`quote previewed for Khan Hardware: 4 × ${item}`) : bad("quote preview " + joined(r));
r = await tap(PRIYA, qc);
const qo = findId(r, "qo:");
/QT\//.test(joined(r)) && qo ? ok("quotation created: " + (joined(r).match(/QT\/\S+/) || [""])[0]) : bad("quote create " + joined(r));
r = await tap(PRIYA, qo);
/Sales order/.test(joined(r)) ? ok("turned into a sales order draft") : bad("order " + joined(r));
r = await say(PRIYA, "quotes");
/No open quotations|open quotations/.test(joined(r)) ? ok("quotes list works") : bad("quotes " + joined(r));

console.log("== bank statement file");
r = await say(PRIYA, { type: "document", document: { id: "stmt1", mime_type: "text/csv", filename: "statement.csv" } });
const pick = findId(r, "bank:");
if (pick) r = await tap(PRIYA, pick);
/Bank reconciliation/.test(joined(r)) ? ok("statement read and reconciled: " + joined(r).split("\n").slice(1, 4).join(" · ")) : bad("statement " + joined(r));
const bx = findId(r, "bx:");
if (bx) { const p2 = await tap(PRIYA, bx); findId(p2, "dsub:") || /couldn't prepare|तैयार नहीं|தயாரிக்க முடியவில்லை/.test(joined(p2)) ? ok("missing line → draft preview") : bad("bx " + joined(p2)); }

console.log("== bill photo (one Claude vision call)");
r = await say(PRIYA, { type: "image", image: { id: "bill1", mime_type: "image/png" } }, { max: 90000, wait: 2500 });
findId(r, "dsub:") && /Ganesh Packaging/.test(joined(r)) ? ok("bill photo → purchase entry preview (Ganesh Packaging)") : bad("bill " + joined(r).slice(0, 300));

console.log("== audit, entries, settings, unsupported");
r = await say(PRIYA, "audit");
/Audit trail|ऑडिट|தணிக்கை/.test(joined(r)) && /channel|whatsapp|draft/i.test(joined(r)) ? ok("audit trail") : bad("audit " + joined(r));
r = await say(PRIYA, "status");
/recent entries|हाल की|சமீபத்திய/.test(joined(r)) ? ok("my entries with statuses") : bad("entries " + joined(r));
r = await say(RAHUL, "settings");
r.flatMap(idsOf).some((i) => i.startsWith("co:")) ? ok("settings: language and company choices") : bad("settings " + joined(r));
r = await say(RAHUL, { type: "sticker", sticker: { id: "s1" } });
/menu/i.test(joined(r)) ? ok("unsupported message types get a helpful reply") : bad("sticker " + joined(r));

console.log(`    ${out().length} messages and ${all().filter((m) => m.kind === "upload").length} documents went through the mock Graph API`);
