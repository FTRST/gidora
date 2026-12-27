<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Schemas } from '../api/client'
import { focusError } from '../app/focus'
import ChangeItems from '../issues/ChangeItems.vue'
import IssuePicker from '../issues/IssuePicker.vue'
import { isolate } from '../permissions/schemes'
import AppButton from '../ui/AppButton.vue'
import FormActions from '../ui/FormActions.vue'
import FormRow from '../ui/FormRow.vue'
import type { Rule } from './rules'
import ServerText from './ServerText.vue'

// Shows what the saved rule would do to an issue now. Its page makes a new one
// when the rule changes, so no result outlives what it is about.
const props = defineProps<{ project: string; rule: Rule }>()
const { t } = useI18n()
const issue = ref('')
const query = ref('')
const missing = ref(false)
const trying = ref(false)
const error = ref('')
const result = ref<{ issue: string; trial: Schemas['AutomationTrial'] }>()

async function submit() {
  if (trying.value) return
  missing.value = !props.rule.schedule && !issue.value
  error.value = ''
  result.value = undefined
  if (missing.value) return focusError('#rule-trial')
  const chosen = issue.value
  trying.value = true
  try {
    const { data, response } = await api.POST('/rest/gidora/1/project/{projectIdOrKey}/rule/{id}/try', {
      params: { path: { projectIdOrKey: props.project, id: props.rule.id } }, body: props.rule.schedule ? {} : { issue: chosen },
    })
    if (data) result.value = { issue: chosen, trial: data }
    else error.value = [403, 404, 409].includes(response.status) ? 'automation.tryGone' : 'automation.tryFailed'
  } catch {
    error.value = 'automation.tryFailed'
  }
  trying.value = false
}
</script>

<template>
  <section class="mt-8">
    <h2 class="mb-2 text-lg">{{ t('automation.try') }}</h2>
    <p class="mb-4 max-w-prose text-muted">{{ t(rule.schedule ? 'automation.trySchedule' : 'automation.tryAbout') }}</p>
    <form id="rule-trial" novalidate @submit.prevent="submit">
      <AppButton v-if="rule.schedule" class="mb-4" type="submit">{{ t('automation.tryNow') }}</AppButton>
      <FormRow v-else>
        <IssuePicker v-model="issue" v-model:query="query" :project="project" :error="missing && !issue ? t('links.choose') : undefined" />
        <FormActions><AppButton type="submit">{{ t('automation.tryNow') }}</AppButton></FormActions>
      </FormRow>
    </form>
    <div role="status">
      <p v-if="trying">{{ t('automation.trying') }}</p>
      <div v-else-if="result" class="border-s-4 border-rule ps-3">
        <p v-if="result.issue" class="font-bold"><bdi>{{ result.issue }}</bdi></p>
        <template v-if="result.trial.problem">
          <p class="font-bold">{{ result.trial.action ? t('automation.wouldFail', { number: result.trial.action }) : t('automation.wouldNotWork') }}</p>
          <ServerText :text="result.trial.problem" />
        </template>
        <template v-else-if="result.trial.total !== undefined">
          <p class="font-bold">{{ t('automation.matchCount', { total: result.trial.total }) }}</p>
          <ul>
            <li v-for="key in result.trial.keys" :key="key">
              <RouterLink :to="'/browse/' + key" class="inline-flex min-h-11 items-center font-bold text-accent underline"><bdi>{{ key }}</bdi></RouterLink>
            </li>
          </ul>
        </template>
        <p v-else-if="!result.trial.matches">{{ t('automation.noMatch') }}</p>
        <p v-else-if="!result.trial.changes.length && !result.trial.comments && !result.trial.notify && !result.trial.hosts">{{ t('automation.noChange') }}</p>
        <template v-else-if="result.trial.changes.length || result.trial.comments">
          <p>{{ t('automation.wouldChange') }}</p>
          <ChangeItems v-if="result.trial.changes.length" :items="result.trial.changes" />
          <p v-if="result.trial.comments">{{ t('automation.newComments', { count: result.trial.comments }) }}</p>
        </template>
        <p v-if="result.trial.notify">{{ t('automation.wouldNotify') }}</p>
        <p v-for="(host, i) in result.trial.hosts" :key="i">{{ t('automation.sendTo', { host: isolate(host) }) }}</p>
      </div>
    </div>
    <p role="alert" class="font-bold text-accent">{{ error && t(error) }}</p>
  </section>
</template>
