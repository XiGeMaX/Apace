<script setup lang="ts">
import { Download, X } from "lucide-vue-next";
import QRCode from "qrcode";
import { nextTick, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { trapFocus } from "../lib/focus";
import { enterSurface, leaveSurface } from "../lib/motion";
import UiButton from "../ui/UiButton.vue";
import UiIconButton from "../ui/UiIconButton.vue";

const props = defineProps<{
  open: boolean;
  title: string;
  url: string;
}>();
const emit = defineEmits<{
  close: [];
  copy: [url: string];
}>();
const { t } = useI18n();

const image = ref("");
const panel = ref<HTMLElement>();
let previousFocus: HTMLElement | null = null;

watch(
  () => [props.open, props.url] as const,
  async ([open, url]) => {
    if (!open) return;
    previousFocus = document.activeElement as HTMLElement | null;
    image.value = await QRCode.toDataURL(url, {
      width: 460,
      margin: 2,
      color: { dark: "#17313c", light: "#fbfbf7" },
      errorCorrectionLevel: "M",
    });
    await nextTick();
    panel.value?.querySelector<HTMLButtonElement>("button")?.focus();
  },
  { immediate: true },
);

function close() {
  emit("close");
  window.setTimeout(() => previousFocus?.focus(), 0);
}

function download() {
  const link = document.createElement("a");
  link.href = image.value;
  link.download = `${props.title.replace(/[\\/:*?"<>|]/g, "-")}-qr.png`;
  link.click();
}
</script>

<template>
  <Teleport to="body">
    <Transition :css="false" @enter="enterSurface" @leave="leaveSurface">
      <div
        v-if="open"
        class="overlay"
        @click.self="close"
        @keydown.esc="close"
        @keydown.tab="trapFocus($event, panel)"
      >
        <section
          ref="panel"
          class="qr-dialog"
          data-motion-panel
          role="dialog"
          aria-modal="true"
          :aria-label="$t('qr.dialogLabel', { title })"
        >
          <header class="qr-dialog__header">
            <div>
              <h2>{{ title }}</h2>
              <p>{{ $t("qr.localOnly") }}</p>
            </div>
            <UiIconButton :label="$t('common.close')" @click="close">
              <X :size="18" />
            </UiIconButton>
          </header>
          <div class="qr-dialog__code">
            <img
              v-if="image"
              :src="image"
              :alt="$t('qr.imageAlt', { title })"
            />
            <div class="qr-corners" aria-hidden="true"><i></i><i></i><i></i><i></i></div>
          </div>
          <p class="qr-dialog__url machine-value">{{ url }}</p>
          <footer class="qr-dialog__footer button-group">
            <UiButton variant="secondary" @click="download">
              <Download :size="16" aria-hidden="true" />
              {{ $t("qr.downloadPng") }}
            </UiButton>
            <UiButton variant="primary" @click="emit('copy', url)">
              {{ $t("qr.copyLink") }}
            </UiButton>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
