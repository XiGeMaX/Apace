import type { MCPPermission } from "../types";

export interface MCPPermissionCopy {
  label: string;
  summary: string;
  detail: string;
}

export const mcpPermissionCopy: Record<MCPPermission, MCPPermissionCopy> = {
  BASIC: {
    label: "基础",
    summary: "只读最近一月数据",
    detail: "可查看最近 30 天内更新的隧道、运行记录和日志，不能添加或修改任何内容。",
  },
  ADVANCED: {
    label: "进阶",
    summary: "最近数据与添加记录",
    detail: "包含基础权限，并可创建或启动隧道、执行健康检查；不能修改或删除已有配置。",
  },
  FULL: {
    label: "完全",
    summary: "全部数据与管理操作",
    detail: "可访问全部历史数据，并修改隧道、服务商、静态站点、核心组件及所有管理配置。",
  },
};

export function needsFullPermissionRisk(
  current: MCPPermission,
  target: MCPPermission,
): boolean {
  return target === "FULL" && current !== "FULL";
}

export function mcpEndpoint(listen: string): string {
  return `http://${listen}/mcp`;
}

export function formatBackupSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "未知大小";
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
