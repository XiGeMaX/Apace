import { createI18n } from "vue-i18n";
import { Window as WailsWindow } from "@wailsio/runtime";
import enUS from "./locales/en-US.json";
import zhCN from "./locales/zh-CN.json";
import {
  defaultLocale,
  localeStorageKey,
  matchSupportedLocale,
  selectInitialLocale,
  type SupportedLocale,
} from "./locale";

export { supportedLocales, type SupportedLocale } from "./locale";

function storedLocale(): string | undefined {
  if (typeof window === "undefined") return undefined;
  try {
    return window.localStorage.getItem(localeStorageKey) ?? undefined;
  } catch {
    return undefined;
  }
}

function browserLanguages(): string[] {
  if (typeof navigator === "undefined") return [];
  return navigator.languages?.length
    ? [...navigator.languages]
    : navigator.language
      ? [navigator.language]
      : [];
}

const initialLocale = selectInitialLocale({
  storedLocale: storedLocale(),
  languages: browserLanguages(),
});

export const i18n = createI18n({
  legacy: false,
  locale: initialLocale,
  fallbackLocale: defaultLocale,
  messages: {
    "en-US": enUS,
    "zh-CN": zhCN,
  },
  datetimeFormats: {
    "en-US": {
      log: {
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hour12: false,
      },
      timestamp: {
        dateStyle: "medium",
        timeStyle: "medium",
        hour12: false,
      },
    },
    "zh-CN": {
      log: {
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hour12: false,
      },
      timestamp: {
        dateStyle: "medium",
        timeStyle: "medium",
        hour12: false,
      },
    },
  },
});

export const t = i18n.global.t;

export function currentLocale(): SupportedLocale {
  return matchSupportedLocale(String(i18n.global.locale.value)) ?? defaultLocale;
}

export function setLocale(
  locale: SupportedLocale,
  options: { persist?: boolean } = {},
): void {
  i18n.global.locale.value = locale;
  syncLocaleEnvironment(locale);
  if (options.persist === false || typeof window === "undefined") return;
  try {
    window.localStorage.setItem(localeStorageKey, locale);
  } catch {
    // The language still applies for this session when storage is unavailable.
  }
}

export function syncLocaleEnvironment(locale = currentLocale()): void {
  if (typeof document !== "undefined") {
    document.documentElement.lang = locale;
    document.title = i18n.global.t("app.title");
  }
  if (
    typeof window !== "undefined" &&
    window._wails?.environment
  ) {
    void WailsWindow.SetTitle(i18n.global.t("app.title")).catch(() => undefined);
  }
}

export function formatDateTime(value: string | number | Date): string {
  return i18n.global.d(new Date(value), "timestamp") as string;
}
