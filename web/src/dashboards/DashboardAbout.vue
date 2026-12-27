<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Schemas } from '../api/client'
import { isolate } from '../permissions/schemes'
import { useShareName } from '../search/share'
import { useSessionStore } from '../stores/session'

// Says whose dashboard this is and who else sees it.
defineProps<{ dashboard: Schemas['Dashboard'] }>()
const { t } = useI18n()
const session = useSessionStore()
const shareName = useShareName()
</script>

<template>
  <div class="text-sm text-muted">
    <p>
      {{ dashboard.owner?.accountId === session.user?.accountId ? t('dashboard.mine') : t('filter.owner', { name: isolate(dashboard.owner?.displayName) }) }}<template v-if="dashboard.owner?.active === false"> · {{ t('people.inactive') }}</template>
    </p>
    <p>{{ dashboard.sharePermissions?.length ? t('filter.sharedList', { list: dashboard.sharePermissions.map(shareName).join(' · ') }) : t('filter.private') }}</p>
  </div>
</template>
