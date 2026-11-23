<script setup lang="ts">
withDefaults(
  defineProps<{
    tone?: "live" | "warn" | "error" | "idle";
    label: string;
    compact?: boolean;
  }>(),
  { tone: "idle", compact: false },
);
</script>

<template>
  <span class="status-mark" :class="[`status-mark--${tone}`, { 'status-mark--compact': compact }]">
    <span class="status-mark__signal" aria-hidden="true"></span>
    <span>{{ label }}</span>
  </span>
</template>
