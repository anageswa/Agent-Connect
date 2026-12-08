// App-shell service worker. Financial data (/api, /s, /mcp) is never cached.
// It also shows push notifications (alerts, entry updates); their content is
// end-to-end encrypted to this browser and never stored here.
const SHELL = "al-shell-v10";
const FILES = ["/", "/i18n-ml-ar.js", "/i18n.js", "/app.js", "/app.css", "/manifest.webmanifest", "/icon.svg", "/icon-192.png", "/badge-96.png", "/fonts/inter-latin.woff2", "/fonts/noto-sans-tamil-tamil.woff2"];
self.addEventListener("install", (e) => e.waitUntil(caches.open(SHELL).then((c) => c.addAll(FILES)).then(() => self.skipWaiting())));
self.addEventListener("activate", (e) => e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => k !== SHELL).map((k) => caches.delete(k)))).then(() => self.clients.claim())));
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== "GET" || u.origin !== location.origin || /^\/(api|s|mcp|webhooks)\b/.test(u.pathname)) return;
  e.respondWith(fetch(e.request).then((r) => { const copy = r.clone(); caches.open(SHELL).then((c) => c.put(e.request, copy)); return r; }).catch(() => caches.match(e.request)));
});

// Only screens of this app may be opened from a notification.
const safeURL = (u) => (typeof u === "string" && /^\/#\/[a-z]{1,20}$/.test(u) ? u : "/");

self.addEventListener("push", (e) => {
  let m = {};
  try { m = e.data ? e.data.json() : {}; } catch { m = { body: e.data ? e.data.text() : "" }; }
  const show = self.registration.showNotification(String(m.title || "AgentLayer").slice(0, 80), {
    body: String(m.body || "").slice(0, 1200), icon: "/icon-192.png", badge: "/badge-96.png",
    tag: m.tag ? String(m.tag).slice(0, 64) : undefined, renotify: !!m.tag, timestamp: Date.now(), data: { url: safeURL(m.url) },
  });
  // Tell open windows so the bell updates without a reload.
  const ping = self.clients.matchAll({ type: "window" }).then((cs) => cs.forEach((c) => c.postMessage({ type: "notification" })));
  e.waitUntil(Promise.all([show, ping]));
});

self.addEventListener("notificationclick", (e) => {
  e.notification.close();
  const url = safeURL(e.notification.data && e.notification.data.url);
  e.waitUntil(self.clients.matchAll({ type: "window", includeUncontrolled: true }).then((cs) => {
    const c = cs.find((x) => new URL(x.url).origin === location.origin);
    if (c) { c.postMessage({ type: "open", url }); return c.focus(); }
    return self.clients.openWindow(url);
  }));
});

// The browser rotated the subscription: re-register it with the server.
self.addEventListener("pushsubscriptionchange", (e) => {
  e.waitUntil((async () => {
    const old = e.oldSubscription;
    const r = await fetch("/api/push/key", { credentials: "same-origin", headers: { "X-Requested-With": "agentlayer" } });
    if (!r.ok) return;
    const { key } = await r.json();
    if (!key) return;
    const raw = Uint8Array.from(atob(key.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((key.length + 3) % 4)), (ch) => ch.charCodeAt(0));
    const sub = e.newSubscription || await self.registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: raw });
    const h = { "Content-Type": "application/json", "X-Requested-With": "agentlayer" };
    if (old) await fetch("/api/push/unsubscribe", { method: "POST", credentials: "same-origin", headers: h, body: JSON.stringify({ endpoint: old.endpoint }) }).catch(() => {});
    const j = sub.toJSON();
    await fetch("/api/push/subscribe", { method: "POST", credentials: "same-origin", headers: h, body: JSON.stringify({ endpoint: j.endpoint, keys: j.keys, lang: "ta" }) });
  })().catch(() => {}));
});
