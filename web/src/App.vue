<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { languages } from './i18n'
import { useLocaleStore } from './stores/locale'

const { t } = useI18n()
const store = useLocaleStore()
const selected = computed({ get: () => store.locale, set: store.choose })
</script>

<template>
  <div class="min-h-dvh bg-stone-50 text-stone-900 dark:bg-stone-950 dark:text-stone-100">
    <main class="mx-auto grid max-w-xl gap-6 px-4 py-16">
      <h1 class="text-3xl font-semibold">Gidora</h1>
      <p class="text-lg">{{ t('home.summary') }}</p>
      <p>{{ t('home.status') }}</p>
      <div class="grid max-w-xs gap-1">
        <label for="language" class="font-medium">{{ t('language.label') }}</label>
        <select
          id="language"
          v-model="selected"
          class="min-h-11 rounded border border-stone-500 bg-white px-3 dark:bg-stone-900"
        >
          <option v-for="l in languages" :key="l.code" :value="l.code" :lang="l.code">{{ l.name }}</option>
        </select>
      </div>
    </main>
  </div>
</template>
