// Keeps pages on the shared components (docs/ui-ux.md). Outside src/ui/, it
// refuses hand-aligned rows, raw controls, browser dialogs and classes that
// name left or right, which would be wrong in Hebrew.
// Usage: check-ui.mjs [source directory]
import { globSync, readFileSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parse } from 'vue/compiler-sfc'

const src = process.argv[2] ?? fileURLToPath(new URL('../src', import.meta.url))
const direction = [/(?<![\w-])-?(?:ml|mr|pl|pr|left|right|border-[lr]|rounded-[lr]|scroll-m[lr])-(?:\d|\[|auto|px|full)/, 'use the start and end classes (ms-, pe-, start-) so the layout works right to left']
const pagesOnly = [
  [/(?<![\w-])(?:items|self|place-items|content)-(?:end|baseline)(?![\w-])|(?:align-(?:items|self)|place-items):\s*(?:flex-)?(?:end|baseline)/, 'use FormRow with FormField and FormActions to line up inputs and buttons'],
  [/<(?:input|select|textarea)(?![\w-])/, 'use TextInput, SelectInput, TextArea or RichTextEditor, or add a control to src/ui/'],
  [/<button(?![\w-])/, 'use AppButton or IconButton, or add a control to src/ui/'],
  [/<dialog(?![\w-])/, 'use AppDialog'],
  [/(?<![\w.$])(?:window\.)?(?:alert|confirm|prompt)\(/, 'use AppDialog'],
]

const problems = []
// Only direct siblings with an explicit layout. The browser checks slots,
// wrappers and classes chosen at run time.
function checkRows(name, node) {
  const classes = node.props?.find(p => p.name === 'class')?.value?.content ?? ''
  const across = /(?:^|[\s:])(?:inline-)?flex(?:\s|$)/.test(classes) && !/\bflex-col\b/.test(classes)
    || /\bflex-row\b|\bgrid-cols-(?:[2-9]|\d{2}|\[)/.test(classes)
  const children = node.children.filter(c => c.tag)
  if (across && node.tag !== 'FormRow') {
    const fields = children.filter(c => /^(FormField|TextInput|SelectInput|DateTimeInput)$/.test(c.tag))
    if (fields.length && (fields.length > 1 || children.some(c => /^(AppButton|IconButton|FileButton|FormActions|ChoiceMenu|CheckBox)$/.test(c.tag)))) {
      problems.push(`${name}:${node.loc.start.line}: use FormRow with FormField and FormActions to line up inputs and buttons`)
    }
  }
  for (const child of children) checkRows(name, child)
}

for (const file of globSync(join(src, '**/*.{vue,css}'))) {
  const name = relative(src, file)
  const rules = name.startsWith(`ui${sep}`) ? [direction] : [direction, ...pagesOnly]
  const source = readFileSync(file, 'utf8')
  if (file.endsWith('.vue') && !name.startsWith(`ui${sep}`)) {
    const root = parse(source).descriptor.template?.ast
    if (root) checkRows(name, root)
  }
  source.split('\n').forEach((line, i) => {
    for (const [pattern, advice] of rules) if (pattern.test(line)) problems.push(`${name}:${i + 1}: ${advice}\n    ${line.trim()}`)
  })
}
if (problems.length > 0) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log('Pages use the shared components.')
