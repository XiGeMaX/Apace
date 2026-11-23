<script setup lang="ts">
withDefaults(
  defineProps<{
    label: string;
    hint?: string;
    hideLabel?: boolean;
  }>(),
  { hideLabel: false },
);
</script>

<template>
  <label class="field ui-field">
    <span :class="{ 'sr-only': hideLabel }">{{ label }}</span>
    <slot />
    <small v-if="hint">{{ hint }}</small>
  </label>
</template>
