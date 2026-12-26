import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import { isolate } from './attachments'
import { useNames } from './names'

/** Says who can read a limited comment. Without a name, its role or group is gone. */
export function useReaders() {
  const { t } = useI18n()
  const translate = useNames()
  const name = (v: Schemas['Visibility']) => isolate(v.type === 'role' ? translate('role', v.value) : v.value)
  return {
    /** For a list of choices. */
    choice: (v: Schemas['Visibility']) =>
      !v.value ? t('comment.onlyAuthor') : t(v.type === 'role' ? 'comment.forRole' : 'comment.forGroup', { name: name(v) }),
    /** For a comment. */
    note: (v: Schemas['Visibility']) =>
      !v.value ? t('comment.onlyAuthor') : t(v.type === 'role' ? 'comment.onlyRole' : 'comment.onlyGroup', { name: name(v) }),
  }
}
