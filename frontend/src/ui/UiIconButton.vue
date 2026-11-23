<script setup lang="ts">
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    label: string;
    title?: string;
    tone?: "default" | "start" | "danger";
    size?: "regular" | "compact";
    type?: "button" | "submit" | "reset";
    disabled?: boolean;
  }>(),
  {
    tone: "default",
    size: "regular",
    type: "button",
    disabled: false,
  },
);

const classes = computed(() => [
  "icon-button",
  `icon-button--${props.tone}`,
  { "icon-button--quiet": props.size === "compact" },
]);
</script>

<template>
  <button
    :type="type"
    :disabled="disabled"
    :class="classes"
    :aria-label="label"
    :title="title ?? label"
  >
    <slot />
  </button>
</template>
