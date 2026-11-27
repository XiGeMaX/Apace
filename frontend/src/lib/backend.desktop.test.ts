import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const runtimeMocks = vi.hoisted(() => ({
  callByName: vi.fn(),
  clipboardSetText: vi.fn(),
  eventsOn: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
  Call: { ByName: runtimeMocks.callByName },
  Clipboard: { SetText: runtimeMocks.clipboardSetText },
  Events: { On: runtimeMocks.eventsOn },
}));

function stubWindow(host: Record<string, unknown>): Window {
  const windowMock = {
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    setInterval: vi.fn(),
    clearInterval: vi.fn(),
    setTimeout: vi.fn(),
    clearTimeout: vi.fn(),
    ...host,
  };
  vi.stubGlobal("window", windowMock);
  return windowMock as unknown as Window;
}

describe("desktop backend initialization", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.resetModules();
  });

  it("uses the native Wails bridge before the environment is injected", async () => {
    const postMessage = vi.fn();
    stubWindow({
      webkit: {
        messageHandlers: {
          external: { postMessage },
        },
      },
    });
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);

    const { backend } = await import("./backend");

    await expect(backend.initialize()).resolves.toBe(true);
    expect(fetchMock).not.toHaveBeenCalled();

    const snapshot = { version: "0.8.6" };
    runtimeMocks.callByName.mockResolvedValue(snapshot);
    await expect(backend.snapshot()).resolves.toEqual(snapshot);
    expect(runtimeMocks.callByName).toHaveBeenCalledWith(
      "github.com/xigemax/apace/internal/uiapi.Facade.Snapshot",
    );
  });

  it("keeps browser deployments on the web transport", async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ transport: "web" }),
    });
    vi.stubGlobal("fetch", fetchMock);

    const { backend } = await import("./backend");

    await expect(backend.initialize()).resolves.toBe(true);
    expect(fetchMock).toHaveBeenCalledWith("/ui-api/info", {
      cache: "no-store",
      headers: { Accept: "application/json" },
    });
  });

  it("waits for the Wails environment when it is injected after the first probe", async () => {
    vi.useFakeTimers();
    const listeners = new Map<string, () => void>();
    const hostWails: Record<string, unknown> = {};
    const host: Record<string, unknown> = {
      _wails: hostWails,
      addEventListener: vi.fn((name: string, listener: () => void) => {
        listeners.set(name, listener);
      }),
    };
    stubWindow(host);
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("not a web server")));

    const { backend } = await import("./backend");
    const initialization = backend.initialize();

    await vi.advanceTimersByTimeAsync(0);
    hostWails.environment = { OS: "darwin", Arch: "arm64" };
    listeners.get("wails:runtime-config-ready")?.();

    await expect(initialization).resolves.toBe(true);
  });
});
