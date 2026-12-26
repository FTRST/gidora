import { defineComponent, h, type PropType, type VNodeChild } from 'vue'
import { useI18n } from 'vue-i18n'
import { isSafeLink, nodes, type Doc, type Node } from './doc'

const markTags: Record<string, string> = { strong: 'strong', em: 'em', strike: 's', code: 'code' }
const inlineTypes = new Set(['text', 'hardBreak', 'mention', 'emoji', 'date', 'status', 'inlineCard', 'mediaInline'])

/** Shows a document. What it doesn't know becomes a placeholder. */
export default defineComponent({
  props: { doc: { type: Object as PropType<Doc>, required: true } },
  setup(props) {
    const { t } = useI18n()
    const placeholder = (tag: 'span' | 'p') => h(tag, { class: ['rounded border border-dashed border-muted px-2 text-sm text-muted', tag === 'p' && 'py-2'] }, t('richText.unknown'))

    function text(node: Node): VNodeChild {
      let out: VNodeChild = node.text ?? ''
      for (const mark of [...(node.marks ?? [])].reverse()) {
        const href = mark.attrs?.href
        if (mark.type === 'link' && isSafeLink(href)) out = h('a', { href, rel: 'noopener noreferrer', class: 'text-accent underline hover:text-accent-hover' }, [out])
        else if (markTags[mark.type]) out = h(markTags[mark.type]!, { class: mark.type === 'code' && 'rounded bg-tag px-1 font-mono text-sm' }, [out])
      }
      return out
    }

    function show(node: Node): VNodeChild {
      const content = () => (node.content ?? []).map(show)
      switch (node.type) {
        case 'text':
          return text(node)
        case 'hardBreak':
          return h('br')
        case 'paragraph':
          return h('p', { dir: 'auto' }, content())
        case 'heading': {
          // The page's own headings are levels 1 and 2.
          const level = Math.min(6, Math.max(1, Number(node.attrs?.level) || 1))
          return h(`h${Math.min(6, level + 2)}`, { dir: 'auto', class: ['font-bold', level === 1 ? 'text-xl' : level === 2 && 'text-lg'] }, content())
        }
        case 'bulletList':
          return h('ul', { dir: 'auto', class: 'grid list-disc gap-1 ps-6' }, content())
        case 'orderedList':
          return h('ol', { dir: 'auto', class: 'grid list-decimal gap-1 ps-8', start: Number(node.attrs?.order ?? 1) }, content())
        case 'listItem':
          return h('li', content())
        case 'blockquote':
          return h('blockquote', { dir: 'auto', class: 'grid gap-3 border-s-4 border-hair ps-4' }, content())
        case 'codeBlock':
          return h('pre', { dir: 'ltr', tabindex: 0, class: 'overflow-x-auto rounded bg-tag p-3 font-mono text-sm' }, h('code', content()))
        case 'rule':
          return h('hr', { class: 'border-hair' })
        default:
          // Mentions, emoji and some others carry their text.
          if (typeof node.attrs?.text === 'string' && inlineTypes.has(node.type)) return node.attrs.text
          return placeholder(inlineTypes.has(node.type) ? 'span' : 'p')
      }
    }
    return () => h('div', { class: 'grid min-w-0 gap-3 wrap-anywhere' }, nodes(props.doc).map(show))
  },
})
