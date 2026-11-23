<script setup lang="ts">
export type SegmentItem = {
  value: string;
  label: string;
};

withDefaults(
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
</script>

<template>
  <div
    class="segmented ui-segmented"
    :class="{ 'ui-segmented--compact': compact }"
    role="group"
    :aria-label="label"
  >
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
