import { t } from "../i18n";
import type { MCPPermission } from "../types";

export interface MCPPermissionCopy {
  label: string;
  summary: string;
  detail: string;
}

export interface ListenAddressParts {
  host: string;
  port: string;
}

export type ListenAddressIssue = "incomplete" | "invalid-port" | null;

export function mcpPermissionCopy(permission: MCPPermission): MCPPermissionCopy {
  switch (permission) {
    case "ADVANCED":
      return {
        label: t("settings.permissionAdvancedLabel"),
        summary: t("settings.permissionAdvancedSummary"),
        detail: t("settings.permissionAdvancedDetail"),
      };
    case "FULL":
      return {
        label: t("settings.permissionFullLabel"),
        summary: t("settings.permissionFullSummary"),
        detail: t("settings.permissionFullDetail"),
      };
    default:
      return {
        label: t("settings.permissionBasicLabel"),
        summary: t("settings.permissionBasicSummary"),
        detail: t("settings.permissionBasicDetail"),
      };
  }
}

export function needsFullPermissionRisk(
  current: MCPPermission,
  target: MCPPermission,
): boolean {
  return target === "FULL" && current !== "FULL";
}

export function splitListenAddress(listen: string): ListenAddressParts {
  const normalized = listen.trim();
  if (!normalized) return { host: "", port: "" };

  if (normalized.startsWith("[")) {
    const closingBracket = normalized.indexOf("]");
    if (closingBracket >= 0) {
      const remainder = normalized.slice(closingBracket + 1);
      return {
        host: normalized.slice(1, closingBracket),
        port: remainder.startsWith(":") ? remainder.slice(1) : "",
      };
    }
  }

  const separator = normalized.lastIndexOf(":");
  if (separator < 0) return { host: normalized, port: "" };
  return {
    host: normalized.slice(0, separator),
    port: normalized.slice(separator + 1),
  };
}

export function listenAddressIssue(host: string, port: string): ListenAddressIssue {
  const normalizedHost = host.trim();
  const normalizedPort = port.trim();
  if (!normalizedHost && !normalizedPort) return null;
  if (!normalizedHost || !normalizedPort) return "incomplete";
  if (!/^\d+$/.test(normalizedPort)) return "invalid-port";
  const number = Number(normalizedPort);
  if (!Number.isInteger(number) || number < 1 || number > 65535) {
    return "invalid-port";
  }
  return null;
}

export function joinListenAddress(host: string, port: string): string {
  if (listenAddressIssue(host, port) !== null) return "";
  const normalizedHost = host.trim().replace(/^\[(.*)]$/, "$1");
  const normalizedPort = port.trim();
  if (!normalizedHost || !normalizedPort) return "";
  const displayHost = normalizedHost.includes(":")
    ? `[${normalizedHost}]`
    : normalizedHost;
  return `${displayHost}:${normalizedPort}`;
}

export function interfaceBaseURL(listen: string): string {
  const normalized = listen.trim();
  return normalized ? `http://${normalized}` : "";
}

export function apiBaseURL(listen: string): string {
  const base = interfaceBaseURL(listen);
  return base ? `${base}/api/v1` : "";
}

export function mcpEndpoint(listen: string): string {
  const base = interfaceBaseURL(listen);
  return base ? `${base}/mcp` : "";
}

export function formatBackupSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return t("common.unknown");
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
