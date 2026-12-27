// Check message catalogs and literal keys in t(...) calls and route titles.
// Usage: check-locales.mjs [source directory]
import { globSync, readFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { basename, join } from 'node:path'
import { fileURLToPath } from 'node:url'

// vue-i18n reads messages with this. One that it refuses would break the whole page.
const { baseCompile } = createRequire(createRequire(import.meta.url).resolve('vue-i18n'))('@intlify/message-compiler')

const src = process.argv[2] ?? fileURLToPath(new URL('../src', import.meta.url))
const read = (file) => JSON.parse(readFileSync(file, 'utf8'))
const placeholders = (text) => (text.match(/\{[^}]*\}/g) ?? []).sort().join(' ')
const sentence = (text) => /[.!?…][“”’»]*$/u.test(text)

const sharedWords = {
  de: ['Administrator', 'Backlog', 'Board', 'Boards', 'Branches', 'Builds', 'Code', 'Commits', 'Dashboard', 'Dashboards', 'Details', 'Epic', 'Filter', 'Gadget', 'Link', 'Name', 'Person', 'Sprint', 'Sprints', 'Status', 'Story', 'Text', 'Position', 'Webhook', 'Webhooks'],
  fr: ['Activation', 'Backlog', 'Bug', 'Code', 'Commits', 'Condition', 'Description', 'Document', 'Epic', 'Gadget', 'Modification', 'Sprint', 'Sprints', 'Type', 'Position', 'Versions', 'Webhook', 'Webhooks'],
  'pt-BR': ['Backlog', 'Commits', 'Gadget', 'Link', 'Sprint', 'Sprints', 'Status', 'Webhook', 'Webhooks'],
  he: [],
}
const withoutHebrew = []

// Words with one agreed translation, wrong words, and the few exceptions. They only
// catch known mistakes. Whether a sentence is right is for people to say.
const rules = read(new URL('translation-rules.json', import.meta.url))
const word = (pattern) => new RegExp(`(?<![\\p{L}\\p{N}])(?:${pattern})(?![\\p{L}\\p{N}])`, 'iu')
const terms = rules.terms.map((term) => ({ ...term, word: word(term.en) }))
const names = rules.names.map((name) => new RegExp(`(?<![A-Za-z_])${name}(?![A-Za-z_])`, 'gu'))
const prose = (text) => text.replace(/\{[^}]*\}/g, '{}').replace(/[\u2066-\u2069]/g, '')
const numbers = (text) => (prose(text).replace(/(?<=\d)[.,\u202f](?=\d{3}(?!\d))/g, '').match(/\d+/g) ?? []).sort().join(' ')
const count = (text, mark) => text.split(mark).length - 1
const quotes = { de: ['„', '“'], fr: ['«', '»'], 'pt-BR': ['“', '”'] }

/** What is wrong with the words of a translation, if anything. */
function wording(language, key, original, text) {
  const wrong = []
  const [english, own] = [prose(original), prose(text)]
  for (const term of terms) {
    if (term.word.test(english) && term[language] && !term.except?.includes(key) && !new RegExp(term[language], 'iu').test(own)) wrong.push(`doesn’t use the agreed word for “${english.match(term.word)[0]}”`)
  }
  for (const [pattern, reason] of Object.entries(rules.never[language] ?? {})) {
    const found = own.match(word(pattern))
    if (found) wrong.push(`has “${found[0]}”, which ${reason}`)
  }
  for (const name of names) for (const found of new Set(english.match(name))) if (!own.includes(found)) wrong.push(`leaves out “${found}”`)
  if (numbers(original) !== numbers(text) && !rules.differentNumbers.includes(key)) wrong.push('has different numbers from English')
  const [open, close] = quotes[language] ?? []
  if (open && count(text, open) !== count(text, close)) wrong.push('has a quotation mark without its partner')
  if (language === 'he' && (count(text, '”') % 2 || /[“„]/.test(text))) wrong.push('must quote with ”…”')
  if (count(text, '\u2066') + count(text, '\u2068') !== count(text, '\u2069')) wrong.push('has an isolate that isn’t closed')
  return wrong
}

function frenchSpacing(text) {
  // A URL has its own punctuation.
  const prose = text.replace(/https?:\/\/[^\s«»]+/gu, 'URL')
  return !/(?<!\u202f)[;!?]|(?<!\u00a0)[:»]|«(?!\u00a0)|\s\s[;!?:»]|«\s\s/u.test(prose)
}

const en = read(join(src, 'locales/en.json'))
const files = globSync(join(src, 'locales/*.json'))
const problems = []

for (const file of files) {
  const name = basename(file)
  const language = basename(file, '.json')
  const messages = read(file)
  for (const [key, original] of Object.entries(en)) {
    const text = messages[key]
    const fail = (reason) => problems.push(`${name}: "${key}" ${reason}`)
    if (!Object.hasOwn(messages, key)) fail('is missing')
    else if (typeof text !== 'string' || !text.trim()) fail('is empty or not text')
    else {
      baseCompile(text, { onError: (error) => fail(`can’t be compiled: ${error.message}`) })
      if (text !== text.trim()) fail('has leading or trailing whitespace')
      if (language === 'en' || typeof original !== 'string') continue
      if (placeholders(text) !== placeholders(original)) fail('has different placeholders from English')
      if (sentence(text) !== sentence(original)) fail('has different final punctuation from English')
      if (text === original && !sharedWords[language]?.includes(text)) fail('is identical to English')
      if (['de', 'fr', 'he'].includes(language) && /["']/.test(text.replaceAll("{'@'}", ''))) fail('has a straight quote or apostrophe')
      if (language === 'fr') {
        if (/[‘`´ʼ]/u.test(text)) fail('must use ’ for apostrophes')
        if (!frenchSpacing(text)) fail('has incorrect French punctuation spacing')
      }
      if (language === 'he' && !/[א-ת]/u.test(text) && !withoutHebrew.includes(key)) fail('has no Hebrew letters')
      wording(language, key, original, text).forEach(fail)
    }
  }
  // The same English says the same everywhere, unless the rules list it.
  const same = new Map()
  for (const [key, original] of Object.entries(en)) {
    if (language === 'en' || typeof messages[key] !== 'string' || rules.differentWords[original]?.includes(language)) continue
    const first = same.get(original)
    if (!first) same.set(original, key)
    else if (messages[first] !== messages[key]) problems.push(`${name}: "${key}" differs from "${first}", which is the same in English`)
  }
  for (const key of Object.keys(messages)) if (!Object.hasOwn(en, key)) problems.push(`${name}: "${key}" is not in en.json`)
}

const areas = new Set(Object.keys(en).filter((key) => key.includes('.')).map((key) => key.split('.')[0]))
for (const file of globSync(join(src, '**/*.{ts,vue}'))) {
  if (file.endsWith('.test.ts') || file.endsWith('schema.d.ts')) continue
  const code = readFileSync(file, 'utf8')
  for (const [, key] of code.matchAll(/(?:\bt\(\s*|\bmeta: \{ title: )['"`]([^'"`]+)['"`]/g)) {
    if (!Object.hasOwn(en, key)) problems.push(`${file}: "${key}" is not in en.json`)
  }
  // Keys that the code chooses first, such as problem.value = 'error.text'.
  for (const [, key] of code.matchAll(/'([a-z][A-Za-z]*(?:\.[A-Za-z][\w-]*)+)'/g)) {
    if (areas.has(key.split('.')[0]) && !Object.hasOwn(en, key)) problems.push(`${file}: '${key}' looks like a message but is not in en.json`)
  }
}

if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`${files.length} languages have all ${Object.keys(en).length} messages.`)
