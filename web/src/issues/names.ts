import { useI18n } from 'vue-i18n'

// The built-in types, statuses and priorities, by the name the server gives.
const keys: Record<string, string> = {
  Administrator: 'name.administrator',
  Member: 'name.member',
  Viewer: 'name.viewer',
  Task: 'name.task',
  Bug: 'name.bug',
  Story: 'name.story',
  'To Do': 'name.toDo',
  'In Progress': 'name.inProgress',
  Done: 'name.done',
  Highest: 'name.highest',
  High: 'name.high',
  Medium: 'name.medium',
  Low: 'name.low',
  Lowest: 'name.lowest',
}

/** Translates built-in names. Names that people chose stay as they are. */
export function useNames() {
  const { t } = useI18n()
  return (name = '') => (keys[name] ? t(keys[name]) : name)
}
