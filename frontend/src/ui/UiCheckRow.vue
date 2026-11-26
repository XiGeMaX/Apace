<script setup lang="ts">
import { Check } from "lucide-vue-next";
import { useI18n } from "vue-i18n";

withDefaults(
  defineProps<{
    checked: boolean;
    label: string;
    mark?: string;
    disabled?: boolean;
  }>(),
  { mark: "", disabled: false },
);

const emit = defineEmits<{
  toggle: [];
}>();
const { t } = useI18n();
</script>

<template>
  <button
    type="button"
    class="provider-multi-row ui-check-row"
    role="checkbox"
    :aria-label="label"
    :aria-checked="checked"
    :disabled="disabled"
    :class="{ selected: checked }"
    @click="emit('toggle')"
  >
    <span class="ui-check-row__box" aria-hidden="true">
      <Check v-if="checked" :size="12" :stroke-width="2.4" />
    </span>
    <span v-if="mark" class="provider-multi-row__mark">{{ mark }}</span>
    <span>{{ label }}</span>
    <span class="provider-multi-row__state">
      {{ checked ? t("common.selected") : t("common.notSelected") }}
    </span>
  </button>
</template>
