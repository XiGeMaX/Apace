import { describe, expect, it } from "vitest";
import { nextThemePreference, resolveTheme } from "./theme";

describe("resolveTheme", () => {
  it("uses a stored light override", () => {
    expect(resolveTheme("light", true)).toBe("light");
  });

  it("uses a stored dark override", () => {
    expect(resolveTheme("dark", false)).toBe("dark");
  });

  it("falls back to the dark system preference", () => {
    expect(resolveTheme(null, true)).toBe("dark");
  });

  it("falls back to the light system preference", () => {
    expect(resolveTheme(undefined, false)).toBe("light");
  });

  it("ignores invalid stored values", () => {
    expect(resolveTheme("sepia", false)).toBe("light");
  });

  it("resolves the explicit system preference from the current system theme", () => {
    expect(resolveTheme("system", true)).toBe("dark");
    expect(resolveTheme("system", false)).toBe("light");
  });
});

describe("nextThemePreference", () => {
  it("moves from automatic to the opposite explicit theme first", () => {
    expect(nextThemePreference("system", "light")).toBe("dark");
    expect(nextThemePreference("system", "dark")).toBe("light");
  });

  it("visits both explicit themes before returning to automatic", () => {
    expect(nextThemePreference("dark", "light")).toBe("light");
    expect(nextThemePreference("light", "light")).toBe("system");
    expect(nextThemePreference("light", "dark")).toBe("dark");
    expect(nextThemePreference("dark", "dark")).toBe("system");
  });
});
