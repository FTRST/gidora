import { useI18n } from 'vue-i18n'
import { isolate } from './attachments'

/** Says that an automation rule did something. Only who may see its name gets it from the server. */
export function useRuleMark() {
  const { t } = useI18n()
  return (mark: { type?: string; generator?: { displayName?: string } }) => {
    if (mark.type !== 'gidora:rule') return ''
    const name = mark.generator?.displayName
    return name ? t('automation.byNamedRule', { name: isolate(name) }) : t('automation.byRule')
  }
}
