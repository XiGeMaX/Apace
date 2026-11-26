import { Call } from "@wailsio/runtime";
import type {
  APISettings,
  AppSnapshot,
  AsyncOperation,
  BackupInfo,
  CoreStatus,
  CreateWebhookInput,
  CreateTunnelInput,
  HealthSnapshot,
  LogEntry,
  MCPSettings,
  MCPPermission,
  Provider,
  StaticSite,
  StaticSiteDraft,
  TunnelProfile,
  TunnelRun,
  UpdateWebhookInput,
  UpdateWebhookSettingsInput,
  UpdateTunnelInput,
  VariableCatalogEntry,
  VariablePreviewInput,
  VariablePreviewResult,
  Webhook,
  WebhookDelivery,
  WebhookSettings,
} from "../types";

function hasDesktopBridge(): boolean {
  return typeof window !== "undefined" && Boolean(window._wails?.environment);
}

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  if (!hasDesktopBridge()) {
    throw new Error("桌面桥接不可用");
  }
  return (await Call.ByName(`main.ApaceUI.${method}`, ...args)) as T;
}

export const backend = {
  available: hasDesktopBridge(),
  snapshot: () => call<AppSnapshot>("Snapshot"),
  lastLocalURL: () => call<string>("LastLocalURL"),
  openExternalURL: (url: string) => call<void>("OpenExternalURL", url),
  listProviders: () => call<Provider[]>("ListProviders"),
  checkProvider: (id: string) => call<CoreStatus>("CheckProvider", id),
  updateProvider: (id: string, input: Record<string, unknown>) => call<Provider>("UpdateProvider", id, input),
  installProviderCore: (id: string) => call<AsyncOperation>("InstallProviderCore", id),
  rollbackProviderCore: (id: string) => call<AsyncOperation>("RollbackProviderCore", id),
  listTunnels: () => call<TunnelProfile[]>("ListTunnels"),
  beginStaticSite: () => call<StaticSiteDraft>("BeginStaticSite"),
  addStaticSiteFile: (draftId: string, path: string, dataBase64: string) =>
    call<StaticSiteDraft>("AddStaticSiteFile", draftId, path, dataBase64),
  completeStaticSite: (draftId: string) => call<StaticSite>("CompleteStaticSite", draftId),
  discardStaticSiteDraft: (draftId: string) => call<void>("DiscardStaticSiteDraft", draftId),
  getStaticSite: (id: string) => call<StaticSite>("GetStaticSite", id),
  deleteStaticSite: (id: string) => call<void>("DeleteStaticSite", id),
  createTunnel: (input: CreateTunnelInput) => call<TunnelProfile>("CreateTunnel", input),
  updateTunnel: (id: string, input: UpdateTunnelInput) => call<TunnelProfile>("UpdateTunnel", id, input),
  deleteTunnel: (id: string) => call<void>("DeleteTunnel", id),
  setTunnelEnabled: (id: string, enabled: boolean) => call<TunnelProfile>("SetTunnelEnabled", id, enabled),
  startTunnel: (id: string, replaceActive = false) => call<TunnelRun>("StartTunnel", id, replaceActive),
  stopTunnel: (id: string) => call<void>("StopTunnel", id),
  refreshTunnelLink: (id: string) => call<TunnelRun>("RefreshTunnelLink", id),
  changeTunnelProvider: (id: string, providerId: string) =>
    call<TunnelProfile>("ChangeTunnelProvider", id, providerId),
  checkTunnelHealth: (id: string, runId?: string) =>
    runId
      ? call<HealthSnapshot>("CheckTunnelRunHealth", id, runId)
      : call<HealthSnapshot>("CheckTunnelHealth", id),
  listLogs: (id: string, limit = 200) => call<LogEntry[]>("ListLogs", id, limit),
  getAPISettings: () => call<APISettings>("GetAPISettings"),
  updateAPISettings: (enabled: boolean, listen: string) =>
    call<APISettings>("UpdateAPISettings", enabled, listen),
  rotateAPIToken: () => call<APISettings>("RotateAPIToken"),
  revealAPIToken: () => call<string>("RevealAPIToken"),
  getMCPSettings: () => call<MCPSettings>("GetMCPSettings"),
  updateMCPSettings: (
    enabled: boolean,
    permission: MCPPermission,
    acknowledgeRisk: boolean,
  ) => call<MCPSettings>("UpdateMCPSettings", enabled, permission, acknowledgeRisk),
  rotateMCPToken: () => call<MCPSettings>("RotateMCPToken"),
  revealMCPToken: () => call<string>("RevealMCPToken"),
  listVariables: () => call<VariableCatalogEntry[]>("ListVariables"),
  previewVariable: (input: VariablePreviewInput) =>
    call<VariablePreviewResult>("PreviewVariable", input),
  getWebhookSettings: () => call<WebhookSettings>("GetWebhookSettings"),
  updateWebhookSettings: (input: UpdateWebhookSettingsInput) =>
    call<WebhookSettings>("UpdateWebhookSettings", input),
  listWebhooks: (tunnelId: string) => call<Webhook[]>("ListWebhooks", tunnelId),
  createWebhook: (tunnelId: string, input: CreateWebhookInput) =>
    call<Webhook>("CreateWebhook", tunnelId, input),
  updateWebhook: (tunnelId: string, webhookId: string, input: UpdateWebhookInput) =>
    call<Webhook>("UpdateWebhook", tunnelId, webhookId, input),
  deleteWebhook: (tunnelId: string, webhookId: string) =>
    call<void>("DeleteWebhook", tunnelId, webhookId),
  sendWebhookTest: (tunnelId: string, webhookId: string, eventType = "") =>
    call<WebhookDelivery>("SendWebhookTest", tunnelId, webhookId, eventType),
  listWebhookDeliveries: (tunnelId: string, webhookId: string, limit = 20) =>
    call<WebhookDelivery[]>("ListWebhookDeliveries", tunnelId, webhookId, limit),
  replayWebhookDelivery: (tunnelId: string, webhookId: string, deliveryId: string) =>
    call<WebhookDelivery>("ReplayWebhookDelivery", tunnelId, webhookId, deliveryId),
  backupData: () => call<BackupInfo>("BackupData"),
};
