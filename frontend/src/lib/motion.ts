import {
  animate,
  type AnimationOptions,
  type AnimationPlaybackControlsWithThen,
  type DOMKeyframesDefinition,
} from "motion";

type DOMAnimate = (
  element: Element,
  keyframes: DOMKeyframesDefinition,
  options?: AnimationOptions,
) => AnimationPlaybackControlsWithThen;

// Motion 12's DOM overload is narrowed away by TypeScript's WebView lib merging.
const animateDOM = animate as unknown as DOMAnimate;

function reducedMotion(): boolean {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

function reducedTransparency(): boolean {
  return window.matchMedia("(prefers-reduced-transparency: reduce)").matches;
}

export async function enterSurface(root: Element, done: () => void) {
  const panel = root.querySelector<HTMLElement>("[data-motion-panel]");
  if (reducedMotion()) {
    await animateDOM(
      root,
      { opacity: [0, 1] } as DOMKeyframesDefinition,
      { duration: 0.12 } satisfies AnimationOptions,
    ).finished;
    done();
    return;
  }
  const rootAnimation = animateDOM(
    root,
    {
      opacity: [0, 1],
      ...(reducedTransparency()
        ? {}
        : { backdropFilter: ["blur(0px) saturate(86%)", "blur(7px) saturate(86%)"] }),
    } as DOMKeyframesDefinition,
    { duration: 0.26, ease: [0.16, 1, 0.3, 1] } satisfies AnimationOptions,
  ).finished;
  const panelAnimation = panel
    ? animateDOM(
        panel,
        {
          opacity: [0, 1],
          x: [30, 0],
          scale: [0.975, 1],
          ...(reducedTransparency() ? {} : { filter: ["blur(12px)", "blur(0px)"] }),
        } as DOMKeyframesDefinition,
        { type: "spring", bounce: 0, duration: 0.42 } satisfies AnimationOptions,
      ).finished
    : Promise.resolve();
  await Promise.all([rootAnimation, panelAnimation]);
  done();
}

export async function leaveSurface(root: Element, done: () => void) {
  const panel = root.querySelector<HTMLElement>("[data-motion-panel]");
  if (reducedMotion()) {
    await animateDOM(
      root,
      { opacity: 0 } as DOMKeyframesDefinition,
      { duration: 0.1 } satisfies AnimationOptions,
    ).finished;
    done();
    return;
  }
  const rootAnimation = animateDOM(
    root,
    {
      opacity: 0,
      ...(reducedTransparency() ? {} : { backdropFilter: "blur(0px) saturate(100%)" }),
    } as DOMKeyframesDefinition,
    { duration: 0.18, ease: [0.64, 0, 0.78, 0] } satisfies AnimationOptions,
  ).finished;
  const panelAnimation = panel
    ? animateDOM(
        panel,
        {
          opacity: 0,
          x: 24,
          scale: 0.982,
          ...(reducedTransparency() ? {} : { filter: "blur(10px)" }),
        } as DOMKeyframesDefinition,
        { duration: 0.18, ease: [0.64, 0, 0.78, 0] } satisfies AnimationOptions,
      ).finished
    : Promise.resolve();
  await Promise.all([rootAnimation, panelAnimation]);
  done();
}

export function pressFeedback(element: HTMLElement) {
  if (reducedMotion()) return;
  animate(element, { scale: 0.97 }, { duration: 0.08 }).finished.then(() => {
    animate(element, { scale: 1 }, { type: "spring", bounce: 0.12, duration: 0.24 });
  });
}
