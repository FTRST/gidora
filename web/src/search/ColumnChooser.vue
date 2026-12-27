<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteUpdate } from 'vue-router'
import { api } from '../api/client'
import { useSessionStore } from '../stores/session'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import CheckBox from '../ui/CheckBox.vue'
import { extras, isFixed, most, type Column } from './columns'

const props = defineProps<{ all: Map<string, Column>; shown: string[]; standard: string[]; inFilter: boolean }>()
const emit = defineEmits<{ choose: [ids: string[]]; defaults: [ids: string[]] }>()
const { t, n } = useI18n()
const session = useSessionStore()
const busy = ref(false)
const failed = ref(false)
const open = ref(false)
const ids = ref<string[]>([])
const initial = ref('')
const dirty = computed(() => ids.value.join() !== initial.value)
const count = computed(() => extras(ids.value))
const list = useTemplateRef<HTMLElement>('list')
// Back must not change the columns under an open dialog.
onBeforeRouteUpdate(() => !open.value)

function start() {
  ids.value = [...props.shown]
  initial.value = ids.value.join()
  failed.value = false
  open.value = true
}
function toggle(id: string, on: boolean) {
  ids.value = on ? [...ids.value, id] : ids.value.filter((x) => x !== id)
}
async function move(index: number, by: number) {
  const to = index + by
  ids.value.splice(to, 0, ...ids.value.splice(index, 1))
  await nextTick()
  // At the end of the list the same button is disabled. Use the other one.
  const buttons = list.value?.children[to]?.querySelectorAll('button')
  const same = buttons?.[by === 1 ? 1 : 0]
  ;(same?.disabled ? buttons?.[by === 1 ? 0 : 1] : same)?.focus()
}
function apply() {
  if (count.value > most) return
  open.value = false
  emit('choose', ids.value)
}
async function applyForAll() {
  if (count.value > most || busy.value) return
  busy.value = true
  failed.value = false
  try {
    const { response } = await api.PUT('/rest/api/3/settings/columns', { body: { columns: ids.value }, parseAs: 'text' })
    if (!response.ok) throw new Error()
    open.value = false
    emit('defaults', ids.value)
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppButton aria-haspopup="dialog" @click="start">{{ t('results.columns') }}</AppButton>
  <AppDialog v-model:open="open" wide :title="t('results.choose')" :dirty="dirty">
    <form v-if="open" id="choose-columns" class="grid grid-cols-1 gap-x-8 gap-y-4 md:grid-cols-2" @submit.prevent="apply">
      <div role="group" aria-labelledby="column-fields" class="min-w-0">
        <h3 id="column-fields" class="font-bold">{{ t('results.fields') }}</h3>
        <p class="text-sm text-muted">{{ t('results.fixed') }}</p>
        <CheckBox v-for="c in all.values()" :key="c.id" :label="c.label" :disabled="isFixed(c.id)"
          :model-value="ids.includes(c.id)" @update:model-value="toggle(c.id, $event)"><bdi>{{ c.label }}</bdi></CheckBox>
      </div>
      <div class="min-w-0">
        <h3 class="font-bold">{{ t('results.order') }}</h3>
        <AppButton class="my-2" @click="ids = [...standard]">{{ t('results.default') }}</AppButton>
        <ol ref="list">
          <li v-for="(id, index) in ids" :key="id" class="border-t border-hair py-2">
            <p :id="'column-' + id" class="mb-1 wrap-anywhere"><bdi>{{ all.get(id)?.label }}</bdi></p>
            <div class="flex flex-wrap gap-2">
              <AppButton :aria-describedby="'column-' + id" :disabled="index === 0" @click="move(index, -1)">{{ t('fields.up') }}</AppButton>
              <AppButton :aria-describedby="'column-' + id" :disabled="index === ids.length - 1" @click="move(index, 1)">{{ t('fields.down') }}</AppButton>
            </div>
          </li>
        </ol>
      </div>
    </form>
    <template #footer="{ close }">
      <div class="min-w-0 grow basis-60 wrap-anywhere">
        <p v-if="inFilter" class="text-sm text-muted">{{ t('results.inFilter') }}</p>
        <p role="alert" class="font-bold text-accent">{{ count > most ? t('results.limit', { max: n(most), count: n(count) }, most) : failed ? t('issue.saveFailed') : '' }}</p>
      </div>
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton v-if="session.administrator" @click="applyForAll">{{ t('results.forAll') }}</AppButton>
      <AppButton form="choose-columns" type="submit" variant="primary">{{ t('results.apply') }}</AppButton>
    </template>
  </AppDialog>
</template>
