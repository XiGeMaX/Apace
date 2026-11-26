import { onBeforeUnmount, watch } from "vue";

let activeLocks = 0;
let previousOverflow = "";
let previousPaddingInlineEnd = "";

function acquire() {
  if (activeLocks === 0) {
    previousOverflow = document.body.style.overflow;
    previousPaddingInlineEnd = document.body.style.paddingInlineEnd;
    const scrollbarWidth = window.innerWidth - document.documentElement.clientWidth;
    if (scrollbarWidth > 0) {
      document.body.style.paddingInlineEnd = `${scrollbarWidth}px`;
    }
    document.body.classList.add("scroll-locked");
  }
  activeLocks += 1;
}

function release() {
  activeLocks = Math.max(0, activeLocks - 1);
  if (activeLocks > 0) return;
  document.body.classList.remove("scroll-locked");
  document.body.style.overflow = previousOverflow;
  document.body.style.paddingInlineEnd = previousPaddingInlineEnd;
}

export function useBodyScrollLock(active: () => boolean) {
  let held = false;

  watch(
    active,
    (locked) => {
      if (locked && !held) {
        held = true;
        acquire();
      } else if (!locked && held) {
        held = false;
        release();
      }
    },
    { immediate: true },
  );

  onBeforeUnmount(() => {
    if (!held) return;
    held = false;
    release();
  });
}
