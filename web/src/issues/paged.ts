import { ref, type Ref } from 'vue'

/** A list that is fetched in pages, from its start. `items` is undefined until
 * the first page is there. */
export function usePaged<T>(fetchPage: (startAt: number) => Promise<{ values?: T[]; total?: number } | undefined>) {
  const items: Ref<T[] | undefined> = ref()
  const total = ref(0)
  const failed = ref(false)
  let latest = 0

  /** Fetches the next page, or all that are left. */
  async function load(toEnd = false) {
    const mine = ++latest
    failed.value = false
    do {
      let page
      try {
        page = await fetchPage(items.value?.length ?? 0)
      } catch {
        // Handled below, like an answer without data.
      }
      if (mine !== latest) return
      if (!page?.values) {
        failed.value = true
        return
      }
      items.value = [...(items.value ?? []), ...page.values]
      total.value = page.total ?? 0
      if (page.values.length === 0) return
    } while (toEnd && items.value.length < total.value)
  }

  /** Takes out one that was deleted. Pages on their way would skip one now. */
  function drop(item: T) {
    latest++
    items.value = items.value?.filter((x) => x !== item)
    total.value--
  }

  return { items, total, failed, load, drop }
}
