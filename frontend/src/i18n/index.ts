import { createI18n } from "vue-i18n";
import enUS from "./locales/en-US.json";

export const supportedLocales = ["en-US"] as const;
export type SupportedLocale = (typeof supportedLocales)[number];

export const i18n = createI18n({
  legacy: false,
  locale: "en-US",
  fallbackLocale: "en-US",
  messages: {
    "en-US": enUS,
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
  },
});

export const t = i18n.global.t;

export function currentLocale(): SupportedLocale {
  return i18n.global.locale.value as SupportedLocale;
}

export function formatDateTime(value: string | number | Date): string {
  return i18n.global.d(new Date(value), "timestamp") as string;
}
