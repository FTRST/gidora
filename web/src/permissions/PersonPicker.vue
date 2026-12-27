<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FormField from '../ui/FormField.vue'
import SearchInput from '../ui/SearchInput.vue'
import { people } from '../ui/sources'

const props = defineProps<{ error?: string; except?: string[] }>()
const person = defineModel<string>({ required: true })
const name = defineModel<string>('name')
const { t } = useI18n()
const search = computed(() => people(props.except))
</script>

<template>
  <FormField :label="t('members.person')" :error="error">
    <SearchInput v-model="person" people :search="search" @choose="name = $event.name" />
  </FormField>
</template>
