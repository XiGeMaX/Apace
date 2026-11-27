import {
  nextTick,
  onBeforeUnmount,
  onMounted,
  shallowRef,
  watch,
  type Ref,
} from "vue";
import { gsap } from "gsap";
import { motionAllowed } from "../lib/motion";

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

  function update(reveal = false, animate = false) {
    const indicator = options.indicator.value;
    const activeItem = options.container.value?.querySelector<HTMLElement>(
      options.activeSelector,
    );
    if (!indicator || !activeItem) return;

    const vars = {
      x: activeItem.offsetLeft,
      width: activeItem.offsetWidth,
    };
    if (animate && motionAllowed()) {
      gsap.to(indicator, {
        ...vars,
        duration: 0.34,
        ease: "power3.out",
        overwrite: "auto",
      });
    } else {
      gsap.set(indicator, vars);
    }

    if (reveal) {
      window.cancelAnimationFrame(revealFrame);
      revealFrame = window.requestAnimationFrame(() => {
        indicatorReady.value = true;
        if (motionAllowed()) {
          gsap.fromTo(
            indicator,
            { autoAlpha: 0, scale: 0.96 },
            {
              autoAlpha: 1,
              scale: 1,
              duration: 0.24,
              ease: "power2.out",
            },
          );
        } else {
          gsap.set(indicator, { autoAlpha: 1, scale: 1 });
        }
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

  async function refresh(animate = false) {
    await nextTick();
    update(false, animate);
    observeItems();
  }

  watch(
    [options.activeKey, options.itemKey ?? (() => 0)],
    () => refresh(true),
    { flush: "post" },
  );

  onMounted(async () => {
    resizeObserver = new ResizeObserver(() => update());
    await refresh(false);
    update(true);
  });

  onBeforeUnmount(() => {
    window.cancelAnimationFrame(revealFrame);
    if (options.indicator.value) {
      gsap.killTweensOf(options.indicator.value);
    }
    resizeObserver?.disconnect();
  });

  return { indicatorReady };
}
