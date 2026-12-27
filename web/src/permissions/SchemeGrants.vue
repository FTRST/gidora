<script setup lang="ts">
import { collator } from '../i18n'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import IconButton from '../ui/IconButton.vue'
import { grantKinds, leadRole, permissionGroups, usePermissionNames, type Grant } from './schemes'

// Who holds each permission. With `editable`, each holder can lose it.
const props = defineProps<{ grants: Grant[]; holderName: (g: Grant) => string; heading: 'h2' | 'h3'; editable?: boolean }>()
const emit = defineEmits<{ take: [Grant] }>()
const { t } = useI18n()
const label = usePermissionNames()
const always = (g: Grant) => g.holder?.type === 'projectRole' && g.holder.value === leadRole
const order = (g: Grant) => grantKinds.findIndex((kind) => kind === g.holder?.type)
const groups = computed(() => permissionGroups.map(({ title, keys }) => ({
  title,
  permissions: keys.map((key) => ({
    key,
    holders: props.grants.filter((g) => g.permission === key).map((grant) => ({ grant, name: props.holderName(grant) }))
      .sort((a, b) => order(a.grant) - order(b.grant) || collator.value.compare(a.name, b.name)),
  })),
})))
</script>

<template>
  <section v-for="group in groups" :key="group.title" class="mt-4 min-w-0 wrap-anywhere">
    <component :is="heading" :class="heading === 'h2' ? 'text-lg' : 'font-bold'">{{ t(group.title) }}</component>
    <ul>
      <li v-for="p in group.permissions" :key="p.key" class="border-t border-hair py-2">
        <p class="font-bold">{{ label(p.key) }}</p>
        <p v-if="editable" class="text-sm text-muted">{{ label(p.key, true) }}</p>
        <p v-if="!p.holders.length" class="text-muted">{{ t('schemes.nobody') }}</p>
        <ul v-else class="flex flex-wrap gap-x-4">
          <li v-for="{ grant, name } in p.holders" :key="grant.id" class="flex min-w-0 items-center">
            <bdi class="min-w-0">{{ name }}</bdi>
            <IconButton v-if="editable && !always(grant)" icon="close" :label="t('schemes.takeFrom', { permission: label(p.key), holder: name })" @click="emit('take', grant)" />
          </li>
        </ul>
      </li>
    </ul>
  </section>
</template>
