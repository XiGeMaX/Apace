<script setup lang="ts">
const props = withDefaults(
  defineProps<{
    modelValue?: string | number;
    type?: string;
    placeholder?: string;
    disabled?: boolean;
    required?: boolean;
    spellcheck?: boolean;
    min?: string | number;
    max?: string | number;
    step?: string | number;
    inputMode?:
      | "decimal"
      | "email"
      | "none"
      | "numeric"
      | "search"
      | "tel"
      | "text"
      | "url";
    ariaLabel?: string;
    modelModifiers?: { number?: boolean };
  }>(),
  { type: "text" },
);

const emit = defineEmits<{
  "update:modelValue": [value: string | number];
}>();

function update(event: Event) {
  const input = event.target as HTMLInputElement;
  if (props.modelModifiers?.number) {
    emit("update:modelValue", Number.isNaN(input.valueAsNumber) ? "" : input.valueAsNumber);
    return;
  }
  emit("update:modelValue", input.value);
}
</script>

<template>
  <input
    class="ui-input"
    :type="type"
    :value="modelValue"
    :placeholder="placeholder"
    :disabled="disabled"
    :required="required"
    :spellcheck="spellcheck"
    :min="min"
    :max="max"
    :step="step"
    :inputmode="inputMode"
    :aria-label="ariaLabel"
    @input="update"
  />
</template>
