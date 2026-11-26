import { t } from "../i18n";
import type { VariableCatalogEntry } from "../types";

const descriptionKeys: Record<string, string> = {
  "system.app.name": "variables.descriptions.systemAppName",
  "system.app.version": "variables.descriptions.systemAppVersion",
  "system.app.uptime_seconds": "variables.descriptions.systemAppUptimeSeconds",
  "system.time.utc": "variables.descriptions.systemTimeUtc",
  "system.os": "variables.descriptions.systemOs",
  "system.arch": "variables.descriptions.systemArch",
  "service.api.state": "variables.descriptions.serviceApiState",
  "service.mcp.state": "variables.descriptions.serviceMcpState",
  "service.tunnels.total": "variables.descriptions.serviceTunnelsTotal",
  "service.tunnels.online": "variables.descriptions.serviceTunnelsOnline",
  "service.health.state": "variables.descriptions.serviceHealthState",
  "service.health.summary": "variables.descriptions.serviceHealthSummary",
  "tunnel.id": "variables.descriptions.tunnelId",
  "tunnel.name": "variables.descriptions.tunnelName",
  "tunnel.provider": "variables.descriptions.tunnelProvider",
  "tunnel.local_url": "variables.descriptions.tunnelLocalUrl",
  "tunnel.state": "variables.descriptions.tunnelState",
  "tunnel.url": "variables.descriptions.tunnelUrl",
  "tunnel.run.id": "variables.descriptions.tunnelRunId",
  "tunnel.run.started_at": "variables.descriptions.tunnelRunStartedAt",
  "tunnel.run.ended_at": "variables.descriptions.tunnelRunEndedAt",
  "tunnel.run.error": "variables.descriptions.tunnelRunError",
  "health.score": "variables.descriptions.healthScore",
  "health.state": "variables.descriptions.healthState",
  "health.latency_ms": "variables.descriptions.healthLatencyMs",
  "health.local_reachable": "variables.descriptions.healthLocalReachable",
  "health.public_reachable": "variables.descriptions.healthPublicReachable",
  "health.checked_at": "variables.descriptions.healthCheckedAt",
  "tunnel.result.status": "variables.descriptions.tunnelResultStatus",
  "tunnel.result.summary": "variables.descriptions.tunnelResultSummary",
  "event.id": "variables.descriptions.eventId",
  "event.type": "variables.descriptions.eventType",
  "event.occurred_at": "variables.descriptions.eventOccurredAt",
  "event.run_id": "variables.descriptions.eventRunId",
};

const categoryKeys: Record<string, string> = {
  system: "variables.categories.system",
  service: "variables.categories.service",
  tunnel: "variables.categories.tunnel",
  health: "variables.categories.health",
  event: "variables.categories.event",
};

export function variableDescription(variable: VariableCatalogEntry): string {
  const key = descriptionKeys[variable.key];
  return key ? t(key) : t("variables.unknownDescription");
}

export function variableCategoryLabel(variable: VariableCatalogEntry): string {
  const key = categoryKeys[variable.namespace];
  return key ? t(key) : t("variables.categories.other");
}
