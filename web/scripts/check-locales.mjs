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
  de: ['Administrator', 'Backlog', 'Board', 'Code', 'Details', 'Link', 'Name', 'Person', 'Sprint', 'Status', 'Story', 'Text', 'Position'],
  fr: ['Backlog', 'Bug', 'Code', 'Description', 'Sprint', 'Type', 'Position'],
  'pt-BR': ['Backlog', 'Link', 'Sprint', 'Status'],
  he: [],
}
const withoutHebrew = []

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
    }
  }
  for (const key of Object.keys(messages)) if (!Object.hasOwn(en, key)) problems.push(`${name}: "${key}" is not in en.json`)
}

for (const file of globSync(join(src, '**/*.{ts,vue}'))) {
  if (file.endsWith('.test.ts')) continue
  for (const [, key] of readFileSync(file, 'utf8').matchAll(/(?:\bt\(\s*|\bmeta: \{ title: )['"`]([^'"`]+)['"`]/g)) {
    if (!Object.hasOwn(en, key)) problems.push(`${file}: "${key}" is not in en.json`)
  }
}

if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`${files.length} languages have all ${Object.keys(en).length} messages.`)
