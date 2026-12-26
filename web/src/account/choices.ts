import { useI18n } from 'vue-i18n'
import { useSessionStore } from '../stores/session'

export const kinds = ['assignment', 'mention', 'status', 'comment'] as const
export type Kind = (typeof kinds)[number]
export type Choice = 'all' | 'app' | 'none'

/** What people can choose for each kind of event. */
export function useChoices() {
  const { t } = useI18n()
  const session = useSessionStore()
  /** Without email, "all" and "app" mean the same. */
  const shown = <T extends string>(choice: T) => choice === 'app' && !session.email ? 'all' : choice
  const name = (choice: string) => t(shown(choice) === 'all' && !session.email ? 'notify.inApp' : `notify.${choice}`)
  const options = () => (session.email ? ['all', 'app', 'none'] : ['all', 'none']).map((value) => ({ value, label: name(value) }))
  return { shown, name, options }
}
