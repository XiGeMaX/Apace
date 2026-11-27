import { describe, expect, it } from "vitest";
import { resolveTheme } from "./theme";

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
    expect(resolveTheme("system", true)).toBe("dark");
    expect(resolveTheme("sepia", false)).toBe("light");
  });
});
