export const supportedLocales = ["en-US", "zh-CN"] as const;
export type SupportedLocale = (typeof supportedLocales)[number];

export const defaultLocale: SupportedLocale = "en-US";
export const localeStorageKey = "apace.locale";

export function matchSupportedLocale(
  value: string | null | undefined,
): SupportedLocale | undefined {
  const normalized = value?.trim().replaceAll("_", "-").toLowerCase();
  if (!normalized) return undefined;
  if (normalized === "zh" || normalized.startsWith("zh-")) return "zh-CN";
  if (normalized === "en" || normalized.startsWith("en-")) return "en-US";
  return undefined;
}

export function selectInitialLocale(options: {
  storedLocale?: string | null;
  languages?: readonly (string | null | undefined)[];
}): SupportedLocale {
  const stored = matchSupportedLocale(options.storedLocale);
  if (stored) return stored;
  for (const language of options.languages ?? []) {
    const matched = matchSupportedLocale(language);
    if (matched) return matched;
  }
  return defaultLocale;
}
