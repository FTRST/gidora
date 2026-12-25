<script setup lang="ts">
import { computed, provide, useId } from 'vue'
import { fieldKey } from './field'

// A label, one control (TextInput or SelectInput) and its messages. Works on
// its own or inside a FormRow.
const props = defineProps<{ label: string; hint?: string; error?: string }>()
const id = useId()
provide(fieldKey, {
  id,
  describedBy: computed(() => [props.hint && `${id}-hint`, props.error && `${id}-error`].filter(Boolean).join(' ') || undefined),
  invalid: computed(() => !!props.error),
})
</script>

<template>
  <div class="form-item">
    <label :for="id" class="form-label font-bold">{{ label }}</label>
    <div class="form-control"><slot /></div>
    <div class="form-message text-sm">
      <p v-if="hint" :id="`${id}-hint`" class="text-muted">{{ hint }}</p>
      <!-- Always present, so screen readers announce an error that appears. -->
      <div role="alert">
        <p v-if="error" :id="`${id}-error`" class="font-bold text-accent">{{ error }}</p>
      </div>
    </div>
  </div>
</template>
