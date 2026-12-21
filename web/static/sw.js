// Only the offline page and its stylesheet are cached. Signed-in pages hold
// contact data and must never be stored on the device.
const CACHE = "offline-v1";
const OFFLINE = "/static/offline.html";
const ASSETS = [OFFLINE, "/static/css/app.css"];

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.addAll(ASSETS)));
});

self.addEventListener("fetch", (event) => {
  const { request } = event;
  const path = new URL(request.url).pathname;
  if (request.mode === "navigate") {
    event.respondWith(fetch(request).catch(() => caches.match(OFFLINE)));
  } else if (ASSETS.includes(path)) {
    event.respondWith(fetch(request).catch(() => caches.match(request)));
  }
});
