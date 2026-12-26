import { pictureId, pictureTypes } from '../src/richtext/pictures.ts'
import type { Node } from '../src/richtext/doc.ts'
import type { Doc, MockIssue } from './data.ts'
import { ApiError } from './errors.ts'

function media(doc: Doc | null | undefined): Node[] {
  const read = (nodes: Node[]): Node[] => nodes.flatMap((n) => [...(n.type === 'media' || n.type === 'mediaInline' ? [n] : []), ...read(n.content ?? [])])
  return read((doc?.content ?? []) as unknown as Node[])
}
const target = ({ attrs }: Node) => JSON.stringify([attrs?.type, attrs?.id, attrs?.url])

/** Pictures are files of the issue, or were in the text before. */
export function checkPictures(issue: MockIssue, field: string, doc: Doc | null, before?: Doc | null) {
  const old = media(before).map(target)
  for (const picture of media(doc)) {
    const file = issue.files.find((f) => f.id === pictureId(picture))
    if (!old.includes(target(picture)) && !(file && pictureTypes.includes(file.type))) {
      throw new ApiError(400, '', { [field]: 'A picture must be a PNG, JPEG or GIF file of this issue. Add the file to the issue first.' })
    }
  }
}
