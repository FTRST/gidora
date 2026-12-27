<script setup lang="ts">
import { useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { useDates } from '../app/dates'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'

// Says who archived an issue or a project, and when. The text says what that means.
defineProps<{ at?: string; by?: string; canRestore: boolean }>()
defineEmits<{ restore: [] }>()
const { t } = useI18n()
const { formatTime } = useDates()
const id = useId()
</script>

<template>
  <section data-archived tabindex="-1" :aria-labelledby="id" class="grid gap-2 rounded border border-rule bg-accent-soft px-3 py-2 wrap-anywhere">
    <p :id="id" class="font-bold">{{ by ? t('archive.by', { date: formatTime(at ?? ''), name: isolate(by) }) : t('archive.at', { date: formatTime(at ?? '') }) }}</p>
    <div class="max-w-prose"><slot /></div>
    <div v-if="canRestore"><AppButton @click="$emit('restore')">{{ t('archive.restore') }}</AppButton></div>
  </section>
</template>
