<script setup lang="ts">
import { Check, ChevronDown } from "lucide-vue-next";
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { enterPopover, leavePopover } from "../lib/motion";

export interface SelectOption {
  value: string | number;
  label: string;
  detail?: string;
  disabled?: boolean;
}

const props = withDefaults(
  defineProps<{
    modelValue: string | number;
    options: SelectOption[];
    label: string;
    placeholder?: string;
    disabled?: boolean;
  }>(),
  {
    disabled: false,
  },
);

const emit = defineEmits<{
  "update:modelValue": [value: string | number];
}>();
const { t } = useI18n();

const trigger = ref<HTMLButtonElement>();
const panel = ref<HTMLElement>();
const open = ref(false);
const activeIndex = ref(-1);
const panelStyle = ref<Record<string, string>>({});
const listboxID = `ui-select-${crypto.randomUUID()}`;
let typeahead = "";
let typeaheadTimer = 0;

const selectedOption = computed(() =>
  props.options.find((option) => option.value === props.modelValue),
);
const placeholderText = computed(
  () => props.placeholder ?? t("common.selectPlaceholder"),
);
const selectedIndex = computed(() =>
  props.options.findIndex((option) => option.value === props.modelValue),
);
const activeDescendant = computed(() =>
  open.value && activeIndex.value >= 0 ? optionID(activeIndex.value) : undefined,
);

function optionID(index: number) {
  return `${listboxID}-option-${index}`;
}

function isSelected(option: SelectOption) {
  return option.value === props.modelValue;
}

function isEnabled(index: number) {
  return Boolean(props.options[index]) && !props.options[index].disabled;
}

function firstEnabledIndex() {
  return props.options.findIndex((option) => !option.disabled);
}

function lastEnabledIndex() {
  for (let index = props.options.length - 1; index >= 0; index -= 1) {
    if (isEnabled(index)) return index;
  }
  return -1;
}

function setActiveIndex(index: number) {
  activeIndex.value = index;
  void nextTick(scrollActiveOptionIntoView);
}

function moveActive(step: 1 | -1) {
  if (!props.options.length) return;
  let index = activeIndex.value;
  for (let attempt = 0; attempt < props.options.length; attempt += 1) {
    index = (index + step + props.options.length) % props.options.length;
    if (isEnabled(index)) {
      setActiveIndex(index);
      return;
    }
  }
}

function scrollActiveOptionIntoView() {
  if (!panel.value || activeIndex.value < 0) return;
  panel.value
    .querySelector<HTMLElement>(`#${CSS.escape(optionID(activeIndex.value))}`)
    ?.scrollIntoView({ block: "nearest" });
}

function updatePanelPosition() {
  const rect = trigger.value?.getBoundingClientRect();
  if (!rect) return;
  const gutter = 8;
  const viewportPadding = 10;
  const desiredHeight = Math.min(320, Math.max(72, props.options.length * 52 + 12));
  const belowSpace = window.innerHeight - rect.bottom - gutter - viewportPadding;
  const aboveSpace = rect.top - gutter - viewportPadding;
  const placeAbove = belowSpace < Math.min(desiredHeight, 220) && aboveSpace > belowSpace;
  const availableSpace = Math.max(0, placeAbove ? aboveSpace : belowSpace);
  const height = Math.min(desiredHeight, availableSpace);
  const top = placeAbove ? rect.top - gutter - height : rect.bottom + gutter;

  panelStyle.value = {
    top: `${Math.max(viewportPadding, top)}px`,
    left: `${Math.max(
      viewportPadding,
      Math.min(rect.left, window.innerWidth - rect.width - viewportPadding),
    )}px`,
    width: `${rect.width}px`,
    maxHeight: `${Math.max(72, height)}px`,
  };
}

function openPanel() {
  if (props.disabled || !props.options.length) return;
  open.value = true;
  activeIndex.value =
    selectedIndex.value >= 0 && isEnabled(selectedIndex.value)
      ? selectedIndex.value
      : firstEnabledIndex();
}

function closePanel(restoreFocus = false) {
  if (!open.value) return;
  open.value = false;
  activeIndex.value = -1;
  if (restoreFocus) void nextTick(() => trigger.value?.focus());
}

function selectOption(index: number) {
  const option = props.options[index];
  if (!option || option.disabled) return;
  emit("update:modelValue", option.value);
  closePanel(true);
}

function handleTypeahead(event: KeyboardEvent) {
  if (!event.key || event.key.length !== 1 || event.ctrlKey || event.metaKey || event.altKey) {
    return false;
  }
  window.clearTimeout(typeaheadTimer);
  typeahead += event.key.toLocaleLowerCase();
  typeaheadTimer = window.setTimeout(() => {
    typeahead = "";
  }, 600);
  const start = activeIndex.value >= 0 ? activeIndex.value + 1 : 0;
  for (let offset = 0; offset < props.options.length; offset += 1) {
    const index = (start + offset) % props.options.length;
    const option = props.options[index];
    if (!option.disabled && option.label.toLocaleLowerCase().startsWith(typeahead)) {
      setActiveIndex(index);
      return true;
    }
  }
  return true;
}

function handleTriggerKeydown(event: KeyboardEvent) {
  if (props.disabled) return;
  if (!open.value) {
    if (["ArrowDown", "ArrowUp", "Home", "End", "Enter", " "].includes(event.key)) {
      event.preventDefault();
      openPanel();
      if (event.key === "ArrowUp" || event.key === "End") {
        setActiveIndex(lastEnabledIndex());
      }
    }
    return;
  }

  switch (event.key) {
    case "ArrowDown":
      event.preventDefault();
      moveActive(1);
      break;
    case "ArrowUp":
      event.preventDefault();
      moveActive(-1);
      break;
    case "Home":
      event.preventDefault();
      setActiveIndex(firstEnabledIndex());
      break;
    case "End":
      event.preventDefault();
      setActiveIndex(lastEnabledIndex());
      break;
    case "Enter":
    case " ":
      event.preventDefault();
      selectOption(activeIndex.value);
      break;
    case "Escape":
      event.preventDefault();
      event.stopPropagation();
      closePanel(true);
      break;
    case "Tab":
      closePanel();
      break;
    default:
      handleTypeahead(event);
  }
}

function handleDocumentPointerdown(event: PointerEvent) {
  const target = event.target as Node | null;
  if (trigger.value?.contains(target) || panel.value?.contains(target)) return;
  closePanel();
}

function addPanelListeners() {
  window.addEventListener("pointerdown", handleDocumentPointerdown);
  window.addEventListener("resize", updatePanelPosition);
  window.addEventListener("scroll", updatePanelPosition, true);
}

function removePanelListeners() {
  window.removeEventListener("pointerdown", handleDocumentPointerdown);
  window.removeEventListener("resize", updatePanelPosition);
  window.removeEventListener("scroll", updatePanelPosition, true);
}

watch(open, async (isOpen) => {
  if (isOpen) {
    addPanelListeners();
    await nextTick();
    updatePanelPosition();
    scrollActiveOptionIntoView();
    return;
  }
  removePanelListeners();
});

watch(
  () => props.options,
  () => {
    if (!open.value) return;
    updatePanelPosition();
    if (!isEnabled(activeIndex.value)) {
      setActiveIndex(firstEnabledIndex());
    }
  },
);

onBeforeUnmount(() => {
  removePanelListeners();
  window.clearTimeout(typeaheadTimer);
});
</script>

<template>
  <span class="ui-select">
    <button
      ref="trigger"
      type="button"
      class="ui-select__trigger"
      role="combobox"
      aria-haspopup="listbox"
      :aria-label="label"
      :aria-expanded="open"
      :aria-controls="listboxID"
      :aria-activedescendant="activeDescendant"
      :disabled="disabled"
      @click="open ? closePanel() : openPanel()"
      @keydown="handleTriggerKeydown"
    >
      <span
        class="ui-select__value"
        :class="{ 'ui-select__value--placeholder': !selectedOption }"
      >
        {{ selectedOption?.label ?? placeholderText }}
      </span>
      <ChevronDown
        class="ui-select__chevron"
        :class="{ 'ui-select__chevron--open': open }"
        :size="15"
        aria-hidden="true"
      />
    </button>

    <Teleport to="body">
      <Transition
        name="select-pop"
        :css="false"
        @enter="enterPopover"
        @leave="leavePopover"
      >
        <div
          v-if="open"
          :id="listboxID"
          ref="panel"
          class="ui-select__panel"
          :style="panelStyle"
          role="listbox"
          :aria-label="label"
          @pointerdown.stop
        >
          <div
            v-for="(option, index) in options"
            :id="optionID(index)"
            :key="option.value"
            class="ui-select__option"
            :class="{
              'ui-select__option--active': activeIndex === index,
              'ui-select__option--selected': isSelected(option),
            }"
            role="option"
            :aria-selected="isSelected(option)"
            :aria-disabled="option.disabled || undefined"
            @pointerenter="option.disabled ? undefined : setActiveIndex(index)"
            @click="selectOption(index)"
          >
            <span class="ui-select__option-copy">
              <strong>{{ option.label }}</strong>
              <small v-if="option.detail">{{ option.detail }}</small>
            </span>
            <Check
              v-if="isSelected(option)"
              class="ui-select__check"
              :size="15"
              aria-hidden="true"
            />
          </div>
        </div>
      </Transition>
    </Teleport>
  </span>
</template>
