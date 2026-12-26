<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Node } from './doc'
import { pictureId, pictureText, type Pictures } from './pictures'

// A picture in a text, or what is known about it if it can't be shown.
const props = defineProps<{ media: Node; pictures?: Pictures; editing?: boolean }>()
const { t } = useI18n()
const id = computed(() => pictureId(props.media))
const text = computed(() => pictureText(props.media))
const file = computed(() => props.pictures?.files().find((f) => f.id === id.value))
const name = computed(() => text.value || file.value?.filename || t('richText.picture'))
const address = computed(() => `/rest/api/3/attachment/content/${id.value}`)
const failed = ref(false)
watch(id, () => { failed.value = false })
// Deleted on this page, while the browser still shows it.
watch(file, (now, before) => {
  if (!now && before?.id === id.value) failed.value = true
})
</script>

<template>
  <div class="picture">
    <component :is="editing ? 'span' : 'a'" v-if="id && !failed" v-bind="editing ? {} : { href: address, target: '_blank', rel: 'noopener' }">
      <img :src="`/rest/api/3/attachment/thumbnail/${id}?width=1024&height=1024&fallbackToDefault=false`" :alt="name" :loading="editing ? undefined : 'lazy'" draggable="false" @error="failed = true" />
    </component>
    <!-- The file is there, but has no preview. -->
    <a v-else-if="file && !editing" :href="address" target="_blank" rel="noopener"><bdi>{{ name }}</bdi></a>
    <p v-else class="unknown">
      <bdi v-if="text || file" class="block font-bold">{{ name }}</bdi>
      <template v-if="!file">{{ t(id && pictures ? 'richText.pictureGone' : 'richText.pictureHidden') }}</template>
    </p>
  </div>
</template>
