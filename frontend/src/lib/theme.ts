import { ref } from "vue";

export type Theme = "light" | "dark";

export const themeStorageKey = "apace.theme";

export const resolvedTheme = ref<Theme>("light");

let initialized = false;
let mediaQuery: MediaQueryList | undefined;

export function resolveTheme(
  storedTheme: string | null | undefined,
  prefersDark: boolean,
): Theme {
  if (storedTheme === "light" || storedTheme === "dark") return storedTheme;
  return prefersDark ? "dark" : "light";
}

export function initTheme(): void {
  if (initialized || typeof window === "undefined" || typeof document === "undefined") {
    return;
  }
  initialized = true;
  mediaQuery = window.matchMedia?.("(prefers-color-scheme: dark)");

  const sync = () => {
    const storedTheme = readStoredTheme();
    applyTheme(resolveTheme(storedTheme, mediaQuery?.matches ?? false));
  };

  sync();
  mediaQuery?.addEventListener("change", () => {
    if (readStoredTheme() === undefined) sync();
  });
  window.addEventListener("storage", (event) => {
    if (event.key === themeStorageKey) sync();
  });
}

export function toggleTheme(): void {
  const nextTheme: Theme = resolvedTheme.value === "dark" ? "light" : "dark";
  applyTheme(nextTheme);
  try {
    window.localStorage.setItem(themeStorageKey, nextTheme);
  } catch {
    // The selected theme still applies for this session when storage is unavailable.
  }
}

function readStoredTheme(): Theme | undefined {
  try {
    const value = window.localStorage.getItem(themeStorageKey);
    return value === "light" || value === "dark" ? value : undefined;
  } catch {
    return undefined;
  }
}

function applyTheme(theme: Theme): void {
  resolvedTheme.value = theme;
  const root = document.documentElement;
  root.dataset.theme = theme;
  root.style.colorScheme = theme;
  document
    .querySelector<HTMLMetaElement>('meta[name="theme-color"]')
    ?.setAttribute("content", theme === "dark" ? "#111820" : "#e9eef1");
}
