import { t } from "../i18n";
import type { MCPPermission } from "../types";

export interface MCPPermissionCopy {
  label: string;
  summary: string;
  detail: string;
}

export const mcpPermissionCopy: Record<MCPPermission, MCPPermissionCopy> = {
  BASIC: {
    label: t("settings.permissionBasicLabel"),
    summary: t("settings.permissionBasicSummary"),
    detail: t("settings.permissionBasicDetail"),
  },
  ADVANCED: {
    label: t("settings.permissionAdvancedLabel"),
    summary: t("settings.permissionAdvancedSummary"),
    detail: t("settings.permissionAdvancedDetail"),
  },
  FULL: {
    label: t("settings.permissionFullLabel"),
    summary: t("settings.permissionFullSummary"),
    detail: t("settings.permissionFullDetail"),
  },
};

export function needsFullPermissionRisk(
  current: MCPPermission,
  target: MCPPermission,
): boolean {
  return target === "FULL" && current !== "FULL";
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
