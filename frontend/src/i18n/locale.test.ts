import { describe, expect, it } from "vitest";
import {
  defaultLocale,
  matchSupportedLocale,
  selectInitialLocale,
} from "./locale";

describe("initial locale selection", () => {
  it("prefers a saved supported locale over browser languages", () => {
    expect(
      selectInitialLocale({
        storedLocale: "zh-CN",
        languages: ["en-US"],
      }),
    ).toBe("zh-CN");
  });

  it("normalizes Chinese language tags", () => {
    expect(matchSupportedLocale("zh")).toBe("zh-CN");
    expect(matchSupportedLocale("zh_CN")).toBe("zh-CN");
    expect(matchSupportedLocale("zh-Hans")).toBe("zh-CN");
  });

  it("maps English regional variants to the English locale", () => {
    expect(selectInitialLocale({ languages: ["en-GB"] })).toBe("en-US");
  });

  it("uses the first supported browser language in preference order", () => {
    expect(
      selectInitialLocale({
        storedLocale: "fr-FR",
        languages: ["fr-FR", "zh-TW", "en-US"],
      }),
    ).toBe("zh-CN");
  });

  it("falls back to English when no supported locale is available", () => {
    expect(selectInitialLocale({ languages: ["fr-FR", "de-DE"] })).toBe(
      defaultLocale,
    );
    expect(selectInitialLocale({})).toBe(defaultLocale);
  });
});
