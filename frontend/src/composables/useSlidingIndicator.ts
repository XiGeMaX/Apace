import {
  nextTick,
  onBeforeUnmount,
  onMounted,
  shallowRef,
  watch,
  type Ref,
} from "vue";

interface SlidingIndicatorOptions {
  container: Readonly<Ref<HTMLElement | null>>;
  indicator: Readonly<Ref<HTMLElement | null>>;
  itemSelector: string;
  activeSelector: string;
  activeKey: () => unknown;
  itemKey?: () => unknown;
}

export function useSlidingIndicator(options: SlidingIndicatorOptions) {
  const indicatorReady = shallowRef(false);
  let resizeObserver: ResizeObserver | undefined;
  let revealFrame = 0;

  function update(reveal = false) {
    const indicator = options.indicator.value;
    const activeItem = options.container.value?.querySelector<HTMLElement>(
      options.activeSelector,
    );
    if (!indicator || !activeItem) return;

    indicator.style.width = `${activeItem.offsetWidth}px`;
    indicator.style.transform = `translate3d(${activeItem.offsetLeft}px, 0, 0)`;

    if (reveal) {
      window.cancelAnimationFrame(revealFrame);
      revealFrame = window.requestAnimationFrame(() => {
        indicatorReady.value = true;
      });
    }
  }

  function observeItems() {
    const container = options.container.value;
    if (!resizeObserver || !container) return;

    resizeObserver.disconnect();
    resizeObserver.observe(container);
    container
      .querySelectorAll<HTMLElement>(options.itemSelector)
      .forEach((item) => resizeObserver?.observe(item));
  }

  async function refresh() {
    await nextTick();
    update();
    observeItems();
  }

  watch(
    [options.activeKey, options.itemKey ?? (() => 0)],
    refresh,
    { flush: "post" },
  );

  onMounted(async () => {
    resizeObserver = new ResizeObserver(() => update());
    await refresh();
    update(true);
  });

  onBeforeUnmount(() => {
    window.cancelAnimationFrame(revealFrame);
    resizeObserver?.disconnect();
  });

  return { indicatorReady };
}
