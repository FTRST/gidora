<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import { useRoleName } from '../issues/names'
import AppButton from '../ui/AppButton.vue'
import PersonPicker from './PersonPicker.vue'
import { isolate, permissionGroups, usePermissionNames } from './schemes'

type Reason = Schemas['AccessReason']
const props = defineProps<{ project: string; roles: Schemas['ProjectRole'][] }>()
const { t } = useI18n()
const label = usePermissionNames()
const roleName = useRoleName()
const person = ref('')
const found = ref<Schemas['ProjectAccess']['permissions']>()
const busy = ref(false)
const error = ref('')
const keys = permissionGroups.flatMap((g) => g.keys)
const rank = (key: string) => keys.includes(key) ? keys.indexOf(key) : keys.length // what no scheme can grant comes last
const sorted = computed(() => found.value?.toSorted((a, b) => rank(a.permission) - rank(b.permission)))
let latest = 0
watch(person, () => {
  latest++
  found.value = undefined
  error.value = ''
})

function text(r: Reason) {
  const role = isolate(roleName(props.roles.find((x) => x.name === r.role) ?? { name: r.role }))
  const group = isolate(r.group)
  switch (r.type) {
    case 'administrator': return t('people.admin')
    case 'projectRole': return r.group ? t('access.roleThrough', { role, group }) : t('access.role', { role })
    case 'group': return t('access.group', { group })
    case 'user': return t('access.user')
    case 'projectLead': return t('access.lead')
    case 'reporter': return t('access.reporter')
    case 'userCustomField': return t('access.field', { field: isolate(r.field) })
    case 'assignee': return t('access.assignee')
  }
}

async function show() {
  if (busy.value) return
  error.value = person.value ? '' : 'groups.choose'
  if (error.value) return focusError('#access')
  const mine = ++latest
  busy.value = true
  try {
    const { data } = await api.GET('/rest/gidora/1/project/{projectIdOrKey}/access', {
      params: { path: { projectIdOrKey: props.project }, query: { accountId: person.value } },
    })
    if (mine !== latest) return
    found.value = data?.permissions
    if (!data) error.value = 'error.title'
  } catch {
    if (mine === latest) error.value = 'error.title'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <h3 class="mt-4 font-bold">{{ t('access.title') }}</h3>
  <p class="mb-3 max-w-prose">{{ t('access.about') }}</p>
  <form id="access" novalidate @submit.prevent="show">
    <PersonPicker v-model="person" :error="error === 'groups.choose' ? t(error) : ''" />
    <AppButton type="submit">{{ t('access.show') }}</AppButton>
  </form>
  <p role="alert" class="font-bold text-accent">{{ error && error !== 'groups.choose' ? t(error) : '' }}</p>
  <div role="status"><p v-if="found && !found.length" class="mt-3 max-w-prose">{{ t('access.none') }}</p></div>
  <dl v-if="found?.length" class="mt-3 wrap-anywhere">
    <div v-for="p in sorted" :key="p.permission" class="border-t border-hair py-2">
      <dt class="font-bold">{{ label(p.permission) }}</dt>
      <dd v-for="(r, n) in p.reasons" :key="n">{{ text(r) }}</dd>
    </div>
  </dl>
</template>
