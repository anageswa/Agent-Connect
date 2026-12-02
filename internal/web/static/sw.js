// App-shell service worker. Financial data (/api, /s, /mcp) is never cached.
const SHELL = "al-shell-v6";
const FILES = ["/", "/i18n.js", "/app.js", "/app.css", "/manifest.webmanifest", "/icon.svg", "/icon-192.png", "/fonts/inter-latin.woff2", "/fonts/noto-sans-tamil-tamil.woff2"];
self.addEventListener("install", (e) => e.waitUntil(caches.open(SHELL).then((c) => c.addAll(FILES)).then(() => self.skipWaiting())));
self.addEventListener("activate", (e) => e.waitUntil(caches.keys().then((ks) => Promise.all(ks.filter((k) => k !== SHELL).map((k) => caches.delete(k)))).then(() => self.clients.claim())));
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== "GET" || u.origin !== location.origin || /^\/(api|s|mcp|webhooks)\b/.test(u.pathname)) return;
  e.respondWith(fetch(e.request).then((r) => { const copy = r.clone(); caches.open(SHELL).then((c) => c.put(e.request, copy)); return r; }).catch(() => caches.match(e.request)));
});
