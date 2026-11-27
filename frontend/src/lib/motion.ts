import { gsap } from "gsap";

type TransitionDone = () => void;

const REDUCED_MOTION = "(prefers-reduced-motion: reduce)";
const FINE_POINTER = "(hover: hover) and (pointer: fine)";
const MOTION_QUERY = {
  reduced: REDUCED_MOTION,
  enabled: "(prefers-reduced-motion: no-preference)",
  finePointer: FINE_POINTER,
};

const PRESS_SELECTOR = [
  "button:not(:disabled)",
  "a[href]:not(.skip-link)",
  '[role="button"]:not([aria-disabled="true"])',
  '[role="option"]:not([aria-disabled="true"])',
  '[role="checkbox"]:not(:disabled)',
  '[role="switch"]:not(:disabled)',
].join(",");

const HOVER_SELECTOR = [
  PRESS_SELECTOR,
  ".tunnel-entry",
  ".host-group",
  ".provider-row",
  ".info-band",
].join(",");

export function motionAllowed(): boolean {
  return !window.matchMedia(REDUCED_MOTION).matches;
}

function asElement(target: EventTarget | null): Element | null {
  return target instanceof Element ? target : null;
}

function closestElement(
  target: EventTarget | null,
  selector: string,
): HTMLElement | null {
  return asElement(target)?.closest<HTMLElement>(selector) ?? null;
}

function matchingAncestors(
  target: EventTarget | null,
  selector: string,
): HTMLElement[] {
  const matches: HTMLElement[] = [];
  let element = asElement(target);
  while (element) {
    if (element.matches(selector)) {
      matches.unshift(element as HTMLElement);
    }
    element = element.parentElement;
  }
  return matches;
}

function surfaceChildren(panel: HTMLElement): HTMLElement[] {
  return Array.from(panel.children).filter(
    (child): child is HTMLElement => child instanceof HTMLElement,
  );
}

function resetSurface(root: Element, panel?: HTMLElement | null) {
  gsap.killTweensOf([root, panel, ...(panel ? surfaceChildren(panel) : [])]);
}

export function enterSurface(root: Element, done: TransitionDone) {
  const panel = root.querySelector<HTMLElement>("[data-motion-panel]");
  resetSurface(root, panel);

  if (!motionAllowed()) {
    gsap.set([root, panel].filter(Boolean), {
      autoAlpha: 1,
      x: 0,
      y: 0,
      scale: 1,
    });
    done();
    return;
  }

  const children = panel ? surfaceChildren(panel) : [];
  const timeline = gsap.timeline({
    defaults: { ease: "power3.out" },
    onComplete: done,
  });

  timeline.fromTo(
    root,
    { autoAlpha: 0 },
    { autoAlpha: 1, duration: 0.2, ease: "power2.out" },
    0,
  );

  if (panel) {
    timeline.fromTo(
      panel,
      { autoAlpha: 0, x: 30, scale: 0.98 },
      { autoAlpha: 1, x: 0, scale: 1, duration: 0.4 },
      0,
    );
  }

  if (children.length) {
    timeline.fromTo(
      children,
      { autoAlpha: 0, y: 7 },
      {
        autoAlpha: 1,
        y: 0,
        duration: 0.28,
        stagger: 0.035,
      },
      0.08,
    );
  }
}

export function leaveSurface(root: Element, done: TransitionDone) {
  const panel = root.querySelector<HTMLElement>("[data-motion-panel]");
  resetSurface(root, panel);

  if (!motionAllowed()) {
    gsap.set([root, panel].filter(Boolean), { autoAlpha: 0 });
    done();
    return;
  }

  const timeline = gsap.timeline({
    defaults: { ease: "power2.in" },
    onComplete: done,
  });

  timeline.to(root, { autoAlpha: 0, duration: 0.18 }, 0);
  if (panel) {
    timeline.to(
      panel,
      { autoAlpha: 0, x: 22, scale: 0.986, duration: 0.2 },
      0,
    );
  }
}

export function enterPopover(element: Element, done: TransitionDone) {
  gsap.killTweensOf(element);
  if (!motionAllowed()) {
    gsap.set(element, { autoAlpha: 1, y: 0, scale: 1 });
    done();
    return;
  }

  gsap.fromTo(
    element,
    { autoAlpha: 0, y: -5, scale: 0.982 },
    {
      autoAlpha: 1,
      y: 0,
      scale: 1,
      duration: 0.24,
      ease: "power3.out",
      onComplete: done,
    },
  );
}

export function leavePopover(element: Element, done: TransitionDone) {
  gsap.killTweensOf(element);
  if (!motionAllowed()) {
    gsap.set(element, { autoAlpha: 0 });
    done();
    return;
  }

  gsap.to(element, {
    autoAlpha: 0,
    y: -3,
    scale: 0.99,
    duration: 0.14,
    ease: "power2.in",
    onComplete: done,
  });
}

export function enterView(
  element: Element,
  direction: number,
  done: TransitionDone,
) {
  gsap.killTweensOf(element);
  element.classList.remove("view-stage--leaving");

  if (!motionAllowed()) {
    gsap.set(element, { autoAlpha: 1, x: 0, y: 0 });
    done();
    return;
  }

  const sections = Array.from(
    element.querySelectorAll<HTMLElement>(".view > *"),
  );
  gsap.killTweensOf(sections);
  const timeline = gsap.timeline({
    defaults: { ease: "power3.out" },
    onComplete: done,
  });

  timeline.fromTo(
    element,
    { autoAlpha: 0, x: direction * 14, y: 5 },
    { autoAlpha: 1, x: 0, y: 0, duration: 0.32 },
    0,
  );

  if (sections.length) {
    timeline.fromTo(
      sections,
      { autoAlpha: 0, y: 8 },
      {
        autoAlpha: 1,
        y: 0,
        duration: 0.34,
        stagger: 0.035,
      },
      0.06,
    );
  }
}

export function leaveView(
  element: Element,
  direction: number,
  done: TransitionDone,
) {
  gsap.killTweensOf(element);
  element.classList.add("view-stage--leaving");

  if (!motionAllowed()) {
    gsap.set(element, { autoAlpha: 0 });
    done();
    return;
  }

  gsap.to(element, {
    autoAlpha: 0,
    x: direction * -10,
    y: 2,
    duration: 0.18,
    ease: "power2.in",
    onComplete: () => {
      element.classList.remove("view-stage--leaving");
      done();
    },
  });
}

export function installGlobalMotion(root: HTMLElement): () => void {
  const media = gsap.matchMedia();

  media.add(MOTION_QUERY, (context) => {
    if (!context.conditions?.enabled) return;

    const finePointer = Boolean(context.conditions.finePointer);
    const tracked = new Set<HTMLElement>();
    const hovered = new Set<HTMLElement>();
    let pressed: HTMLElement | null = null;
    let pointerDownAt = 0;
    let focusFrame = 0;

    const intro = gsap.timeline({
      defaults: { ease: "power3.out" },
    });
    const header = root.querySelector<HTMLElement>(".app-header");
    const headerItems = root.querySelectorAll<HTMLElement>(
      ".brand-lockup, .primary-nav",
    );
    const view = root.querySelector<HTMLElement>(".view-stage");
    const viewSections = root.querySelectorAll<HTMLElement>(
      ".view-header, .signal-deck, .tunnel-ledger > *, .provider-ledger, .info-band, .empty-state, .loading-ledger",
    );

    if (header) {
      intro.from(header, { autoAlpha: 0, y: -7, duration: 0.42 }, 0);
    }
    if (headerItems.length) {
      intro.from(
        headerItems,
        { autoAlpha: 0, y: -4, duration: 0.3, stagger: 0.035 },
        0.08,
      );
    }
    if (view) {
      intro.from(view, { autoAlpha: 0, y: 9, duration: 0.46 }, 0.06);
    }
    if (viewSections.length) {
      intro.from(
        viewSections,
        { autoAlpha: 0, y: 7, duration: 0.32, stagger: 0.035 },
        0.16,
      );
    }

    const track = (element: HTMLElement) => {
      tracked.add(element);
      return element;
    };

    const clearIdleTransform = (element: HTMLElement) => {
      if (hovered.has(element) || pressed === element) return;
      gsap.set(element, { clearProps: "transform" });
    };

    const settle = (element: HTMLElement, hoverLift = false) => {
      gsap.to(element, {
        x: 0,
        y: hoverLift ? -1 : 0,
        scale: 1,
        duration: 0.3,
        ease: "back.out(2.2)",
        overwrite: "auto",
        onComplete: () => {
          if (!hoverLift) clearIdleTransform(element);
        },
      });
    };

    const pulse = (element: HTMLElement) => {
      gsap.fromTo(
        track(element),
        { scale: 0.975 },
        {
          scale: 1,
          duration: 0.32,
          ease: "back.out(2.4)",
          overwrite: "auto",
            onComplete: () => clearIdleTransform(element),
        },
      );
    };

    const handlePointerOver = (event: PointerEvent) => {
      if (!finePointer || event.pointerType === "touch") return;
      for (const target of matchingAncestors(event.target, HOVER_SELECTOR)) {
        if (hovered.has(target) || target === pressed) continue;
        hovered.add(target);
        const isCard = target.matches(
          ".tunnel-entry, .host-group, .provider-row, .info-band",
        );
        gsap.to(track(target), {
          y: isCard ? -1.5 : -1,
          scale: isCard ? 1.002 : 1.012,
          duration: 0.24,
          ease: "power2.out",
          overwrite: "auto",
        });
      }
    };

    const handlePointerOut = (event: PointerEvent) => {
      const related = event.relatedTarget;
      for (const target of [...hovered]) {
        if (related instanceof Node && target.contains(related)) continue;
        hovered.delete(target);
        if (target !== pressed) settle(target);
      }
    };

    const handlePointerDown = (event: PointerEvent) => {
      if (event.button !== 0) return;
      const target = closestElement(event.target, PRESS_SELECTOR);
      if (!target) return;

      pointerDownAt = performance.now();
      pressed = target;
      gsap.to(track(target), {
        y: 0.5,
        scale: 0.975,
        duration: 0.09,
        ease: "power2.out",
        overwrite: "auto",
      });
    };

    const releasePress = () => {
      if (!pressed) return;
      const target = pressed;
      pressed = null;
      settle(target, hovered.has(target));
    };

    const handlePointerUp = () => {
      releasePress();
    };

    const handleClick = (event: MouseEvent) => {
      if (performance.now() - pointerDownAt < 450) return;
      const target = closestElement(event.target, PRESS_SELECTOR);
      if (target) pulse(target);
    };

    const handleFocusIn = (event: FocusEvent) => {
      window.cancelAnimationFrame(focusFrame);
      focusFrame = window.requestAnimationFrame(() => {
        const target = closestElement(event.target, PRESS_SELECTOR);
        if (!target?.isConnected || !target.matches(":focus-visible")) return;
        gsap.fromTo(
          track(target),
          { scale: 0.997 },
          {
            scale: 1,
            duration: 0.3,
            ease: "back.out(2.2)",
            overwrite: "auto",
              onComplete: () => clearIdleTransform(target),
          },
        );
      });
    };

    document.addEventListener("pointerover", handlePointerOver, {
      passive: true,
    });
    document.addEventListener("pointerout", handlePointerOut, {
      passive: true,
    });
    document.addEventListener("pointerdown", handlePointerDown, {
      passive: true,
    });
    window.addEventListener("pointerup", handlePointerUp, { passive: true });
    window.addEventListener("pointercancel", handlePointerUp, {
      passive: true,
    });
    document.addEventListener("click", handleClick, { passive: true });
    document.addEventListener("focusin", handleFocusIn, { passive: true });

    return () => {
      document.removeEventListener("pointerover", handlePointerOver);
      document.removeEventListener("pointerout", handlePointerOut);
      document.removeEventListener("pointerdown", handlePointerDown);
      window.removeEventListener("pointerup", handlePointerUp);
      window.removeEventListener("pointercancel", handlePointerUp);
      document.removeEventListener("click", handleClick);
      document.removeEventListener("focusin", handleFocusIn);
      window.cancelAnimationFrame(focusFrame);
      gsap.killTweensOf([...tracked]);
      gsap.set([...tracked], {
        clearProps: "transform",
      });
      tracked.clear();
      hovered.clear();
      pressed = null;
    };
  });

  return () => media.revert();
}
