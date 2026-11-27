<script setup lang="ts">
import { nextTick, onBeforeUnmount, useTemplateRef, watch } from "vue";
import { enterView, leaveView } from "../lib/motion";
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
let viewDirection = 1;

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
    viewDirection = direction;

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

function onEnter(element: Element, done: () => void) {
  enterView(element, viewDirection, done);
}

function onLeave(element: Element, done: () => void) {
  leaveView(element, viewDirection, done);
}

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
      <Transition
        name="view-swap"
        :css="false"
        @enter="onEnter"
        @leave="onLeave"
      >
        <div :key="viewId" class="view-stage">
          <slot />
        </div>
      </Transition>
    </div>
  </main>
</template>
