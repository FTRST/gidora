<script setup lang="ts">
import { collator } from '../i18n'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import IconButton from '../ui/IconButton.vue'
import { recipientKinds, schemeEvents, useRecipients, type Line } from './schemes'

// Who hears of each event. With `editable`, each recipient can be removed.
const props = defineProps<{ lines: Line[]; editable?: boolean }>()
const emit = defineEmits<{ remove: [Line] }>()
const { t } = useI18n()
const recipientName = useRecipients()
const kinds = Object.keys(recipientKinds)
const order = ({ recipient }: Line) => kinds.indexOf(recipient.notificationType ?? '')
const events = computed(() => schemeEvents.map((event) => ({
  ...event,
  lines: props.lines.filter((l) => l.event === event.id).map((line) => ({ line, name: recipientName(line.recipient) }))
    .sort((a, b) => order(a.line) - order(b.line) || collator.value.compare(a.name, b.name)),
})))
</script>

<template>
  <ul class="min-w-0 wrap-anywhere">
    <li v-for="event in events" :key="event.id" class="border-t border-hair py-2">
      <p class="font-bold">{{ t(event.text) }}</p>
      <p v-if="editable && event.hint" class="text-sm text-muted">{{ t(event.hint) }}</p>
      <p v-if="!event.lines.length" class="text-muted">{{ t('schemes.nobody') }}</p>
      <ul v-else class="flex flex-wrap gap-x-4">
        <li v-for="{ line, name } in event.lines" :key="line.recipient.id" class="flex min-w-0 items-center">
          <bdi class="min-w-0">{{ name }}</bdi>
          <IconButton v-if="editable" icon="close" :label="t('told.removeFrom', { event: t(event.text), recipient: name })" @click="emit('remove', line)" />
        </li>
      </ul>
    </li>
  </ul>
</template>
