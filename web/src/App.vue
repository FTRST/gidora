<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import NavLinks from './app/NavLinks.vue'
import { pageTitle } from './app/title'
import { languages, type Locale } from './i18n'
import { useLocaleStore } from './stores/locale'
import { useSessionStore } from './stores/session'
import { themes, useThemeStore } from './stores/theme'
import AppButton from './ui/AppButton.vue'
import AppDialog from './ui/AppDialog.vue'
import ChoiceMenu from './ui/ChoiceMenu.vue'
import EmptyState from './ui/EmptyState.vue'
import IconButton from './ui/IconButton.vue'

const { t } = useI18n()
const route = useRoute()
const locale = useLocaleStore()
const theme = useThemeStore()
const session = useSessionStore()
const signedIn = computed(() => session.status === 'signedIn')
const reload = () => location.reload()
const language = computed<Locale>({ get: () => locale.locale, set: locale.choose })
const languageOptions = languages.map((l) => ({ value: l.code, label: l.name, lang: l.code }))
const themeNames = { system: 'theme.system', light: 'theme.light', dark: 'theme.dark' }
const themeOptions = computed(() => themes.map((value) => ({ value, label: t(themeNames[value]) })))
const menuOpen = ref(false)

watch([() => route.meta.title, language, pageTitle], ([title, , own]) => {
  document.title = own || title ? `${own || t(title)} · Gidora` : 'Gidora'
}, { immediate: true, flush: 'post' })

const router = useRouter()
// When the session ends, ask to sign in and then come back here.
watch(() => session.status, (status) => {
  if (status === 'signedOut' && route.matched.length > 0 && !route.meta.public) void router.push({ path: '/sign-in', query: { to: route.fullPath } })
})

// After moving to another page, start keyboards and screen readers at its heading.
router.afterEach(async (to, from, failure) => {
  menuOpen.value = false
  if (!failure && to.path !== from.path) pageTitle.value = ''
  if (failure || from.matched.length === 0 || to.path === from.path) return
  await nextTick()
  requestAnimationFrame(() => document.querySelector<HTMLElement>('main h1')?.focus({ preventScroll: true }))
})
</script>

<template>
  <div class="flex min-h-dvh flex-col">
    <a href="#main" class="sr-only z-20 bg-bg p-3 font-bold text-accent focus:not-sr-only focus:absolute">{{ t('nav.skip') }}</a>
    <header class="flex min-h-16 items-center gap-2 border-b-4 border-rule bg-black px-2 text-white sm:px-4">
      <IconButton v-if="signedIn" class="lg:hidden" icon="menu" :label="t('nav.open')" @click="menuOpen = true" />
      <RouterLink to="/" class="px-2 text-xl font-bold tracking-wide" dir="ltr" translate="no">GID<span class="text-brand">ORA</span></RouterLink>
      <div class="ms-auto flex gap-1">
        <ChoiceMenu v-model="theme.theme" icon="theme" :label="t('theme.label')" :options="themeOptions" />
        <ChoiceMenu v-model="language" icon="globe" :label="t('language.label')" :options="languageOptions" />
        <IconButton v-if="signedIn" to="/account" icon="account" :label="t('account.title')" />
      </div>
    </header>
    <div class="flex grow">
      <nav v-if="signedIn" :aria-label="t('nav.label')" class="hidden w-60 shrink-0 border-e-4 border-rule py-4 lg:block"><NavLinks /></nav>
      <main id="main" tabindex="-1" class="min-w-0 grow px-4 py-6 outline-none sm:px-8">
        <EmptyState v-if="session.status === 'failed' && !route.meta.public" :title="t('error.title')" :text="t('error.text')"><AppButton @click="reload">{{ t('error.retry') }}</AppButton></EmptyState>
        <RouterView v-else />
      </main>
    </div>
    <AppDialog v-model:open="menuOpen" side :title="t('nav.label')"><nav :aria-label="t('nav.label')"><NavLinks /></nav></AppDialog>
  </div>
</template>
