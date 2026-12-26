<script setup lang="ts">
// primary: the one main action. danger: a main action that destroys something.
withDefaults(defineProps<{ variant?: 'primary' | 'secondary' | 'danger'; type?: 'button' | 'submit'; disabled?: boolean }>(), {
  variant: 'secondary',
  type: 'button',
})
const colors = {
  primary: 'border-accent bg-accent text-accent-ink enabled:hover:border-accent-hover enabled:hover:bg-accent-hover',
  secondary: 'border-rule bg-bg text-ink enabled:hover:bg-accent-soft',
  danger: 'border-accent bg-bg text-accent enabled:hover:bg-accent-soft',
}
</script>

<template>
  <button
    :type="type"
    :disabled="disabled"
    :class="colors[variant]"
    class="inline-flex min-h-11 cursor-pointer items-center justify-center gap-2 rounded border px-4 font-bold disabled:cursor-not-allowed disabled:border-hair disabled:bg-tag disabled:text-muted"
  >
    <slot />
  </button>
</template>
