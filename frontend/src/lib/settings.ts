import type { MCPPermission } from "../types";

export interface MCPPermissionCopy {
  label: string;
  summary: string;
  detail: string;
}

export const mcpPermissionCopy: Record<MCPPermission, MCPPermissionCopy> = {
  BASIC: {
    label: "基础",
    summary: "只读最近一月的隧道数据",
    detail: "可查看最近 30 天内更新的隧道、运行记录、日志和 Webhook；可查看当前 Provider 配置，不能添加或修改任何内容。",
  },
  ADVANCED: {
    label: "进阶",
    summary: "最近数据与添加记录",
    detail: "包含基础权限，并可创建或启动隧道、执行健康检查；不能停止或替换活动运行，也不能修改或删除已有配置。",
  },
  FULL: {
    label: "完全",
    summary: "全部资源数据与管理",
    detail: "可访问全部历史数据，并管理隧道、服务商、静态站点、Webhook、投递设置和运行时变量；监听地址及 Token 轮换仍只能在应用设置中操作。",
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
  if (!Number.isFinite(bytes) || bytes < 0) return "未知大小";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
