<script setup lang="ts" generic="T extends string | number">
import { useId } from 'vue'
import AppIcon, { type IconName } from './AppIcon.vue'

// One icon out of a few. The labels are for screen readers.
defineProps<{ label: string; options: readonly { value: T; label: string; icon: IconName }[] }>()
const model = defineModel<T>({ required: true })
const name = useId()
</script>

<template>
  <fieldset class="pb-4">
    <legend class="pb-1 font-bold">{{ label }}</legend>
    <div class="flex flex-wrap gap-1">
      <label v-for="o in options" :key="o.value" class="flex min-h-11 cursor-pointer items-center gap-2 rounded border px-2 hover:bg-tag" :class="o.value === model ? 'border-accent' : 'border-hair'">
        <input v-model="model" type="radio" :name="name" :value="o.value" :aria-label="o.label" class="size-5 shrink-0 accent-accent" />
        <AppIcon :name="o.icon" />
      </label>
    </div>
  </fieldset>
</template>
