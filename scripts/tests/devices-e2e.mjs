// Approval devices end to end, against a fresh demo (scripts/demo.sh).
// Device A = Rahul's primary key (pinned on the "Tally PC" by the demo).
// Device B = his phone, added from A. The real connector posts B's approval
// because the payload carries A's endorsement; it never pins B.
import crypto from "crypto";
const B = "http://127.0.0.1:8080";
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
function client() { let cookie = ""; return async (path, { method, body } = {}) => {
  const h = { "X-Requested-With": "agentlayer" }; if (cookie) h.cookie = cookie; if (body) h["Content-Type"] = "application/json";
  const r = await fetch(B + path, { method: method || (body ? "POST" : "GET"), headers: h, body: body ? JSON.stringify(body) : undefined });
  const sc = r.headers.get("set-cookie"); if (sc) cookie = sc.split(";")[0];
  const t = await r.text(); let j; try { j = JSON.parse(t); } catch { j = t; } return { status: r.status, body: j }; }; }
const b64 = (b) => Buffer.from(b).toString("base64");
async function device(label) {
  const kp = await crypto.webcrypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
  return { label, kp, spki: b64(await crypto.webcrypto.subtle.exportKey("spki", kp.publicKey)) };
}
const sign = async (dev, text) => b64(await crypto.webcrypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, dev.kp.privateKey, new TextEncoder().encode(text)));

const owner = client(), acct = client();
await owner("/api/login", { body: { email: "rahul@acme.test", password: "demo-owner-pass" } });
await acct("/api/login", { body: { email: "priya@acme.test", password: "demo-accountant-pass" } });
const co = (await owner("/api/me")).body.companies[0].guid;
const A = await device("Laptop"), Ph = await device("Phone"), C = await device("Tablet");
const draft = async (text, amt) => (await acct("/api/drafts", { body: { company: co, text, method: "rules",
  voucher: { type: "Payment", date: new Date().toISOString().slice(0, 10), party: "Om Logistics", narration: text,
    entries: [{ ledger: "Om Logistics", amount: -amt }, { ledger: "HDFC Bank Current A/c", amount: amt }] } } })).body.id;
async function approveWith(dev, id) {
  const p = await owner(`/api/drafts/${id}/payload`, { body: { spki: dev.spki } });
  if (p.status !== 200) return p;
  return owner(`/api/drafts/${id}/approve`, { body: { signature: await sign(dev, p.body.payload) } });
}
async function waitDone(id) { for (let i = 0; i < 40; i++) { const d = (await owner(`/api/drafts?company=${co}`)).body.find((x) => x.id === id); if (d.status !== "approved") return d; await sleep(1000); } }

console.log("== register devices");
let r = await owner("/api/keys", { body: { spki: A.spki, label: A.label } });
r.body.status === "active" && r.body.is_primary ? ok("first device becomes the primary (pinned) key") : bad("primary " + JSON.stringify(r.body));
r = await owner("/api/keys", { body: { spki: Ph.spki, label: Ph.label } });
const phoneKid = r.body.key_id;
r.body.status === "pending" && !r.body.is_primary ? ok("second device waits for approval") : bad("pending " + JSON.stringify(r.body));
r = await owner("/api/keys", { body: { spki: A.spki, label: A.label } });
r.body.status === "active" ? ok("re-registering is idempotent") : bad("idempotent");
r = await acct("/api/keys", { body: { spki: C.spki, label: "x" } });
r.status === 403 ? ok("accountants can't register approval devices") : bad("acct key " + r.status);

console.log("== a waiting device can't approve");
let id1 = await draft("Freight Nov (device test 1)", 1111);
r = await approveWith(Ph, id1);
r.status === 409 && /waiting/.test(JSON.stringify(r.body)) ? ok("waiting device refused, with instructions") : bad("waiting " + JSON.stringify(r.body));

console.log("== only the primary can add a device");
r = await owner(`/api/devices/${phoneKid}/endorse-payload`, { body: { endorser_spki: C.spki } });
r.status === 409 ? ok("unknown device can't endorse") : bad("C endorse " + r.status);
r = await owner(`/api/devices/${phoneKid}/endorse-payload`, { body: { endorser_spki: A.spki } });
const ep = r.body.payload;
r = await owner(`/api/devices/${phoneKid}/endorse`, { body: { endorser_spki: A.spki, signature: await sign(C, ep) } });
r.status === 409 ? ok("endorsement signed by the wrong key is rejected") : bad("forged endorse " + r.status);
r = await owner(`/api/devices/${phoneKid}/endorse`, { body: { endorser_spki: A.spki, signature: await sign(A, ep) } });
r.body.status === "active" ? ok("primary device added the phone") : bad("endorse " + JSON.stringify(r.body));
await owner("/api/keys", { body: { spki: C.spki, label: C.label } });
const ck = (await owner("/api/devices")).body.find((x) => x.label === "Tablet").key_id;
r = await owner(`/api/devices/${ck}/endorse-payload`, { body: { endorser_spki: Ph.spki } });
r.status === 409 ? ok("an added device can't add further devices (one level only)") : bad("chain " + r.status);

console.log("== the phone approves; the Tally PC verifies the endorsement and posts");
r = await approveWith(Ph, id1);
r.body.status === "approved" ? ok("phone signed the approval") : bad("phone approve " + JSON.stringify(r.body));
let d = await waitDone(id1);
d && d.status === "posted" ? ok("connector posted it (trusts only the laptop key, accepted the phone via endorsement)") : bad("post " + JSON.stringify(d && [d.status, d.tally_result]));
let id2 = await draft("Freight Nov (device test 2)", 2222);
r = await approveWith(A, id2); d = await waitDone(id2);
d && d.status === "posted" ? ok("primary device still approves directly") : bad("primary post " + JSON.stringify(d && [d.status, d.tally_result]));

console.log("== removing a device");
let id3 = await draft("Freight Nov (device test 3)", 3333);
r = await owner(`/api/devices/${phoneKid}/revoke`, { method: "POST" });
r.body.status === "revoked" ? ok("phone removed") : bad("revoke " + JSON.stringify(r.body));
r = await approveWith(Ph, id3);
r.status === 409 ? ok("removed phone can no longer approve") : bad("revoked approve " + JSON.stringify(r.body));
const devs = (await owner("/api/devices")).body.map((x) => x.label + ":" + x.status).join(", ");
console.log("    devices now: " + devs);
const audit = (await owner("/api/audit")).body.events.map((e) => e.action).filter((a) => a.startsWith("approver_")).join(", ");
/approver_device_requested/.test(audit) && /approver_device_added/.test(audit) && /approver_device_revoked/.test(audit) ? ok("audit trail records request, add and removal") : bad("audit " + audit);
