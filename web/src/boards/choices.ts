import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { lengths } from './progress'

/** What people choose on a page with reports is in its address, unless it's the usual. */
export function useChoices() {
  const route = useRoute()
  const router = useRouter()
  const set = (name: string, value: string, usual: string) => {
    void router.replace({ query: { ...route.query, [name]: value === usual ? undefined : value } })
  }
  /** The first of the values is the usual one. Without values it can be any text. */
  const choice = <T extends string>(name: string, values?: readonly T[]) => computed<T>({
    get: () => {
      const value = route.query[name] as T
      return typeof value === 'string' && (!values || values.includes(value)) ? value : values?.[0] ?? '' as T
    },
    set: (value) => set(name, value, values?.[0] ?? ''),
  })
  const days = computed({
    get: () => lengths.find((n) => String(n) === route.query.days) ?? 90,
    set: (value) => set('days', String(value), '90'),
  })
  return { days, choice }
}
