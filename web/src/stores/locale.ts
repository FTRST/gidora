import { defineStore } from 'pinia'
import { ref, watch } from 'vue'
import { i18n, languages, matchLocale, type Locale } from '../i18n'

const KEY = 'gidora.locale'

function saved(): Locale | undefined {
  try {
    const value = localStorage.getItem(KEY)
    return languages.find((l) => l.code === value)?.code
  } catch {
    return undefined // storage can be blocked
  }
}

export const useLocaleStore = defineStore('locale', () => {
  const locale = ref<Locale>(saved() ?? matchLocale(navigator.languages))

  watch(
    locale,
    (code) => {
      i18n.global.locale.value = code
      document.documentElement.lang = code
      document.documentElement.dir = languages.find((l) => l.code === code)?.dir ?? 'ltr'
    },
    { immediate: true, flush: 'sync' },
  )

  /** Switch language and remember it. Detected languages are not remembered. */
  function choose(code: Locale) {
    locale.value = code
    try {
      localStorage.setItem(KEY, code)
    } catch {
      // The choice still holds until the page closes.
    }
  }

  return { locale, choose }
})
