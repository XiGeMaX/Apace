import { describe, expect, it } from "vitest";
import type { Provider, TunnelProfile } from "../types";
import { defaultTunnelInput, tunnelInputFromProfile } from "./tunnel-form";

const providers: Provider[] = [
  {
    id: "localtunnel",
    name: "localtunnel",
    description: "",
    isEnabled: true,
    coreMode: "BUILTIN",
    corePath: "",
    coreVersion: "builtin",
    endpoint: "https://localtunnel.me",
    priority: 0,
    status: "HEALTHY",
    updatedAt: "2026-11-23T00:00:00Z",
  },
  {
    id: "cloudflare",
    name: "Cloudflare",
    description: "",
    isEnabled: true,
    coreMode: "MANAGED",
    corePath: "",
    coreVersion: "",
    endpoint: "https://github.com/cloudflare/cloudflared",
    priority: 1,
    status: "UNKNOWN",
    updatedAt: "2026-11-23T00:00:00Z",
  },
];

describe("tunnel form defaults", () => {
  it("restores the latest local URL and selects Cloudflare first", () => {
    const input = defaultTunnelInput("http://127.0.0.1:5631", providers);

    expect(input.localUrl).toBe("http://127.0.0.1:5631");
    expect(input.providerId).toBe("cloudflare");
    expect(input.providerIds).toEqual(["cloudflare"]);
    expect(input.healthPath).toBe("/");
    expect(input.healthIntervalSeconds).toBe(30);
  });

  it("falls back to a usable local default", () => {
    expect(defaultTunnelInput("", []).localUrl).toBe("http://127.0.0.1:8080");
  });

  it("copies the editable profile fields without runtime state", () => {
    const tunnel: TunnelProfile = {
      id: "tunnel-1",
      name: "开发服务",
      sourceType: "LOCAL",
      localUrl: "http://127.0.0.1:8080",
      providerId: "serveo",
      providerIds: ["serveo"],
      isEnabled: true,
      autoStart: true,
      healthPath: "/health",
      healthIntervalSeconds: 45,
      expectedStatusMin: 200,
      expectedStatusMax: 299,
      version: 4,
      createdAt: "2026-11-23T00:00:00Z",
      updatedAt: "2026-11-23T00:00:00Z",
    };

    expect(tunnelInputFromProfile(tunnel)).toEqual({
      name: "开发服务",
      sourceType: "LOCAL",
      localUrl: "http://127.0.0.1:8080",
      staticSiteId: undefined,
      providerId: "serveo",
      providerIds: ["serveo"],
      autoStart: true,
      healthPath: "/health",
      healthIntervalSeconds: 45,
      expectedStatusMin: 200,
      expectedStatusMax: 299,
    });
  });

  it("restores a four-provider profile in canonical order", () => {
    const tunnel: TunnelProfile = {
      id: "tunnel-four",
      name: "四路服务",
      sourceType: "LOCAL",
      localUrl: "http://127.0.0.1:8080",
      providerId: "cloudflare",
      providerIds: ["serveo", "localhost.run", "cloudflare", "localtunnel"],
      isEnabled: true,
      autoStart: false,
      healthPath: "/",
      healthIntervalSeconds: 30,
      expectedStatusMin: 200,
      expectedStatusMax: 399,
      version: 1,
      createdAt: "2026-11-23T00:00:00Z",
      updatedAt: "2026-11-23T00:00:00Z",
    };

    expect(tunnelInputFromProfile(tunnel).providerIds).toEqual([
      "cloudflare",
      "localtunnel",
      "serveo",
      "localhost.run",
    ]);
  });
});
