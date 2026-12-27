import { useI18n } from 'vue-i18n'
import { isolate, useFileSizes } from '../issues/attachments'

// Limits are typed in MiB and sent in bytes.
const MiB = 1 << 20

/** Reads a limit that someone typed in MiB. Gives the bytes, null for an empty
 * field, and nothing for what isn't a whole number that the server can take. */
export function toBytes(typed: string) {
  const text = typed.trim()
  if (!text) return null
  const bytes = /^\d+$/.test(text) ? Number(text) * MiB : NaN
  return Number.isSafeInteger(bytes) ? bytes : undefined
}

/** What the field for a limit starts with. A limit that isn't whole MiB, which
 * only the API can set, is rounded up. */
export const toMiB = (bytes: number | null) => (bytes === null ? '' : String(Math.ceil(bytes / MiB)))

/** Whether nothing more fits: the files are at the limit or over it. */
export const isFull = (used: number, limit: number | null) => limit !== null && used >= limit

export function useLimits() {
  const { t } = useI18n()
  const { sizeText } = useFileSizes()
  const size = (bytes: number) => isolate(sizeText(bytes))
  const limit = (bytes: number | null) => (bytes === null ? t('files.none') : size(bytes))
  /** Says which limit applies: the project's own, or else the default. */
  const limitText = (own: number | null, fallback: number | null) =>
    own === null ? t('files.fromDefault', { limit: limit(fallback) }) : t('files.own', { limit: limit(own) })
  return { size, limit, limitText }
}
