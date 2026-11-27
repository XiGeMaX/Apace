<script setup lang="ts">
import { useTemplateRef } from "vue";
import { useSlidingIndicator } from "../composables/useSlidingIndicator";

export type SegmentItem = {
  value: string;
  label: string;
};

const props = withDefaults(
  defineProps<{
    modelValue: string;
    items: SegmentItem[];
    label: string;
    compact?: boolean;
  }>(),
  { compact: false },
);

const emit = defineEmits<{
  "update:modelValue": [value: string];
}>();

const container = useTemplateRef<HTMLElement>("container");
const indicator = useTemplateRef<HTMLElement>("indicator");
const { indicatorReady } = useSlidingIndicator({
  container,
  indicator,
  itemSelector: "button",
  activeSelector: 'button[aria-pressed="true"]',
  activeKey: () => props.modelValue,
  itemKey: () => props.items.map((item) => `${item.value}:${item.label}`).join("|"),
});
</script>

<template>
  <div
    ref="container"
    class="segmented ui-segmented"
    :class="{ 'ui-segmented--compact': compact }"
    role="group"
    :aria-label="label"
  >
    <span
      ref="indicator"
      class="ui-segmented__indicator"
      :class="{ 'ui-segmented__indicator--ready': indicatorReady }"
      aria-hidden="true"
    ></span>
    <button
      v-for="item in items"
      :key="item.value"
      type="button"
      :class="{ active: modelValue === item.value }"
      :aria-pressed="modelValue === item.value"
      @click="emit('update:modelValue', item.value)"
    >
      {{ item.label }}
    </button>
  </div>
</template>
