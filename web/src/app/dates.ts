import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

/** Dates in the chosen language. */
export function useDates() {
  const { locale } = useI18n()
  const day = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium' }))
  const calendarDay = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeZone: 'UTC' }))
  const time = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short' }))
  // The API writes +0000, which not every browser reads.
  const read = (text: string) => new Date(text.replace(/([+-]\d\d)(\d\d)$/, '$1:$2'))
  return {
    /** The day of a moment, where the reader is. */
    formatDay: (text: string) => day.value.format(read(text)),
    formatTime: (text: string) => time.value.format(read(text)),
    /** A day without a time, such as a due date. It's the same everywhere. */
    formatDate: (text: string) => calendarDay.value.format(new Date(`${text}T00:00:00Z`)),
  }
}
