// Push notifications end to end, against a fresh demo started with
// WEB_PUSH_TEST_ORIGIN=http://127.0.0.1:19901 (see run-push-tests.sh).
// A mock push service records what the server sends; this test plays the
// browser: it decrypts each message (RFC 8291) and checks the VAPID signature.
import http from "node:http";
import crypto from "node:crypto";

const B = "http://127.0.0.1:8080", PUSH = "http://127.0.0.1:19901";
const ok = (m) => console.log("  \x1b[32mPASS\x1b[0m " + m), bad = (m) => { console.log("  \x1b[31mFAIL\x1b[0m " + m); process.exitCode = 1; };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const b64u = (b) => Buffer.from(b).toString("base64url");

// ---- mock push service ----
const got = [];
const srv = http.createServer((req, res) => {
  const chunks = [];
  req.on("data", (c) => chunks.push(c));
  req.on("end", () => {
    got.push({ path: req.url, headers: req.headers, body: Buffer.concat(chunks) });
    res.writeHead(req.url === "/push/gone" ? 410 : 201).end();
  });
});
await new Promise((r) => srv.listen(19901, "127.0.0.1", r));

// ---- a browser's push subscription ----
function device(name) {
  const ua = crypto.createECDH("prime256v1"); ua.generateKeys();
  const auth = crypto.randomBytes(16);
  return { name, ua, auth, endpoint: `${PUSH}/push/${name}`, keys: { p256dh: b64u(ua.getPublicKey()), auth: b64u(auth) } };
}
const hmac = (k, d) => crypto.createHmac("sha256", k).update(d).digest();
function decrypt(dev, body) {
  const salt = body.subarray(0, 16), rs = body.readUInt32BE(16), idlen = body[20];
  const asPub = body.subarray(21, 21 + idlen), ct = body.subarray(21 + idlen);
  if (rs !== 4096) throw new Error("rs " + rs);
  const shared = dev.ua.computeSecret(asPub);
  const info = Buffer.concat([Buffer.from("WebPush: info\0"), dev.ua.getPublicKey(), asPub, Buffer.from([1])]);
  const prk = hmac(salt, hmac(hmac(dev.auth, shared), info));
  const cek = hmac(prk, Buffer.from("Content-Encoding: aes128gcm\0\x01", "latin1")).subarray(0, 16);
  const nonce = hmac(prk, Buffer.from("Content-Encoding: nonce\0\x01", "latin1")).subarray(0, 12);
  const d = crypto.createDecipheriv("aes-128-gcm", cek, nonce); d.setAuthTag(ct.subarray(-16));
  const pt = Buffer.concat([d.update(ct.subarray(0, -16)), d.final()]);
  if (pt[pt.length - 1] !== 2) throw new Error("no record delimiter");
  return JSON.parse(pt.subarray(0, -1).toString("utf8"));
}
function vapidOK(h, serverKey) {
  const m = /^vapid t=([^,]+), k=(.+)$/.exec(h.authorization || "");
  if (!m || m[2] !== serverKey) return false;
  const [hd, cl, sg] = m[1].split(".");
  const claims = JSON.parse(Buffer.from(cl, "base64url"));
  if (claims.aud !== PUSH || claims.exp * 1000 > Date.now() + 24 * 3600e3 || !/^(mailto:|https?:)/.test(claims.sub || "") && !/^mailto:/.test(claims.sub)) return false;
  const raw = Buffer.from(serverKey, "base64url");
  const key = crypto.createPublicKey({ key: { kty: "EC", crv: "P-256", x: b64u(raw.subarray(1, 33)), y: b64u(raw.subarray(33, 65)) }, format: "jwk" });
  return crypto.verify("sha256", Buffer.from(hd + "." + cl), { key, dsaEncoding: "ieee-p1363" }, Buffer.from(sg, "base64url"));
}
const sentTo = (dev) => got.filter((g) => g.path === `/push/${dev.name}`);
async function waitPush(dev, pred, ms = 90000) {
  const t0 = Date.now();
  while (Date.now() - t0 < ms) {
    for (const g of sentTo(dev)) { const m = decrypt(dev, g.body); if (pred(m)) return { m, g }; }
    await sleep(1000);
  }
  return null;
}

// ---- app clients ----
function client() {
  let cookie = "";
  return async (path, { method = "GET", body } = {}) => {
    const h = { "X-Requested-With": "agentlayer" }; if (cookie) h.cookie = cookie; if (body) h["Content-Type"] = "application/json";
    const r = await fetch(B + path, { method, headers: h, body: body ? JSON.stringify(body) : undefined });
    const sc = r.headers.get("set-cookie"); if (sc) cookie = sc.split(";")[0];
    const t = await r.text(); let j; try { j = JSON.parse(t); } catch { j = t; }
    return { status: r.status, body: j };
  };
}
const owner = client(), acct = client();
await owner("/api/login", { method: "POST", body: { email: "rahul@acme.test", password: "demo-owner-pass" } });
await acct("/api/login", { method: "POST", body: { email: "priya@acme.test", password: "demo-accountant-pass" } });
const me = (await owner("/api/me")).body, co = me.companies[0].guid;

try {
  console.log("== subscribe");
  const k = (await owner("/api/push/key")).body;
  k.enabled && Buffer.from(k.key, "base64url").length === 65 ? ok("server publishes its VAPID key") : bad("key " + JSON.stringify(k));
  const phone = device("rahul-phone"), stale = device("gone"), laptop = device("priya-laptop");
  let r = await owner("/api/push/subscribe", { method: "POST", body: { endpoint: "https://evil.example/push/1", keys: phone.keys } });
  r.status === 400 ? ok("unknown push host refused (no requests to arbitrary servers)") : bad("evil endpoint " + r.status);
  r = await owner("/api/push/subscribe", { method: "POST", body: { endpoint: phone.endpoint, keys: { p256dh: "AAAA", auth: phone.keys.auth } } });
  r.status === 400 ? ok("malformed browser key refused") : bad("bad key " + r.status);
  for (const [c, d, lang] of [[owner, phone, "ta"], [owner, stale, "en"], [acct, laptop, "en"]]) {
    r = await c("/api/push/subscribe", { method: "POST", body: { endpoint: d.endpoint, keys: d.keys, lang, label: d.name } });
    if (r.status !== 200) bad("subscribe " + d.name + " " + JSON.stringify(r.body));
  }
  ok("three devices subscribed (owner: phone + one stale, accountant: laptop)");

  console.log("== test notification");
  r = await owner("/api/push/test", { method: "POST" });
  r.status === 200 && r.body.sent === 1 ? ok("test sent to 1 device (the stale one answered 410)") : bad("test " + JSON.stringify(r.body));
  const t = await waitPush(phone, (m) => m.tag === "test", 5000);
  t && /அறிவிப்புகள்/.test(t.m.body) && t.m.url === "/#/settings" ? ok("decrypted on the phone, in its language (Tamil): " + t.m.body.slice(0, 40) + "…") : bad("test push " + JSON.stringify(t && t.m));
  t && vapidOK(t.g.headers, k.key) ? ok("VAPID signature verifies with the server's public key; audience is the push service") : bad("vapid " + (t && t.g.headers.authorization));
  t && t.g.headers["content-encoding"] === "aes128gcm" && Number(t.g.headers.ttl) > 0 && t.g.headers.urgency === "high" ? ok("aes128gcm body, TTL and urgency headers set") : bad("headers " + JSON.stringify(t && t.g.headers));
  const before = sentTo(stale).length;
  await owner("/api/push/test", { method: "POST" });
  await sleep(500);
  sentTo(stale).length === before ? ok("stale device removed after 410: not tried again") : bad("stale retried");
  r = await acct("/api/push/test", { method: "POST" });
  r.body.sent === 1 && (await waitPush(laptop, (m) => m.tag === "test" && /Notifications are on/.test(m.body), 5000)) ? ok("accountant's test only reaches their own laptop, in English") : bad("acct test " + JSON.stringify(r.body));

  console.log("== entry updates");
  const watch = await owner("/api/watches", { method: "POST", body: { company: co, rule: { kind: "payment_received", party: "Khan Hardware", repeat: "once" }, lang: "en" } });
  watch.status === 200 ? ok("payment alert created for Khan Hardware") : bad("watch " + JSON.stringify(watch.body));
  const v = { type: "Receipt", date: me.today, party: "Khan Hardware", narration: "Received 6400 from Khan Hardware", entries: [{ ledger: "HDFC Bank Current A/c", amount: -6400 }, { ledger: "Khan Hardware", amount: 6400 }] };
  const dr = (await acct("/api/drafts", { method: "POST", body: { company: co, text: v.narration, method: "rules", voucher: v } })).body;
  const pend = await waitPush(phone, (m) => m.tag === "draft-" + dr.id);
  pend && /ஒப்புதல்/.test(pend.m.body) && /6,400/.test(pend.m.body) && pend.m.url === "/#/entries" && !/\*/.test(pend.m.body) ? ok("owner's phone: new entry needs approval (Tamil, opens Entries)") : bad("pending push " + JSON.stringify(pend && pend.m));
  sentTo(laptop).every((g) => decrypt(laptop, g.body).tag !== "draft-" + dr.id) ? ok("the drafter isn't told about their own draft") : bad("drafter got pending");
  let notes = (await owner(`/api/notifications?company=${co}&all=1`)).body;
  notes.some((n) => n.kind === "entry" && !n.read && n.url === "/#/entries" && /6,400/.test(n.body)) ? ok("also in the owner's bell, unread") : bad("bell " + JSON.stringify(notes.slice(0, 2)));
  (await owner(`/api/notifications?company=${co}`)).body.every((n) => n.kind === "alert") ? ok("dashboard card still shows alerts only") : bad("banner kinds");

  // approve with a device key: posted -> accountant; the receipt fires the alert -> owner
  const kp = await crypto.webcrypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
  const spki = Buffer.from(await crypto.webcrypto.subtle.exportKey("spki", kp.publicKey)).toString("base64");
  await owner("/api/keys", { method: "POST", body: { spki, label: "Test phone" } });
  const { payload } = (await owner(`/api/drafts/${dr.id}/payload`, { method: "POST", body: { spki } })).body;
  const sig = Buffer.from(await crypto.webcrypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, kp.privateKey, new TextEncoder().encode(payload))).toString("base64");
  r = await owner(`/api/drafts/${dr.id}/approve`, { method: "POST", body: { signature: sig } });
  r.status === 200 ? ok("owner signed and approved") : bad("approve " + JSON.stringify(r.body));
  const posted = await waitPush(laptop, (m) => m.tag === "draft-" + dr.id && /Posted in Tally/.test(m.body));
  posted ? ok("accountant's laptop: posted in Tally") : bad("posted push");
  const alert = await waitPush(phone, (m) => /^alert-/.test(m.tag || "") && /Khan Hardware/.test(m.body));
  alert && /6,400/.test(alert.m.body) && /அலர்ட்/.test(alert.m.title) && /பணம் வந்தது/.test(alert.m.body) ? ok("owner's phone: alert fired, all in the phone's language — " + alert.m.body.split("\n")[0]) : bad("alert push " + JSON.stringify(alert && alert.m));
  alert && alert.g.headers.topic && /^[A-Za-z0-9_-]{1,32}$/.test(alert.g.headers.topic) ? ok("Topic header lets a newer message replace an undelivered one") : bad("topic " + (alert && alert.g.headers.topic));

  console.log("== read state, sign-out, shared browsers");
  await owner("/api/notifications/read", { method: "POST", body: { all: true, company: co } });
  notes = (await owner(`/api/notifications?company=${co}&all=1`)).body;
  notes.length && notes.every((n) => n.read) ? ok("mark all read") : bad("read all");
  // the same browser now signs in as the accountant: it leaves the owner's account
  r = await acct("/api/push/subscribe", { method: "POST", body: { endpoint: phone.endpoint, keys: phone.keys, lang: "en" } });
  r = await owner("/api/push/test", { method: "POST" });
  r.status === 404 ? ok("a browser that switches account stops getting the previous account's notifications") : bad("release " + r.status + JSON.stringify(r.body));
  await acct("/api/push/unsubscribe", { method: "POST", body: { endpoint: phone.endpoint } });
  await acct("/api/push/unsubscribe", { method: "POST", body: { endpoint: laptop.endpoint } });
  r = await acct("/api/push/test", { method: "POST" });
  r.status === 404 ? ok("unsubscribe removes the device") : bad("unsub " + r.status);
} finally {
  srv.close();
}
