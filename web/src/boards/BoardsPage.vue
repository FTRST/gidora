<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api, type Schemas } from '../api/client'
import { catchFocus } from '../app/focus'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import AppDialog from '../ui/AppDialog.vue'
import EmptyState from '../ui/EmptyState.vue'
import LoadingSpinner from '../ui/LoadingSpinner.vue'
import PageHeader from '../ui/PageHeader.vue'
import QuickFilters from './QuickFilters.vue'
import BoardDialog from './BoardDialog.vue'

type Board = Schemas['ProjectBoard']
const { t } = useI18n()
const route = useRoute()
const project = computed(() => String(route.params.key))
const boards = shallowRef<Board[]>([])
const status = ref<'loading' | 'ready' | 'denied' | 'missing' | 'failed'>('loading')
const notice = ref('')

async function load() {
  const wanted = project.value
  try {
    const { data, response } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/boards', { params: { path: { projectIdOrKey: wanted } } })
    if (wanted !== project.value) return
    boards.value = data?.values ?? []
    status.value = data ? 'ready' : response.status === 404 ? 'missing' : response.status === 403 ? 'denied' : 'failed'
  } catch {
    if (wanted === project.value) status.value = 'failed'
  }
}
watch(project, () => {
  status.value = 'loading'
  notice.value = ''
  void load()
}, { immediate: true })

// Only another board than the first one has its ID in the address.
const address = (board: Board) => ({ path: '/board', query: { project: project.value, ...(board !== boards.value[0] && { board: board.id }) } })

const expanded = ref<number>()
const editing = ref(false)
const chosen = shallowRef<Board>()
function edit(board?: Board) {
  chosen.value = board
  editing.value = true
}
function saved(board: Board) {
  notice.value = t(chosen.value ? 'boards.saved' : 'boards.created', { name: isolate(board.name) })
  boards.value = chosen.value ? boards.value.map((b) => b.id === board.id ? board : b) : [...boards.value, board]
}

const asking = ref(false)
const error = ref('')
let busy = false
function ask(board: Board) {
  chosen.value = board
  error.value = ''
  asking.value = true
}
async function remove() {
  if (busy) return
  busy = true
  error.value = ''
  const board = chosen.value!
  try {
    const { response } = await api.DELETE('/rest/agile/1.0/board/{boardId}', { params: { path: { boardId: board.id } } })
    // 404: someone else deleted it, which is just as good.
    if (response.status === 204 || response.status === 404) {
      asking.value = false
      notice.value = t('boards.deleted', { name: isolate(board.name) })
      await load()
      void catchFocus(() => document.querySelector<HTMLElement>('main h1'))
    } else error.value = response.status === 403 ? 'boards.notDeleted' : 'error.text'
  } catch {
    error.value = 'error.text'
  } finally {
    busy = false
  }
}
const link = 'inline-flex min-h-11 items-center font-bold text-accent underline'
</script>

<template>
  <PageHeader :title="t('boards.title')">
    <RouterLink v-if="status !== 'missing'" :class="link" :to="`/projects/${project}`">{{ t('issue.project') }}</RouterLink>
    <AppButton v-if="status === 'ready'" @click="edit()">{{ t('boards.create') }}</AppButton>
  </PageHeader>
  <LoadingSpinner v-if="status === 'loading'" />
  <EmptyState v-else-if="status === 'missing'" :title="t('project.notFound')" :text="t('project.notFoundText')" />
  <p v-else-if="status === 'denied'" class="max-w-prose">{{ t('boards.denied') }}</p>
  <EmptyState v-else-if="status === 'failed'" :title="t('error.title')" :text="t('error.text')"><AppButton @click="load">{{ t('error.retry') }}</AppButton></EmptyState>
  <div v-else class="max-w-3xl wrap-anywhere">
    <p class="mb-4 max-w-prose">{{ t('boards.about') }}</p>
    <p role="status" class="mb-3 font-bold">{{ notice }}</p>
    <ul class="border-b border-hair">
      <li v-for="board in boards" :key="board.id" class="border-t border-hair py-3">
        <RouterLink :class="link" :to="address(board)"><bdi class="min-w-0">{{ board.name }}</bdi></RouterLink>
        <p class="mb-3 text-muted"><bdi v-if="board.jql" dir="ltr">{{ board.jql }}</bdi><template v-else>{{ t('boards.noFilter') }}</template></p>
        <div class="flex flex-wrap items-center gap-2">
          <AppButton :aria-label="`${t('boards.edit')} · ${isolate(board.name)}`" @click="edit(board)">{{ t('boards.edit') }}</AppButton>
          <AppButton v-if="boards.length > 1" :aria-label="`${t('boards.delete')} · ${isolate(board.name)}`" @click="ask(board)">{{ t('boards.delete') }}</AppButton>
          <RouterLink :class="link" class="px-2" :aria-label="`${t('columns.title')} · ${isolate(board.name)}`" :to="{ path: `/projects/${project}/columns`, query: { board: board.id } }">{{ t('columns.title') }}</RouterLink>
          <AppButton :aria-expanded="expanded === board.id" :aria-label="`${t('quick.title')} · ${isolate(board.name)}`" @click="expanded = expanded === board.id ? undefined : board.id">{{ t('quick.title') }}</AppButton>
        </div>
        <QuickFilters v-if="expanded === board.id" :board-id="board.id" />
      </li>
    </ul>
    <p v-if="boards.length === 1" class="mt-3 text-muted">{{ t('boards.last') }}</p>
  </div>
  <BoardDialog v-model:open="editing" :project="project" :board="chosen" @saved="saved" />
  <AppDialog v-model:open="asking" :title="t('boards.deleteTitle')">
    <p class="mb-3 font-bold wrap-anywhere"><bdi>{{ chosen?.name }}</bdi></p>
    <p>{{ t('boards.deleteText') }}</p>
    <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
    <template #footer="{ close }">
      <AppButton @click="close">{{ t('action.cancel') }}</AppButton>
      <AppButton variant="danger" @click="remove">{{ t('boards.delete') }}</AppButton>
    </template>
  </AppDialog>
</template>
