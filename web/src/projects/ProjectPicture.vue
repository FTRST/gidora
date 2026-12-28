<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { typeIcons } from '../issues/typeIcons'
import IconChoice from '../ui/IconChoice.vue'

// Chooses a project's picture: the first letter of the name (drawing 1), another
// drawing, or the upload the project shows already.
const props = defineProps<{ name: string; upload?: { id: number; url?: string } }>()
const model = defineModel<number>({ required: true })
const { t } = useI18n()
const options = computed(() => [
  { value: 1, label: t('project.pictureLetter'), text: [...props.name.trim()][0]?.toLocaleUpperCase() ?? '?' },
  ...(props.upload ? [{ value: props.upload.id, label: t('project.pictureUploaded'), image: props.upload.url }] : []),
  ...typeIcons.slice(1).map((x, i) => ({ value: i + 2, label: t(x.label), icon: x.icon })),
])
</script>

<template>
  <IconChoice v-model="model" :label="t('project.picture')" :options="options" />
</template>
