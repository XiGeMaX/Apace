<script setup lang="ts">
withDefaults(
  defineProps<{
    modelValue: boolean;
    label: string;
    disabled?: boolean;
  }>(),
  { disabled: false },
);

const emit = defineEmits<{
  "update:modelValue": [value: boolean];
}>();
</script>

<template>
  <button
    type="button"
    class="ui-switch"
    role="switch"
    :aria-label="label"
    :title="label"
    :aria-checked="modelValue"
    :disabled="disabled"
    :class="{ 'ui-switch--on': modelValue }"
    @click="emit('update:modelValue', !modelValue)"
  >
    <span aria-hidden="true"></span>
  </button>
</template>
