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
  if (!enabled) return "已停用";
  switch (state) {
    case "STARTING":
      return "建立中";
    case "ONLINE":
      return "在线";
    case "DEGRADED":
      return "链路降级";
    case "STOPPING":
      return "停止中";
    case "ERROR":
      return "启动失败";
    case "INTERRUPTED":
      return "已中断";
    default:
      return "已停止";
  }
}

export function runTone(state?: RunState, enabled = true): "live" | "warn" | "error" | "idle" {
  if (!enabled) return "idle";
  if (state === "ONLINE") return "live";
  if (state === "STARTING" || state === "STOPPING" || state === "DEGRADED") return "warn";
  if (state === "ERROR") return "error";
  return "idle";
}

export function providerIDsFromProviders(providers: Provider[]): ProviderId[] {
  const available = new Set(providers.map((provider) => provider.id));
  const ordered = [...providers]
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

export function isRunActive(run?: TunnelRun): boolean {
  return Boolean(run && ["STARTING", "ONLINE", "DEGRADED", "STOPPING"].includes(run.state));
}

export function activeTunnelRuns(tunnel: TunnelProfile): TunnelRun[] {
  return [...latestRunMap(tunnel).values()].filter(isRunActive);
}

export function aggregateRunLabel(tunnel: TunnelProfile): string {
  if (!tunnel.isEnabled) return "已停用";
  const runs = latestRunMap(tunnel);
  const total = configuredProviderIDs(tunnel).length;
  const active = [...runs.values()].filter(isRunActive);
  const online = active.filter((run) => run.state === "ONLINE").length;
  const degraded = active.filter((run) => run.state === "DEGRADED").length;
  const starting = active.filter((run) => run.state === "STARTING").length;
  const errors = [...runs.values()].filter((run) => run.state === "ERROR").length;
  if (active.length === 0) {
    if (errors > 0) return total > 1 ? `${errors}/${total} 启动失败` : "启动失败";
    return total > 1 ? `${total} 路待启动` : "待启动";
  }
  if (online + degraded === total) {
    return total === 1 ? (degraded ? "链路降级" : "在线") : `${online}/${total} 在线`;
  }
  if (starting > 0) {
    if (online + degraded > 0) return `${online + degraded}/${total} 在线`;
    return `${starting}/${total} 建立中`;
  }
  if (degraded > 0) return `${degraded}/${total} 降级`;
  return `${active.length}/${total} 在线`;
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
  if (!enabled) return "已停用";
  if (!run || run.state === "STOPPED" || run.state === "INTERRUPTED") return "等待启动";
  return runLabel(run.state, enabled);
}

export function healthLabel(state?: HealthState): string {
  switch (state) {
    case "HEALTHY":
      return "健康";
    case "USABLE":
      return "可用";
    case "DEGRADED":
      return "异常";
    case "STOPPED":
      return "已停止";
    default:
      return "待检测";
  }
}

export function relativeTime(value?: string): string {
  if (!value) return "尚未检查";
  const timestamp = new Date(value).getTime();
  if (!Number.isFinite(timestamp)) return "尚未检查";
  const delta = Math.max(0, Date.now() - timestamp);
  if (delta < 10_000) return "刚刚";
  if (delta < 60_000) return `${Math.floor(delta / 1000)} 秒前`;
  if (delta < 3_600_000) return `${Math.floor(delta / 60_000)} 分钟前`;
  return `${Math.floor(delta / 3_600_000)} 小时前`;
}

export function displayUrl(value: string, max = 48): string {
  if (value.length <= max) return value;
  return `${value.slice(0, Math.max(12, max - 9))}…${value.slice(-8)}`;
}
