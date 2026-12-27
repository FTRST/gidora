import { watch } from 'vue'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'

const PATH = '/rest/gidora/1/devices'
const KEY = 'gidora.device'

/** Who turned alerts on in this browser. `renew` is set when that session ended
 * by itself, so that they go on after signing in again. */
interface Owner { account: string; renew: boolean }

function owner(): Owner | undefined {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? 'null') ?? undefined
  } catch {
    return undefined
  }
}

const remember = (value: Owner) => localStorage.setItem(KEY, JSON.stringify(value))

/** Only on HTTPS and on this computer, and not in every browser. */
export const canAlert = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window

/** Says which browser this is, for people who have several. */
export function deviceName(agent = navigator.userAgent) {
  const find = (names: [RegExp, string][]) => names.find(([pattern]) => pattern.test(agent))?.[1]
  const browser = find([[/Edg/, 'Edge'], [/OPR\//, 'Opera'], [/Firefox|FxiOS/, 'Firefox'], [/Chrome|CriOS/, 'Chrome'], [/Safari/, 'Safari']])
  const system = find([[/Android/, 'Android'], [/iPhone|iPad/, 'iOS'], [/Windows/, 'Windows'], [/Mac OS/, 'macOS'], [/CrOS/, 'ChromeOS'], [/Linux/, 'Linux']])
  return [browser, system].filter(Boolean).join(', ') || 'Browser'
}

/** Always a new subscription, so that nothing meant for an earlier person can arrive. */
async function subscribe(key: string) {
  await navigator.serviceWorker.register('/push-worker.js')
  const { pushManager } = await navigator.serviceWorker.ready
  await (await pushManager.getSubscription())?.unsubscribe()
  const subscription = await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
  const { endpoint, keys } = subscription.toJSON()
  const { response } = await api.PUT(PATH, { body: { endpoint: endpoint!, p256dh: keys!.p256dh!, auth: keys!.auth!, name: deviceName() } })
  if (!response.ok) await subscription.unsubscribe()
  return response.ok
}

/** Call it only when someone presses a button, because it asks for permission. */
export async function turnOn(account: string): Promise<'done' | 'blocked' | 'full' | 'failed'> {
  try {
    if (await Notification.requestPermission() !== 'granted') return Notification.permission === 'denied' ? 'blocked' : 'failed'
    const { data } = await api.GET(PATH)
    if (!data?.key) return 'failed'
    if (data.devices.filter((d) => !d.current).length >= 10) return 'full'
    if (!await subscribe(data.key)) return 'failed'
    remember({ account, renew: false })
    return 'done'
  } catch {
    return 'failed'
  }
}

/** Ends alerts in this browser, and takes those away that it still shows. */
export async function forget() {
  try {
    if (!owner()) return
    localStorage.removeItem(KEY)
    const registration = await navigator.serviceWorker.getRegistration('/')
    for (const alert of await registration?.getNotifications() ?? []) alert.close()
    await (await registration?.pushManager.getSubscription())?.unsubscribe()
  } catch {
    // The server has dropped the device already.
  }
}

async function check(account: string, push: boolean) {
  const known = owner()
  if (!known || !canAlert()) return
  if (known.account !== account) return forget()
  try {
    const { data } = await api.GET(PATH)
    if (!data || data.devices.some((d) => d.current)) return
    // Without renew, the person removed it in another browser.
    if (!known.renew) return forget()
    if (!push || !data.key || Notification.permission !== 'granted') return
    if (await subscribe(data.key)) remember({ account, renew: false })
  } catch {
    // The next visit tries again.
  }
}

/** Keeps the alerts of this browser with the person who turned them on. */
export function followSession() {
  const session = useSessionStore()
  watch([() => session.status, () => session.user?.accountId], ([status, account]) => {
    const known = owner()
    if (status === 'signedOut' && known) remember({ ...known, renew: true })
    else if (status === 'signedIn' && account) void check(account, session.push)
  }, { immediate: true })
}
