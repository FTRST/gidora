import type { Schemas } from '../api/client'

/** A rich text document in the format of the API. */
export type Doc = Schemas['RichTextDocument']

export interface Mark {
  type: string
  attrs?: Record<string, unknown>
}
/** One part of a document. Its type may be one that Gidora doesn't know. */
export interface Node {
  type: string
  text?: string
  attrs?: Record<string, unknown>
  marks?: Mark[]
  content?: Node[]
}

export const nodes = (doc: Doc) => doc.content as unknown as Node[]

/** Whether a link may be followed. Others could run a script. */
export const isSafeLink = (href: unknown): href is string => typeof href === 'string' && /^(?:https?:\/\/|mailto:|tel:|\/(?![/\\])|#)/i.test(href)
