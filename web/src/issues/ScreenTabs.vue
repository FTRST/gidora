<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import type { Errors } from './useIssue'

const props = defineProps<{ fields: { key: string; tab?: string }[]; errors?: Errors }>()
const { t } = useI18n()
const id = useId()
const tabs = computed(() => [...new Set(props.fields.flatMap(f => f.tab ? [f.tab] : []))])
const membership = computed(() => new Map(props.fields.map(f => [f.key, f.tab || tabs.value[0]])))
const selected = ref('')
const active = computed(() => tabs.value.includes(selected.value) ? selected.value : tabs.value[0])
const bad = (tab: string) => props.fields.some(f => membership.value.get(f.key) === tab && props.errors?.[f.key])
watch(() => props.errors, () => {
  const first = tabs.value.find(bad)
  if (first) selected.value = first
})

function navigate(event: KeyboardEvent, index: number) {
  if (event.isComposing) return
  const step = document.documentElement.dir === 'rtl' ? -1 : 1
  const count = tabs.value.length
  const next = { ArrowRight: index + step, ArrowLeft: index - step, Home: 0, End: count - 1 }[event.key]
  if (next == null) return
  event.preventDefault()
  const target = (next + count) % count
  selected.value = tabs.value[target]!
  document.getElementById(id + '-tab-' + target)?.focus()
}
</script>

<template>
  <slot v-if="tabs.length < 2" :includes="(_key: string) => true" />
  <div v-else class="min-w-0">
    <div role="tablist" :aria-label="t('issue.details')" class="mb-4 flex max-w-full gap-2 overflow-x-auto p-1">
      <AppButton v-for="(tab, i) in tabs" :id="id + '-tab-' + i" :key="tab" role="tab"
        :aria-selected="active === tab" :aria-controls="id + '-panel-' + i" :tabindex="active === tab ? 0 : -1"
        class="shrink-0" :class="active === tab && 'border-b-4 underline'" @click="selected = tab" @keydown="navigate($event, i)">
        <bdi>{{ tab }}</bdi> <span v-if="bad(tab)" class="text-accent">{{ t('screens.tabError') }}</span>
      </AppButton>
    </div>
    <div v-for="(tab, i) in tabs" v-show="active === tab" :id="id + '-panel-' + i" :key="tab" role="tabpanel"
      :aria-labelledby="id + '-tab-' + i" tabindex="0">
      <slot :includes="(key: string) => membership.get(key) === tab" />
    </div>
  </div>
</template>
