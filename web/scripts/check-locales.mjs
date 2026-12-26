// Fails when a language is missing a message, has an empty or unknown one, or
// uses different placeholders from English, and when code uses a key that
// English doesn't have. Keys must be written out in full in t('...') calls
// and in a route's meta title.
// Usage: check-locales.mjs [source directory]
import { globSync, readFileSync } from 'node:fs'
import { basename, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const src = process.argv[2] ?? fileURLToPath(new URL('../src', import.meta.url))
const read = (file) => JSON.parse(readFileSync(file, 'utf8'))
const placeholders = (text) => (text.match(/\{[^}]*\}/g) ?? []).sort().join(' ')

const en = read(join(src, 'locales/en.json'))
const files = globSync(join(src, 'locales/*.json'))
const problems = []

for (const file of files) {
  const name = basename(file)
  const messages = read(file)
  for (const key of Object.keys(en)) {
    const text = messages[key]
    if (text === undefined) problems.push(`${name}: "${key}" is missing`)
    else if (typeof text !== 'string' || !text.trim()) problems.push(`${name}: "${key}" is empty or not text`)
    else if (placeholders(text) !== placeholders(en[key])) problems.push(`${name}: "${key}" has different placeholders from English`)
  }
  for (const key of Object.keys(messages)) if (!(key in en)) problems.push(`${name}: "${key}" is not in en.json`)
}

for (const file of globSync(join(src, '**/*.{ts,vue}'))) {
  if (file.endsWith('.test.ts')) continue
  for (const [, key] of readFileSync(file, 'utf8').matchAll(/(?:\bt\(\s*|\bmeta: \{ title: )['"`]([^'"`]+)['"`]/g)) {
    if (!(key in en)) problems.push(`${file}: "${key}" is not in en.json`)
  }
}

if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`${files.length} languages have all ${Object.keys(en).length} messages.`)
