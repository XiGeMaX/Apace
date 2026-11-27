import { Call, Clipboard, Events } from "@wailsio/runtime";
import { BackendError, LocalizedError } from "./errors";
import type {
  APISettings,
  AppSnapshot,
  AsyncOperation,
  BackupInfo,
  CoreStatus,
  CreateWebhookInput,
  CreateTunnelInput,
  HealthSnapshot,
  LocalInterfaceSettings,
  LogEntry,
  MCPSettings,
  MCPPermission,
  Provider,
  RestoreInfo,
  StaticSite,
  StaticSiteDraft,
  StaticSitePage,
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

type WailsHostWindow = Window & {
  chrome?: {
    webview?: {
      postMessage?: (message: unknown) => void;
    };
  };
  webkit?: {
    messageHandlers?: {
      external?: {
        postMessage?: (message: unknown) => void;
      };
    };
  };
};

function hasDesktopBridge(): boolean {
  if (typeof window === "undefined") return false;
  try {
    const host = window as WailsHostWindow;
    return Boolean(
      host._wails?.environment ||
        host.webkit?.messageHandlers?.external?.postMessage ||
        host.chrome?.webview?.postMessage,
    );
  } catch {
    return false;
  }
}

type BackendMode = "desktop" | "web" | "unavailable";

const desktopService = "github.com/xigemax/apace/internal/uiapi.Facade";
const desktopBridgeWaitMs = 1_200;

let backendMode: BackendMode = "unavailable";
let webEventSource: EventSource | undefined;
const webListeners = new Map<string, Set<() => void>>();
const webEventNames = new Set<string>();

function waitForDesktopBridge(timeoutMs = desktopBridgeWaitMs): Promise<boolean> {
  if (hasDesktopBridge()) return Promise.resolve(true);
  if (typeof window === "undefined") return Promise.resolve(false);

  return new Promise((resolve) => {
    let settled = false;
    let intervalID: number | undefined;
    let timeoutID: number | undefined;

    const finish = (available: boolean) => {
      if (settled) return;
      settled = true;
      if (intervalID !== undefined) window.clearInterval(intervalID);
      if (timeoutID !== undefined) window.clearTimeout(timeoutID);
      window.removeEventListener("wails:runtime-config-ready", check);
      resolve(available);
    };
    const check = () => {
      if (hasDesktopBridge()) finish(true);
    };

    intervalID = window.setInterval(check, 50);
    timeoutID = window.setTimeout(() => finish(false), timeoutMs);
    window.addEventListener("wails:runtime-config-ready", check, { once: true });
    check();
  });
}

async function initialize(): Promise<boolean> {
  if (backendMode === "desktop" || backendMode === "web") return true;
  if (hasDesktopBridge()) {
    backendMode = "desktop";
    return true;
  }
  try {
    const response = await fetch("/ui-api/info", {
      cache: "no-store",
      headers: { Accept: "application/json" },
    });
    if (response.ok) {
      const payload = (await response.json()) as { transport?: string };
      if (payload.transport === "web") {
        backendMode = "web";
        return true;
      }
    }
  } catch {
    // The Wails host may not serve browser fallback endpoints.
  }
  // Wails can inject its environment after the first document load.
  if (await waitForDesktopBridge()) {
    backendMode = "desktop";
    return true;
  }
  return false;
}

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  if (backendMode === "desktop") {
    return (await Call.ByName(`${desktopService}.${method}`, ...args)) as T;
  }
  if (backendMode !== "web") {
    throw new LocalizedError("errors.bridgeUnavailable");
  }
  let response: Response;
  try {
    response = await fetch("/ui-api/rpc", {
      method: "POST",
      cache: "no-store",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
        "X-Apace-UI": "1",
      },
      body: JSON.stringify({ method, args }),
    });
  } catch {
    throw new BackendError("NETWORK_ERROR");
  }
  const payload = (await response.json().catch(() => undefined)) as
    | { result?: T; error?: { code?: string; message?: string } }
    | undefined;
  if (!response.ok) {
    throw new BackendError(payload?.error?.code ?? `HTTP_${response.status}`);
  }
  return payload?.result as T;
}

export function onBackendEvent(name: string, listener: () => void) {
  if (backendMode === "desktop") {
    Events.On(name, listener);
    return;
  }
  if (backendMode !== "web") return;

  let listeners = webListeners.get(name);
  if (!listeners) {
    listeners = new Set();
    webListeners.set(name, listeners);
  }
  listeners.add(listener);

  webEventSource ??= new EventSource("/ui-api/events");
  if (!webEventNames.has(name)) {
    webEventNames.add(name);
    webEventSource.addEventListener(name, () => {
      for (const callback of webListeners.get(name) ?? []) callback();
    });
  }
}

async function copyText(value: string): Promise<boolean> {
  if (backendMode === "desktop") {
    try {
      await Clipboard.SetText(value);
      return true;
    } catch {
      // Fall through to browser clipboard APIs when the native bridge is unavailable.
    }
  }
  if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(value);
      return true;
    } catch {
      // Fall through for WebViews that require a user gesture or do not grant permission.
    }
  }
  if (typeof document === "undefined") return false;

  const previousFocus = document.activeElement as HTMLElement | null;
  const textarea = document.createElement("textarea");
  textarea.value = value;
  textarea.readOnly = true;
  textarea.setAttribute("aria-hidden", "true");
  textarea.style.position = "fixed";
  textarea.style.inset = "0 auto auto -9999px";
  textarea.style.opacity = "0";
  document.body.appendChild(textarea);
  textarea.select();
  textarea.setSelectionRange(0, value.length);
  try {
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    textarea.remove();
    previousFocus?.focus({ preventScroll: true });
  }
}

export const backend = {
  get available() {
    return backendMode !== "unavailable";
  },
  initialize,
  snapshot: () => call<AppSnapshot>("Snapshot"),
  lastLocalURL: () => call<string>("LastLocalURL"),
  openExternalURL: async (url: string) => {
    if (backendMode === "web") {
      window.open(url, "_blank", "noopener,noreferrer");
      return;
    }
    await call<void>("OpenExternalURL", url);
  },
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
  listStaticSites: (limit = 100, offset = 0) =>
    call<StaticSitePage>("ListStaticSites", limit, offset),
  deleteStaticSite: (id: string) => call<void>("DeleteStaticSite", id),
  createTunnel: (input: CreateTunnelInput) => call<TunnelProfile>("CreateTunnel", input),
  updateTunnel: (id: string, input: UpdateTunnelInput) => call<TunnelProfile>("UpdateTunnel", id, input),
  deleteTunnel: (id: string) => call<void>("DeleteTunnel", id),
  setTunnelEnabled: (id: string, enabled: boolean) => call<TunnelProfile>("SetTunnelEnabled", id, enabled),
  startTunnel: (id: string, replaceActive = false) => call<TunnelRun>("StartTunnel", id, replaceActive),
  stopTunnel: (id: string) => call<void>("StopTunnel", id),
  refreshTunnelLink: (id: string) => call<TunnelRun>("RefreshTunnelLink", id),
  refreshTunnelProviderLink: (id: string, providerId: string) =>
    call<TunnelRun>("RefreshTunnelProviderLink", id, providerId),
  changeTunnelProvider: (id: string, providerId: string) =>
    call<TunnelProfile>("ChangeTunnelProvider", id, providerId),
  removeTunnelProvider: (id: string, providerId: string) =>
    call<TunnelProfile>("RemoveTunnelProvider", id, providerId),
  checkTunnelHealth: (id: string, runId?: string) =>
    runId
      ? call<HealthSnapshot>("CheckTunnelRunHealth", id, runId)
      : call<HealthSnapshot>("CheckTunnelHealth", id),
  copyText,
  listLogs: (id: string, limit = 200) => call<LogEntry[]>("ListLogs", id, limit),
  getAPISettings: () => call<APISettings>("GetAPISettings"),
  updateAPISettings: (enabled: boolean, listen: string) =>
    call<APISettings>("UpdateAPISettings", enabled, listen),
  updateLocalInterfaceSettings: (listen: string) =>
    call<LocalInterfaceSettings>("UpdateLocalInterfaceSettings", listen),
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
  restoreData: (dataBase64: string) => call<RestoreInfo>("RestoreData", dataBase64),
};
