import { ref } from "vue";

export type Theme = "light" | "dark";
export type ThemePreference = Theme | "system";

export const themeStorageKey = "apace.theme";

export const systemTheme = ref<Theme>("light");
export const themePreference = ref<ThemePreference>("system");
export const resolvedTheme = ref<Theme>("light");

let initialized = false;
let mediaQuery: MediaQueryList | undefined;

export function resolveTheme(
  preference: string | null | undefined,
  prefersDark: boolean,
): Theme {
  const normalized = normalizeThemePreference(preference);
  if (normalized !== "system") return normalized;
  return prefersDark ? "dark" : "light";
}

export function normalizeThemePreference(
  preference: string | null | undefined,
): ThemePreference {
  if (
    preference === "system" ||
    preference === "light" ||
    preference === "dark"
  ) {
    return preference;
  }
  return "system";
}

export function nextThemePreference(
  preference: ThemePreference,
  currentSystemTheme: Theme,
): ThemePreference {
  if (preference === "system") {
    return currentSystemTheme === "dark" ? "light" : "dark";
  }
  if (preference === currentSystemTheme) return "system";
  return currentSystemTheme;
}

export function initTheme(): void {
  if (initialized || typeof window === "undefined" || typeof document === "undefined") {
    return;
  }
  initialized = true;
  mediaQuery = window.matchMedia?.("(prefers-color-scheme: dark)");

  const sync = () => {
    systemTheme.value = mediaQuery?.matches ? "dark" : "light";
    applyThemePreference(readStoredTheme());
  };

  sync();
  mediaQuery?.addEventListener("change", sync);
  window.addEventListener("storage", (event) => {
    if (event.key === themeStorageKey) sync();
  });
}

export function toggleTheme(): void {
  const nextPreference = nextThemePreference(
    themePreference.value,
    systemTheme.value,
  );
  applyThemePreference(nextPreference);
  try {
    window.localStorage.setItem(themeStorageKey, nextPreference);
  } catch {
    // The selected preference still applies for this session without storage.
  }
}

function readStoredTheme(): ThemePreference {
  try {
    return normalizeThemePreference(window.localStorage.getItem(themeStorageKey));
  } catch {
    return "system";
  }
}

function applyThemePreference(preference: ThemePreference): void {
  themePreference.value = preference;
  const prefersDark = systemTheme.value === "dark";
  applyResolvedTheme(resolveTheme(preference, prefersDark));
}

function applyResolvedTheme(theme: Theme): void {
  resolvedTheme.value = theme;
  const root = document.documentElement;
  root.dataset.theme = theme;
  root.style.colorScheme = theme;
  document
    .querySelector<HTMLMetaElement>('meta[name="theme-color"]')
    ?.setAttribute("content", theme === "dark" ? "#111820" : "#e9eef1");
}
