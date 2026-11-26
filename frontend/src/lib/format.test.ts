import { describe, expect, it } from "vitest";
import type { ProviderId, TunnelProfile, TunnelRun } from "../types";
import { aggregateRunLabel, displayUrl, healthLabel, runLabel, runTone } from "./format";

function run(providerId: ProviderId, state: TunnelRun["state"]): TunnelRun {
  return {
    id: `${providerId}-${state}`,
    profileId: "profile-1",
    providerId,
    state,
    healthScore: 0,
    healthState: "UNKNOWN",
    latencyMs: 0,
    localReachable: false,
    publicReachable: false,
    startedAt: "2026-11-23T00:00:00.000Z",
  };
}

function profile(runs: TunnelRun[]): TunnelProfile {
  return {
    id: "profile-1",
    name: "Test",
    sourceType: "LOCAL",
    localUrl: "http://127.0.0.1:8080",
    providerId: "cloudflare",
    providerIds: ["cloudflare", "localtunnel", "serveo", "localhost.run"],
    isEnabled: true,
    autoStart: false,
    healthPath: "/",
    healthIntervalSeconds: 30,
    expectedStatusMin: 200,
    expectedStatusMax: 399,
    version: 1,
    createdAt: "2026-11-23T00:00:00.000Z",
    updatedAt: "2026-11-23T00:00:00.000Z",
    providerRuns: runs,
  };
}

describe("tunnel display formatting", () => {
  it.each([
    ["ONLINE", true, "Online", "live"],
    ["DEGRADED", true, "Degraded", "warn"],
    ["ERROR", true, "Start failed", "error"],
    ["STOPPED", false, "Disabled", "idle"],
  ] as const)("formats run state %s", (state, enabled, label, tone) => {
    expect(runLabel(state, enabled)).toBe(label);
    expect(runTone(state, enabled)).toBe(tone);
  });

  it("keeps health text available without relying on color", () => {
    expect(healthLabel("HEALTHY")).toBe("Healthy");
    expect(healthLabel("DEGRADED")).toBe("Unhealthy");
  });

  it("shortens long URLs while preserving both endpoints", () => {
    const value = "https://quiet-signal-123456789.example.trycloudflare.com";
    const shortened = displayUrl(value, 32);

    expect(shortened).toContain("…");
    expect(shortened.startsWith("https://quiet")).toBe(true);
    expect(shortened.endsWith(value.slice(-8))).toBe(true);
    expect(shortened.length).toBeLessThanOrEqual(32);
  });

  it("counts usable providers while another route is still starting", () => {
    expect(
      aggregateRunLabel(
        profile([
          run("cloudflare", "ONLINE"),
          run("localtunnel", "ONLINE"),
          run("serveo", "DEGRADED"),
          run("localhost.run", "STARTING"),
        ]),
      ),
    ).toBe("3/4 online");
  });
});
