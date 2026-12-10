// Zwischenspeicher der Web-Version: Dateien werden nur bei einer neuen Version neu geladen (schont das Datenvolumen)
const VERSION = "__VERSION__";
const CACHE = "kgl-" + VERSION;
const DATEIEN = ["./", "index.html", "app.js", "app.css", "kgl-web.js", "wasm_exec.js", "kgl.wasm", "icon.svg", "icon.png", "wasserzeichen.png", "apple-touch-icon.png", "icon-192.png", "manifest.webmanifest"];

self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(DATEIEN)).then(() => self.skipWaiting()));
});
self.addEventListener("activate", (e) => {
  e.waitUntil(caches.keys().then((k) => Promise.all(k.filter((n) => n !== CACHE).map((n) => caches.delete(n)))).then(() => self.clients.claim()));
});
self.addEventListener("fetch", (e) => {
  const u = new URL(e.request.url);
  if (e.request.method !== "GET" || u.origin !== location.origin || u.pathname.includes("/api/")) return;
  e.respondWith(caches.match(e.request, { ignoreSearch: true }).then((r) => r || fetch(e.request)));
});
