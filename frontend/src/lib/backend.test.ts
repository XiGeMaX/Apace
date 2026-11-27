import { afterEach, describe, expect, it, vi } from "vitest";
import { backend } from "./backend";

describe("clipboard fallback", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("uses the async clipboard API when available", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal("navigator", { clipboard: { writeText } });

    await expect(backend.copyText("https://example.com")).resolves.toBe(true);
    expect(writeText).toHaveBeenCalledWith("https://example.com");
  });

  it("falls back to a selected textarea when the clipboard API is denied", async () => {
    const writeText = vi.fn().mockRejectedValue(new Error("denied"));
    const execCommand = vi.fn().mockReturnValue(true);
    const textarea = {
      value: "",
      readOnly: false,
      style: {} as CSSStyleDeclaration,
      setAttribute: vi.fn(),
      select: vi.fn(),
      setSelectionRange: vi.fn(),
      remove: vi.fn(),
    };
    vi.stubGlobal("navigator", { clipboard: { writeText } });
    vi.stubGlobal("document", {
      activeElement: null,
      body: { appendChild: vi.fn() },
      createElement: vi.fn(() => textarea),
      execCommand,
    });

    await expect(backend.copyText("https://example.com")).resolves.toBe(true);
    expect(textarea.value).toBe("https://example.com");
    expect(execCommand).toHaveBeenCalledWith("copy");
    expect(textarea.remove).toHaveBeenCalledOnce();
  });
});
