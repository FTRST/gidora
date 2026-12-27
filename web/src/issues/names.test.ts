import { createApp } from 'vue'
import { afterEach, expect, it } from 'vitest'
import { i18n } from '../i18n'
import de from '../locales/de.json'
import { useLocaleStore } from '../stores/locale'
import { createPinia, setActivePinia } from 'pinia'
import { useNames } from './names'

function names() {
  let name!: ReturnType<typeof useNames>
  createApp({ setup() { name = useNames(); return () => null } }).use(i18n).mount(document.createElement('div'))
  return name
}

afterEach(() => useLocaleStore().choose('en'))

it('translates a built-in name only as what it is', async () => {
  setActivePinia(createPinia())
  await useLocaleStore().choose('de')
  const name = names()
  expect(name('priority', 'High')).toBe(de['name.high'])
  expect(name('status', 'Done')).toBe(de['name.done'])
  expect(name('resolution', 'Done')).toBe(de['name.resolved'])
  expect(name('role', 'Member')).toBe(de['name.member'])
  expect(name('type', 'Bug')).toBe(de['name.bug'])
  for (const other of ['High', 'Member', 'Bug', 'constructor', 'done']) expect(name('status', other)).toBe(other)
  expect(name('status')).toBe('')
})
