<script setup lang="ts">
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    variant?: "primary" | "secondary" | "text" | "danger" | "nav" | "inline";
    size?: "regular" | "compact";
    type?: "button" | "submit" | "reset";
    disabled?: boolean;
    active?: boolean;
    block?: boolean;
  }>(),
  {
    variant: "secondary",
    size: "regular",
    type: "button",
    disabled: false,
    active: false,
    block: false,
  },
);

const classes = computed(() => [
  "button",
  `button--${props.variant}`,
  {
    "button--compact": props.size === "compact",
    "button--active": props.active,
    "button--block": props.block,
  },
]);
</script>

<template>
  <button :type="type" :disabled="disabled" :class="classes">
    <slot />
  </button>
</template>
