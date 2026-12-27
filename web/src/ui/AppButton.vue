<script setup lang="ts">
// primary: the one main action. danger: a main action that destroys something.
withDefaults(defineProps<{ href?: string; variant?: 'primary' | 'secondary' | 'danger'; type?: 'button' | 'submit'; disabled?: boolean }>(), {
  variant: 'secondary',
  type: 'button',
})
const colors = {
  primary: 'border-accent bg-accent text-accent-ink enabled:hover:border-accent-hover enabled:hover:bg-accent-hover',
  secondary: 'border-rule bg-bg text-ink enabled:hover:bg-accent-soft',
  danger: 'border-accent bg-bg text-accent enabled:hover:bg-accent-soft',
}
const classes = 'inline-flex min-h-11 max-w-full cursor-pointer items-center justify-center gap-2 rounded border px-4 font-bold wrap-anywhere disabled:cursor-not-allowed disabled:border-hair disabled:bg-tag disabled:text-muted'
</script>

<template>
  <a v-if="href" data-button :href="href" :class="[classes, colors.secondary]" class="hover:bg-accent-soft"><slot /></a>
  <button v-else :type="type" :disabled="disabled" :class="[classes, colors[variant]]"><slot /></button>
</template>
