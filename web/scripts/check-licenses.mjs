// Checks every npm package in the lockfile against the dependency rules in
// CLEAN_ROOM.md. A licence that isn't listed fails, so a new one always gets
// looked at by a person.
// Usage: check-licenses.mjs [lockfile]
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const anywhere = new Set(['0BSD', 'Apache-2.0', 'BSD-2-Clause', 'BSD-3-Clause', 'ISC', 'MIT'])
// Build and test tools only. These never become part of what Gidora ships.
const toolsOnly = new Set(['BlueOak-1.0.0', 'MPL-2.0', 'PSF-2.0'])

const lockfile = process.argv[2] ?? fileURLToPath(new URL('../package-lock.json', import.meta.url))
const { packages } = JSON.parse(readFileSync(lockfile, 'utf8'))
const problems = []
let count = 0

for (const [path, { license, dev, devOptional }] of Object.entries(packages)) {
  if (path === '') continue
  count++
  if (anywhere.has(license)) continue
  if (toolsOnly.has(license) && (dev || devOptional)) continue
  problems.push(`${path}: ${license ?? 'no licence'}`)
}

if (problems.length > 0) {
  console.error(`These packages need a licence review (see CLEAN_ROOM.md, "Dependencies"):\n${problems.join('\n')}`)
  process.exit(1)
}
console.log(`${count} npm packages have an accepted licence.`)
