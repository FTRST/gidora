import { useI18n } from 'vue-i18n'

// The built-in names, by what they name. People can give a status the name of
// a priority, and that must not be translated.
const keys = {
  role: new Map([['Administrator', 'name.administrator'], ['Member', 'name.member'], ['Viewer', 'name.viewer']]),
  type: new Map([['Task', 'name.task'], ['Bug', 'name.bug'], ['Story', 'name.story'], ['Epic', 'name.epic'], ['Sub-task', 'name.subtask']]),
  status: new Map([['To Do', 'name.toDo'], ['In Progress', 'name.inProgress'], ['Done', 'name.done']]),
  resolution: new Map([['Done', 'name.resolved']]),
  linkType: new Map([['Blocks', 'name.blocks'], ['Duplicate', 'name.duplicate'], ['Relates', 'name.relates'], ['Causes', 'name.causes']]),
  /** What a link says about an issue. */
  link: new Map([
    ['blocks', 'link.blocks'], ['is blocked by', 'link.blockedBy'], ['duplicates', 'link.duplicates'], ['is duplicated by', 'link.duplicatedBy'],
    ['relates to', 'link.relatesTo'], ['causes', 'link.causes'], ['is caused by', 'link.causedBy'],
  ]),
  priority: new Map([['Highest', 'name.highest'], ['High', 'name.high'], ['Medium', 'name.medium'], ['Low', 'name.low'], ['Lowest', 'name.lowest']]),
}
export type Kind = keyof typeof keys

/** Translates built-in names. Names that people chose stay as they are. */
export function useNames() {
  const { t } = useI18n()
  return (kind: Kind, name = '') => {
    const key = keys[kind].get(name)
    return key ? t(key) : name
  }
}

/** A new role can reuse a name after the original role was renamed. */
export function useRoleName() {
  const translate = useNames()
  const originals = ['', ...keys.role.keys()]
  return ({ id, name = '' }: { id?: number; name?: string }) =>
    id && originals[id] === name ? translate('role', name) : name
}
