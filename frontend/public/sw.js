// Ziv service worker (ADR 054). It exists so the Ziv can be installed as an
// app and show a friendly page when there is no connection. On purpose it
// keeps NOTHING of the company on the device: no API answers, no pages, no
// files. Only the offline page (self-contained, icon inline) is cached; every request goes to
// the network as usual.
const CACHE = "ziv-offline-v2"
const OFFLINE = "/offline.html"

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(CACHE).then((cache) => cache.add(OFFLINE)))
  self.skipWaiting()
})

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener("fetch", (event) => {
  // Only page openings get the offline fallback; everything else is untouched.
  if (event.request.mode !== "navigate") return
  event.respondWith(fetch(event.request).catch(() => caches.match(OFFLINE)))
})
