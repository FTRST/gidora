import { nextTick } from 'vue'

// For a moment, the browser leaves the focus on a button in a dialog that closed.
const lost = () => {
  const at = document.activeElement
  return !at || at === document.body || !at.checkVisibility()
}

/** Moves the focus on when what had it is gone. */
export async function catchFocus(target: () => HTMLElement | null | undefined) {
  // By the next frame, a dialog that was closing has given its focus back.
  await new Promise(requestAnimationFrame)
  if (lost()) target()?.focus()
}

/** After a refused form: goes to its first field with an error. */
export async function focusError(form: string | HTMLElement | null) {
  await nextTick()
  const root = typeof form === 'string' ? document.querySelector(form) : form
  root?.querySelector<HTMLElement>('[aria-invalid=true]')?.focus()
}

/** For "Show more": goes to the first item that was added, unless the person
 * has moved on. The button may be gone, and the new items are above it. */
export async function showMore(list: () => Element | null | undefined, load: () => Promise<unknown>) {
  const button = document.activeElement
  const before = list()?.children.length ?? 0
  await load()
  await nextTick()
  // Without new items, "Try again" may have replaced the button after the last one.
  const item = list()?.children[before] ?? (lost() ? list()?.lastElementChild : undefined)
  if (!(item instanceof HTMLElement) || (document.activeElement !== button && !lost())) return
  item.tabIndex = -1
  item.focus()
}
