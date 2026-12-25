import { createI18n } from 'vue-i18n'
import de from './locales/de.json'
import en from './locales/en.json'
import fr from './locales/fr.json'
import he from './locales/he.json'
import ptBR from './locales/pt-BR.json'

/** Every language Gidora ships, named in its own language. */
export const languages = [
  { code: 'en', name: 'English', dir: 'ltr' },
  { code: 'de', name: 'Deutsch', dir: 'ltr' },
  { code: 'fr', name: 'Français', dir: 'ltr' },
  { code: 'pt-BR', name: 'Português (Brasil)', dir: 'ltr' },
  { code: 'he', name: 'עברית', dir: 'rtl' },
] as const

export type Locale = (typeof languages)[number]['code']

export const i18n = createI18n({
  legacy: false,
  locale: 'en' as Locale,
  fallbackLocale: 'en',
  messages: { en, de, fr, 'pt-BR': ptBR, he },
})

/** The first shipped language that the browser asks for, or English. */
export function matchLocale(wanted: readonly string[]): Locale {
  for (const tag of wanted) {
    const base = tag.toLowerCase().split('-')[0]
    const match = languages.find((l) => l.code.toLowerCase().split('-')[0] === base)
    if (match) return match.code
  }
  return 'en'
}
