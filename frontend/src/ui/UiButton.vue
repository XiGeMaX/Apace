<script setup lang="ts">
import { LoaderCircle } from "lucide-vue-next";
import { computed } from "vue";

const props = withDefaults(
  defineProps<{
    variant?: "primary" | "secondary" | "text" | "danger" | "nav" | "inline";
    size?: "regular" | "compact";
    type?: "button" | "submit" | "reset";
    disabled?: boolean;
    busy?: boolean;
    active?: boolean;
    block?: boolean;
  }>(),
  {
    variant: "secondary",
    size: "regular",
    type: "button",
    disabled: false,
    busy: false,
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
    "button--busy": props.busy,
  },
]);
</script>

<template>
  <button
    :type="type"
    :disabled="disabled || busy"
    :class="classes"
    :aria-busy="busy || undefined"
  >
    <LoaderCircle v-if="busy" class="button__busy-icon spin" :size="15" aria-hidden="true" />
    <slot />
  </button>
</template>
