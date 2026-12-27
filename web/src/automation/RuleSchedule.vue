<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useDates } from '../app/dates'
import { week, type Rule } from './rules'

defineProps<{ rule: Rule }>()
const { t } = useI18n()
const { formatClock, formatWeekday, formatInZone } = useDates()
</script>

<template>
  <span v-if="rule.schedule" class="block">
    {{ rule.schedule.days.length === 7 ? t('automation.everyDay') : week.flatMap((day, i) => rule.schedule!.days.includes(day) ? [formatWeekday(i)] : []).join(', ') }}
    · <bdi>{{ formatClock(rule.schedule.time) }}</bdi> <bdi>{{ rule.schedule.timeZone }}</bdi>
    <span v-if="rule.nextRun" class="block">
      {{ t('automation.next') }} <bdi>{{ formatInZone(rule.nextRun, rule.schedule.timeZone) }}</bdi> <bdi>{{ rule.schedule.timeZone }}</bdi>
    </span>
  </span>
</template>
