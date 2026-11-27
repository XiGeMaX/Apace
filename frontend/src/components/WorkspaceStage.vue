<script setup lang="ts">
import { nextTick, onBeforeUnmount, useTemplateRef, watch } from "vue";
import type { ViewID } from "../types";

const props = defineProps<{
  viewId: ViewID;
  labelledBy?: string;
}>();

const viewOrder: ViewID[] = ["tunnels", "providers", "logs", "settings"];
const viewport = useTemplateRef<HTMLElement>("viewport");
const scrollPositions = new Map<ViewID, number>();
let activeView = props.viewId;
let restoreFrame = 0;
let settleFrame = 0;
let switching = false;

function rememberScroll() {
  if (!viewport.value || switching) return;
  scrollPositions.set(activeView, viewport.value.scrollTop);
}

watch(
  () => props.viewId,
  async (nextView, previousView) => {
    if (nextView === previousView) return;
    rememberScroll();
    activeView = nextView;
    switching = true;
    const nextScroll = scrollPositions.get(nextView) ?? 0;
    const currentScroll = viewport.value?.scrollTop ?? 0;
    const direction =
      viewOrder.indexOf(nextView) >= viewOrder.indexOf(previousView) ? 1 : -1;
    viewport.value?.style.setProperty("--view-enter-x", `${direction * 8}px`);
    viewport.value?.style.setProperty("--view-leave-x", `${direction * -6}px`);

    // Restore before Vue swaps the view so a shorter page cannot first clamp
    // the shared scroll container and pull the layout upward.
    if (viewport.value) {
      viewport.value.scrollTop = nextScroll;
    }

    await nextTick();
    window.cancelAnimationFrame(restoreFrame);
    window.cancelAnimationFrame(settleFrame);
    restoreFrame = window.requestAnimationFrame(() => {
      if (!viewport.value) return;
      viewport.value.scrollTop = nextScroll;
      settleFrame = window.requestAnimationFrame(() => {
        switching = false;
      });
    });
  },
  { flush: "sync" },
);

onBeforeUnmount(() => {
  window.cancelAnimationFrame(restoreFrame);
  window.cancelAnimationFrame(settleFrame);
});
</script>

<template>
  <main
    id="main-content"
    ref="viewport"
    class="app-main"
    tabindex="-1"
    :aria-labelledby="labelledBy"
    @scroll.passive="rememberScroll"
  >
    <div class="view-frame">
      <Transition name="view-swap">
        <div :key="viewId" class="view-stage">
          <slot />
        </div>
      </Transition>
    </div>
  </main>
</template>
