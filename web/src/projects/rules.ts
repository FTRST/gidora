/** What the server accepts as a project key. */
export const isKey = (text: string) => /^[A-Z][A-Z0-9]{1,9}$/.test(text)
export const isName = (text: string) => text !== '' && [...text].length <= 80

/** Suggests a key: the first letters of several words, or the start of one.
 * Empty when the name has too few letters that a key can use. */
export function suggestKey(name: string): string {
  const words = name.normalize('NFKD').replace(/\p{M}/gu, '').toUpperCase().match(/[A-Z0-9]+/g) ?? []
  const key = (words.length > 1 ? words.map((w) => w[0]).join('') : (words[0] ?? '').slice(0, 4)).replace(/^\d+/, '').slice(0, 10)
  return isKey(key) ? key : ''
}
