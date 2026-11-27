<script setup lang="ts">
import { AlertTriangle, X } from "lucide-vue-next";
import {
  nextTick,
  onBeforeUnmount,
  useId,
  useTemplateRef,
  watch,
} from "vue";
import { useI18n } from "vue-i18n";
import { restoreFocus as restoreElementFocus, trapFocus } from "../lib/focus";
import { enterSurface, leaveSurface } from "../lib/motion";
import { useBodyScrollLock } from "../lib/scroll-lock";
import UiButton from "./UiButton.vue";
import UiIconButton from "./UiIconButton.vue";

const props = withDefaults(
  defineProps<{
    open: boolean;
    title: string;
    description: string;
    confirmLabel?: string;
    cancelLabel?: string;
    tone?: "danger" | "primary";
    busy?: boolean;
  }>(),
  {
    tone: "danger",
    busy: false,
  },
);

const emit = defineEmits<{
  cancel: [];
  confirm: [];
}>();
const { t } = useI18n();

const overlay = useTemplateRef<HTMLElement>("overlay");
const panel = useTemplateRef<HTMLElement>("panel");
const titleId = useId();
const descriptionId = useId();
const inertStates = new Map<HTMLElement, boolean>();
let previousFocus: HTMLElement | null = null;

useBodyScrollLock(() => props.open);

watch(
  () => props.open,
  async (open) => {
    if (open) {
      previousFocus =
        document.activeElement instanceof HTMLElement
          ? document.activeElement
          : null;
      await nextTick();
      isolateBackground();
      panel.value
        ?.querySelector<HTMLElement>("[data-confirm-cancel]")
        ?.focus();
      return;
    }

    restoreBackground();
  },
  { immediate: true },
);

onBeforeUnmount(restoreBackground);

function isolateBackground() {
  for (const child of document.body.children) {
    if (!(child instanceof HTMLElement) || child === overlay.value) continue;
    inertStates.set(child, child.inert);
    child.inert = true;
  }
}

function restoreBackground() {
  for (const [element, inert] of inertStates) {
    if (element.isConnected) element.inert = inert;
  }
  inertStates.clear();
}

function restoreFocus() {
  const focusTarget = previousFocus;
  previousFocus = null;
  restoreElementFocus(focusTarget);
}

function cancel() {
  if (props.busy) return;
  emit("cancel");
}

function confirm() {
  if (props.busy) return;
  emit("confirm");
}
</script>

<template>
  <Teleport to="body">
    <Transition
      :css="false"
      @enter="enterSurface"
      @leave="leaveSurface"
      @after-leave="restoreFocus"
    >
      <div
        v-if="open"
        ref="overlay"
        class="overlay overlay--confirm"
        @click.self="cancel"
        @keydown.esc.stop.prevent="cancel"
        @keydown.tab="trapFocus($event, panel ?? undefined)"
      >
        <section
          ref="panel"
          class="qr-dialog confirm-dialog"
          data-motion-panel
          role="dialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          :aria-describedby="descriptionId"
          :aria-busy="busy || undefined"
        >
          <header class="qr-dialog__header">
            <h2 :id="titleId">{{ title }}</h2>
            <UiIconButton
              :label="$t('common.close')"
              :disabled="busy"
              @click="cancel"
            >
              <X :size="18" />
            </UiIconButton>
          </header>

          <div class="confirm-dialog__body">
            <span
              class="confirm-dialog__signal"
              :class="`confirm-dialog__signal--${tone}`"
              aria-hidden="true"
            >
              <AlertTriangle :size="20" />
            </span>
            <p :id="descriptionId">{{ description }}</p>
          </div>

          <footer class="qr-dialog__footer button-group">
            <UiButton
              variant="secondary"
              data-confirm-cancel
              :disabled="busy"
              @click="cancel"
            >
              {{ cancelLabel ?? $t("common.cancel") }}
            </UiButton>
            <UiButton
              :variant="tone"
              :busy="busy"
              @click="confirm"
            >
              {{ busy ? $t("common.processing") : confirmLabel ?? $t("common.confirm") }}
            </UiButton>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
