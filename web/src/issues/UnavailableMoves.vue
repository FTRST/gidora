<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { useRuleText } from '../workflows/rules'
import { useNames } from './names'

// The moves that the reader can't make, and what each one needs.
const props = defineProps<{ issue: string }>()
const { t } = useI18n()
const name = useNames()
const { need } = useRuleText()
const moves = ref<Schemas['UnavailableMove'][]>([])
const failed = ref(false)
let latest = 0
watch(() => props.issue, async (issueIdOrKey) => {
  const mine = ++latest
  moves.value = []
  failed.value = false
  let found: typeof moves.value | undefined
  try {
    found = (await api.GET('/rest/gidora/1/issue/{issueIdOrKey}/unavailable-moves', { params: { path: { issueIdOrKey } } })).data?.moves
  } catch {
    // Said below, like any other failure.
  }
  if (mine !== latest) return
  failed.value = !found
  moves.value = found ?? []
}, { immediate: true })
</script>

<template>
  <div class="mt-3 text-sm wrap-anywhere">
    <p role="status" :class="{ 'font-bold': moves.length }">{{ failed ? t('issue.whyFailed') : moves.length ? t('issue.unavailable') : '' }}</p>
    <ul v-if="moves.length">
      <li v-for="m in moves" :key="m.id" class="border-t border-hair py-2">
        <p><bdi class="font-bold">{{ name('status', m.to.name) }}</bdi><template v-if="m.name !== m.to.name"> · <bdi>{{ m.name }}</bdi></template></p>
        <p v-for="(n, i) in m.needs" :key="i" class="text-muted">{{ need(n) }}</p>
      </li>
    </ul>
  </div>
</template>
