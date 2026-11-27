import { currentLocale, t } from "../i18n";
import type { HealthState, Provider, ProviderId, RunState, TunnelProfile, TunnelRun } from "../types";

export const providerOrder: ProviderId[] = [
  "cloudflare",
  "localtunnel",
  "serveo",
  "localhost.run",
];

export const providerNames: Record<ProviderId, string> = {
  cloudflare: "Cloudflare",
  localtunnel: "localtunnel",
  serveo: "Serveo",
  "localhost.run": "localhost.run",
};

export const providerMarks: Record<ProviderId, string> = {
  cloudflare: "CF",
  localtunnel: "LT",
  serveo: "SV",
  "localhost.run": "LR",
};

export function runLabel(state?: RunState, enabled = true): string {
  if (!enabled) return t("runState.disabled");
  switch (state) {
    case "STARTING":
      return t("runState.starting");
    case "ONLINE":
      return t("runState.online");
    case "DEGRADED":
      return t("runState.degraded");
    case "STOPPING":
      return t("runState.stopping");
    case "ERROR":
      return t("runState.error");
    case "INTERRUPTED":
      return t("runState.interrupted");
    default:
      return t("runState.stopped");
  }
}

export function runTone(state?: RunState, enabled = true): "live" | "warn" | "error" | "idle" {
  if (!enabled) return "idle";
  if (state === "ONLINE") return "live";
  if (state === "STARTING" || state === "STOPPING" || state === "DEGRADED") return "warn";
  if (state === "ERROR") return "error";
  return "idle";
}

export function providerIDsFromProviders(
  providers: Provider[],
  includeDisabled = false,
): ProviderId[] {
  const usableProviders = providers.filter(
    (provider) => includeDisabled || provider.isEnabled !== false,
  );
  const available = new Set(usableProviders.map((provider) => provider.id));
  const ordered = [...usableProviders]
    .sort((left, right) => left.priority - right.priority)
    .map((provider) => provider.id);
  return providerOrder.filter((providerID) => available.has(providerID)).concat(
    ordered.filter((providerID) => !providerOrder.includes(providerID)),
  );
}

export function configuredProviderIDs(tunnel: TunnelProfile): ProviderId[] {
  const ids = tunnel.providerIds?.length ? tunnel.providerIds : [tunnel.providerId];
  return [...new Set(ids)].sort(
    (left, right) => providerOrder.indexOf(left) - providerOrder.indexOf(right),
  );
}

export function latestRunMap(tunnel: TunnelProfile): Map<ProviderId, TunnelRun> {
  const runs = new Map<ProviderId, TunnelRun>();
  for (const run of tunnel.providerRuns ?? []) runs.set(run.providerId, run);
  if (tunnel.currentRun && !runs.has(tunnel.currentRun.providerId)) {
    runs.set(tunnel.currentRun.providerId, tunnel.currentRun);
  }
  return runs;
}

export function healthRouteKey(tunnelId: string, providerId: ProviderId): string {
  return `${tunnelId}:${providerId}`;
}

export function isRunActive(run?: TunnelRun): boolean {
  return Boolean(run && ["STARTING", "ONLINE", "DEGRADED", "STOPPING"].includes(run.state));
}

export function activeTunnelRuns(tunnel: TunnelProfile): TunnelRun[] {
  return [...latestRunMap(tunnel).values()].filter(isRunActive);
}

export function aggregateRunLabel(tunnel: TunnelProfile): string {
  if (!tunnel.isEnabled) return t("runState.disabled");
  const runs = latestRunMap(tunnel);
  const total = configuredProviderIDs(tunnel).length;
  const active = [...runs.values()].filter(isRunActive);
  const online = active.filter((run) => run.state === "ONLINE").length;
  const degraded = active.filter((run) => run.state === "DEGRADED").length;
  const starting = active.filter((run) => run.state === "STARTING").length;
  const errors = [...runs.values()].filter((run) => run.state === "ERROR").length;
  if (active.length === 0) {
    if (errors > 0) {
      return total > 1
        ? t("runState.routesError", { failed: errors, total })
        : t("runState.error");
    }
    return total > 1
      ? t("runState.routesWaiting", { count: total })
      : t("runState.waiting");
  }
  if (online + degraded === total) {
    return total === 1
      ? degraded
        ? t("runState.degraded")
        : t("runState.online")
      : t("runState.routesOnline", { online, total });
  }
  if (starting > 0) {
    if (online + degraded > 0) {
      return t("runState.routesOnline", { online: online + degraded, total });
    }
    return t("runState.routesStarting", {
      ready: starting,
      total,
    });
  }
  if (degraded > 0) return t("runState.routesDegraded", { degraded, total });
  return t("runState.routesOnline", { online: active.length, total });
}

export function aggregateRunTone(
  tunnel: TunnelProfile,
): "live" | "warn" | "error" | "idle" {
  if (!tunnel.isEnabled) return "idle";
  const runs = [...latestRunMap(tunnel).values()];
  const active = runs.filter(isRunActive);
  if (active.some((run) => run.state === "DEGRADED")) return "warn";
  if (active.length > 0) {
    const total = configuredProviderIDs(tunnel).length;
    return active.length === total && active.every((run) => run.state === "ONLINE")
      ? "live"
      : "warn";
  }
  return runs.some((run) => run.state === "ERROR") ? "error" : "idle";
}

export function routeRunLabel(run?: TunnelRun, enabled = true): string {
  if (!enabled) return t("runState.disabled");
  if (!run || run.state === "STOPPED" || run.state === "INTERRUPTED") {
    return t("runState.waiting");
  }
  return runLabel(run.state, enabled);
}

export function healthLabel(state?: HealthState): string {
  switch (state) {
    case "HEALTHY":
      return t("healthState.healthy");
    case "USABLE":
      return t("healthState.usable");
    case "DEGRADED":
      return t("healthState.degraded");
    case "STOPPED":
      return t("healthState.stopped");
    default:
      return t("healthState.unknown");
  }
}

export function relativeTime(value?: string): string {
  if (!value) return t("time.notChecked");
  const timestamp = new Date(value).getTime();
  if (!Number.isFinite(timestamp)) return t("time.notChecked");
  const delta = Math.max(0, Date.now() - timestamp);
  if (delta < 10_000) return t("time.justNow");
  const formatter = new Intl.RelativeTimeFormat(currentLocale(), {
    numeric: "auto",
  });
  if (delta < 60_000) {
    return formatter.format(-Math.floor(delta / 1000), "second");
  }
  if (delta < 3_600_000) {
    return formatter.format(-Math.floor(delta / 60_000), "minute");
  }
  return formatter.format(-Math.floor(delta / 3_600_000), "hour");
}

export function displayUrl(value: string, max = 48): string {
  if (value.length <= max) return value;
  return `${value.slice(0, Math.max(12, max - 9))}…${value.slice(-8)}`;
}
