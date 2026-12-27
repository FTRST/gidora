import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import { useRoleName } from '../issues/names'
import { isolate } from '../permissions/schemes'

export type Share = Schemas['SharePermission']

/** Says whom an entry stands for. */
export function useShareName() {
  const { t } = useI18n()
  const roleName = useRoleName()
  return ({ type, project, role, group }: Share) => {
    if (type === 'group') return t('access.group', { group: isolate(group?.name) })
    if (type === 'loggedin') return t('filter.everyone')
    if (!project) return t('filter.unknownProject')
    const name = isolate(project.name)
    return role ? t('filter.projectRole', { role: isolate(roleName(role)), project: name }) : t('filter.project', { project: name })
  }
}
