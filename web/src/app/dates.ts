import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

// The API writes +0000, which not every browser reads.
export const readTime = (text: string) => new Date(text.replace(/([+-]\d\d)(\d\d)$/, '$1:$2'))

/** Dates in the chosen language. */
export function useDates() {
  const { locale } = useI18n()
  const day = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium' }))
  const calendarDay = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeZone: 'UTC' }))
  const short = computed(() => new Intl.DateTimeFormat(locale.value, { month: 'short', day: 'numeric', timeZone: 'UTC' }))
  const clock = computed(() => new Intl.DateTimeFormat(locale.value, { timeStyle: 'short', timeZone: 'UTC' }))
  const weekday = computed(() => new Intl.DateTimeFormat(locale.value, { weekday: 'long', timeZone: 'UTC' }))
  const time = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }))
  return {
    /** The day of a moment, where the reader is. */
    formatDay: (text: string) => day.value.format(readTime(text)),
    formatTime: (text: string) => time.value.format(readTime(text)),
    formatInZone: (text: string, timeZone: string) => {
      try {
        return new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short', timeZone }).format(readTime(text))
      } catch {
        return readTime(text).toISOString() // The server may know a newer zone.
      }
    },
    /** With its time zone, and with seconds if it has any. */
    formatMoment: (text: string) => {
      const date = readTime(text)
      return new Intl.DateTimeFormat(locale.value, {
        year: 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit',
        second: date.getSeconds() ? '2-digit' : undefined, timeZoneName: 'short',
      }).format(date)
    },
    /** A time without a day, such as 08:30. */
    formatClock: (text: string) => clock.value.format(new Date(`2024-01-01T${text}:00Z`)),
    /** The name of a day, from Monday, which is 0. */
    formatWeekday: (day: number) => weekday.value.format(new Date(Date.UTC(2024, 0, 1 + day))),
    /** A day without a time, such as a due date. It's the same everywhere. */
    formatDate: (text: string) => calendarDay.value.format(new Date(`${text}T00:00:00Z`)),
    /** The same without its year, for a chart. */
    formatShort: (text: string) => short.value.format(new Date(`${text}T00:00:00Z`)),
  }
}
