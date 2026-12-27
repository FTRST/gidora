// Shows alerts while no page of Gidora is open. It does nothing else: without a
// fetch handler or a cache, it can't serve an old version of the app.
self.addEventListener('install', () => self.skipWaiting())

self.addEventListener('push', (event) => {
  const { title, body, lang, tag, url } = event.data.json()
  event.waitUntil(self.registration.showNotification(title, { body, lang, tag, data: url }))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const target = new URL(event.notification.data, self.location.origin)
  event.waitUntil((async () => {
    const tabs = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
    // Another tab may hold unsaved text, so only one with this issue will do.
    const tab = tabs.find((t) => new URL(t.url).pathname === target.pathname)
    return tab ? tab.focus() : self.clients.openWindow(target)
  })())
})
