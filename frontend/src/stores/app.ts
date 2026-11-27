import { defineStore } from "pinia";
import { computed, ref, toRaw, watch } from "vue";
import { currentLocale, formatDateTime, t } from "../i18n";
import { backend, onBackendEvent } from "../lib/backend";
import {
  LocalizedError,
  localizedErrorMessage,
} from "../lib/errors";
import {
  activeTunnelRuns,
  configuredProviderIDs,
  healthRouteKey,
  latestRunMap,
  providerNames,
} from "../lib/format";
import {
  fileToBase64,
  hasHTMLEntry,
  type PendingStaticFile,
} from "../lib/static-files";
import { validateRestoreFile } from "../lib/restore-file";
import { latestToasts } from "../lib/toast";
import type {
  APISettings,
  AppSnapshot,
  BackupInfo,
  CreateWebhookInput,
  CreateTunnelInput,
  HealthSnapshot,
  LocalInterfaceSettings,
  LogEntry,
  MCPSettings,
  MCPPermission,
  Provider,
  ProviderId,
  RestoreInfo,
  StaticSite,
  ToastMessage,
  TunnelProfile,
  TunnelRun,
  UpdateWebhookInput,
  UpdateWebhookSettingsInput,
  UpdateTunnelInput,
  VariableCatalogEntry,
  VariablePreviewInput,
  VariablePreviewResult,
  ViewID,
  Webhook,
  WebhookDelivery,
  WebhookEventTypeEntry,
  WebhookSettings,
} from "../types";

const now = Date.now();
const demoHealthCheckDelayMs = 3_000;
const pendingHealthTimeoutMs = 18_000;

function demoTunnelName(id: string): string {
  switch (id) {
    case "tunnel-portal":
      return t("demo.tunnelDesignPreview");
    case "tunnel-api":
      return t("demo.tunnelOrderApi");
    case "tunnel-webhook":
      return t("demo.tunnelWebhookReplay");
    default:
      return id;
  }
}

function demoWebhookName(id: string): string {
  switch (id) {
    case "webhook-portal-ops":
      return t("demo.webhookRelease");
    case "webhook-api-audit":
      return t("demo.webhookAudit");
    default:
      return id;
  }
}

function demoRunError(id: string): string | undefined {
  return id === "run-portal-serveo" || id === "run-api"
    ? t("demo.publicTimeout")
    : undefined;
}

function demoWebhookError(id: string): string | undefined {
  return id === "webhook-api-audit"
    ? t("demo.webhookEndpointError")
    : undefined;
}

function demoLogMessage(id: number): string | undefined {
  switch (id) {
    case 5:
      return t("demo.logHealth");
    case 4:
      return t("demo.logUrl");
    case 3:
      return t("demo.logCloudflared");
    case 2:
      return t("demo.logDegraded");
    case 1:
      return t("demo.logSsh");
    default:
      return undefined;
  }
}

const demoPortalCloudflare: TunnelRun = {
  id: "run-portal-cloudflare",
  profileId: "tunnel-portal",
  providerId: "cloudflare",
  publicUrl: "https://quiet-forest-17.trycloudflare.com",
  state: "ONLINE",
  healthScore: 96,
  healthState: "HEALTHY",
  latencyMs: 214,
  localReachable: true,
  publicReachable: true,
  lastHealthAt: new Date(now - 12_000).toISOString(),
  startedAt: new Date(now - 1_920_000).toISOString(),
};

const demoPortalLocaltunnel: TunnelRun = {
  id: "run-portal-localtunnel",
  profileId: "tunnel-portal",
  providerId: "localtunnel",
  publicUrl: "https://quiet-forest-17.loca.lt",
  state: "ONLINE",
  healthScore: 91,
  healthState: "HEALTHY",
  latencyMs: 268,
  localReachable: true,
  publicReachable: true,
  lastHealthAt: new Date(now - 19_000).toISOString(),
  startedAt: new Date(now - 1_915_000).toISOString(),
};

const demoPortalServeo: TunnelRun = {
  id: "run-portal-serveo",
  profileId: "tunnel-portal",
  providerId: "serveo",
  publicUrl: "https://quiet-forest-17.serveo.net",
  state: "DEGRADED",
  healthScore: 58,
  healthState: "DEGRADED",
  latencyMs: 1_180,
  localReachable: true,
  publicReachable: false,
  lastHealthAt: new Date(now - 38_000).toISOString(),
  lastError: demoRunError("run-portal-serveo"),
  startedAt: new Date(now - 1_910_000).toISOString(),
};

const demoPortalLocalhostRun: TunnelRun = {
  id: "run-portal-localhost-run",
  profileId: "tunnel-portal",
  providerId: "localhost.run",
  publicUrl: "https://quiet-forest-17.localhost.run",
  state: "STARTING",
  healthScore: 0,
  healthState: "UNKNOWN",
  latencyMs: 0,
  localReachable: false,
  publicReachable: false,
  startedAt: new Date(now - 8_000).toISOString(),
};

const demoTunnels: TunnelProfile[] = [
  {
    id: "tunnel-portal",
    name: demoTunnelName("tunnel-portal"),
    sourceType: "LOCAL",
    localUrl: "http://127.0.0.1:5173",
    providerId: "cloudflare",
    providerIds: ["cloudflare", "localtunnel", "serveo", "localhost.run"],
    isEnabled: true,
    autoStart: true,
    healthPath: "/",
    healthIntervalSeconds: 30,
    expectedStatusMin: 200,
    expectedStatusMax: 399,
    version: 3,
    createdAt: new Date(now - 86_400_000).toISOString(),
    updatedAt: new Date(now - 100_000).toISOString(),
    currentRun: demoPortalCloudflare,
    providerRuns: [
      demoPortalCloudflare,
      demoPortalLocaltunnel,
      demoPortalServeo,
      demoPortalLocalhostRun,
    ],
  },
  {
    id: "tunnel-api",
    name: demoTunnelName("tunnel-api"),
    sourceType: "LOCAL",
    localUrl: "http://127.0.0.1:8088",
    providerId: "serveo",
    providerIds: ["serveo"],
    isEnabled: true,
    autoStart: false,
    healthPath: "/health",
    healthIntervalSeconds: 30,
    expectedStatusMin: 200,
    expectedStatusMax: 299,
    version: 2,
    createdAt: new Date(now - 172_800_000).toISOString(),
    updatedAt: new Date(now - 7_200_000).toISOString(),
    currentRun: {
      id: "run-api",
      profileId: "tunnel-api",
      providerId: "serveo",
      publicUrl: "https://apace-demo.serveo.net",
      state: "DEGRADED",
      healthScore: 55,
      healthState: "DEGRADED",
      latencyMs: 1_280,
      localReachable: true,
      publicReachable: false,
      lastHealthAt: new Date(now - 46_000).toISOString(),
      lastError: demoRunError("run-api"),
      startedAt: new Date(now - 4_100_000).toISOString(),
    },
  },
  {
    id: "tunnel-webhook",
    name: demoTunnelName("tunnel-webhook"),
    sourceType: "LOCAL",
    localUrl: "http://127.0.0.1:4010",
    providerId: "localtunnel",
    providerIds: ["localtunnel"],
    isEnabled: false,
    autoStart: false,
    healthPath: "/ready",
    healthIntervalSeconds: 60,
    expectedStatusMin: 200,
    expectedStatusMax: 399,
    version: 1,
    createdAt: new Date(now - 259_200_000).toISOString(),
    updatedAt: new Date(now - 86_400_000).toISOString(),
  },
];

const demoProviders: Provider[] = [
  {
    id: "cloudflare",
    name: "Cloudflare Quick Tunnel",
    description: t("providers.descriptions.cloudflare"),
    isEnabled: true,
    coreMode: "MANAGED",
    corePath: "/cores/cloudflared/2026.11.0/cloudflared",
    coreVersion: "2026.11.0",
    coreSha256: "b34c6c7ea1e583a8c811c4d19c8f10b2a17766f9f6274e51",
    endpoint: "https://api.github.com/repos/cloudflare/cloudflared/releases/latest",
    priority: 0,
    status: "HEALTHY",
    lastCheckedAt: new Date(now - 60_000).toISOString(),
    updatedAt: new Date(now - 60_000).toISOString(),
  },
  {
    id: "localtunnel",
    name: "localtunnel",
    description: t("providers.descriptions.localtunnel"),
    isEnabled: true,
    coreMode: "BUILTIN",
    corePath: "",
    coreVersion: "builtin",
    endpoint: "https://localtunnel.me",
    priority: 1,
    status: "HEALTHY",
    lastCheckedAt: new Date(now - 120_000).toISOString(),
    updatedAt: new Date(now - 120_000).toISOString(),
  },
  {
    id: "serveo",
    name: "Serveo",
    description: t("providers.descriptions.serveo"),
    isEnabled: true,
    coreMode: "BUILTIN",
    corePath: "",
    coreVersion: "builtin",
    endpoint: "https://serveo.net",
    sshHost: "serveo.net",
    sshPort: 22,
    sshUser: "apace-demo",
    priority: 2,
    status: "USABLE",
    lastCheckedAt: new Date(now - 220_000).toISOString(),
    updatedAt: new Date(now - 220_000).toISOString(),
  },
  {
    id: "localhost.run",
    name: "localhost.run",
    description: t("providers.descriptions.localhostRun"),
    isEnabled: true,
    coreMode: "BUILTIN",
    corePath: "",
    coreVersion: "builtin",
    endpoint: "https://localhost.run",
    sshHost: "localhost.run",
    sshPort: 22,
    sshUser: "apace-demo",
    priority: 3,
    status: "HEALTHY",
    lastCheckedAt: new Date(now - 180_000).toISOString(),
    updatedAt: new Date(now - 180_000).toISOString(),
  },
];

const demoApi: APISettings = {
  enabled: false,
  listen: "127.0.0.1:17890",
  tokenMasked: "apc_••••••••••••4f2a",
  state: "DISABLED",
  lastRotatedAt: new Date(now - 86_400_000).toISOString(),
};

const demoMCP: MCPSettings = {
  enabled: false,
  permission: "BASIC",
  tokenMasked: "apc_••••••••••••7c31",
  state: "DISABLED",
  lastRotatedAt: new Date(now - 86_400_000).toISOString(),
};

const demoWebhookSettings: WebhookSettings = {
  enabled: true,
  timeoutSeconds: 10,
  maxAttempts: 8,
  retryBaseSeconds: 300,
  failureThreshold: 8,
  maxConcurrency: 4,
  userAgent: "Apace-Webhooks/1",
};

const demoWebhookEvents: WebhookEventTypeEntry[] = [
  {
    type: "tunnel.log.created",
    description: t("webhooks.eventsCatalog.tunnelLogCreated"),
  },
  {
    type: "tunnel.state.changed",
    description: t("webhooks.eventsCatalog.tunnelStateChanged"),
  },
  {
    type: "tunnel.health.changed",
    description: t("webhooks.eventsCatalog.tunnelHealthChanged"),
  },
  {
    type: "tunnel.url.changed",
    description: t("webhooks.eventsCatalog.tunnelUrlChanged"),
  },
  {
    type: "tunnel.run.ended",
    description: t("webhooks.eventsCatalog.tunnelRunEnded"),
  },
  {
    type: "webhook.test.requested",
    description: t("webhooks.eventsCatalog.webhookTestRequested"),
  },
];

const demoVariables: VariableCatalogEntry[] = [
  ["system.app.name", "string", t("variables.descriptions.systemAppName"), "system", "none", "public"],
  ["system.app.version", "string", t("variables.descriptions.systemAppVersion"), "system", "none", "public"],
  ["system.time.utc", "string", t("variables.descriptions.systemTimeUtc"), "system", "none", "public"],
  ["service.api.state", "string", t("variables.descriptions.serviceApiState"), "service", "none", "public"],
  ["service.mcp.state", "string", t("variables.descriptions.serviceMcpState"), "service", "none", "public"],
  ["tunnel.id", "string", t("variables.descriptions.tunnelId"), "tunnel", "none", "internal"],
  ["tunnel.name", "string", t("variables.descriptions.tunnelName"), "tunnel", "none", "internal"],
  ["tunnel.url", "string", t("variables.descriptions.tunnelUrl"), "tunnel", "none", "public"],
  ["tunnel.result.status", "string", t("variables.descriptions.tunnelResultStatus"), "tunnel", "none", "public"],
  ["health.score", "number", t("variables.descriptions.healthScore"), "health", "none", "public"],
  ["health.state", "string", t("variables.descriptions.healthState"), "health", "none", "public"],
  ["event.id", "string", t("variables.descriptions.eventId"), "event", "none", "internal"],
  ["event.type", "string", t("variables.descriptions.eventType"), "event", "none", "public"],
].map(([key, type, description, category, cachePolicy, sensitivity]) => ({
  key,
  token: `{${key}}`,
  type,
  description,
  category,
  namespace: key.split(".")[0],
  cachePolicy,
  sensitivity,
}));

const demoWebhooks: Record<string, Webhook[]> = {
  "tunnel-portal": [
    {
      id: "webhook-portal-ops",
      tunnelId: "tunnel-portal",
      name: demoWebhookName("webhook-portal-ops"),
      state: "ACTIVE",
      urlTemplate: "https://hooks.example.com/apace?name={tunnel.name}",
      bodyTemplate:
        '{"text":"{tunnel.result.summary}","url":"{tunnel.url}","event":"{event.type}"}',
      headers: { Authorization: "••••••••" },
      eventTypes: [
        "tunnel.state.changed",
        "tunnel.url.changed",
        "tunnel.health.changed",
      ],
      allowPrivateTargets: false,
      signingSecretMasked: "whsec_demo••••••••4f2a",
      version: 2,
      consecutiveFailures: 0,
      lastDeliveryAt: new Date(now - 8_000).toISOString(),
      createdAt: new Date(now - 172_800_000).toISOString(),
      updatedAt: new Date(now - 8_000).toISOString(),
    },
  ],
  "tunnel-api": [
    {
      id: "webhook-api-audit",
      tunnelId: "tunnel-api",
      name: demoWebhookName("webhook-api-audit"),
      state: "PAUSED",
      urlTemplate: "https://audit.example.com/apace/{event.type}",
      eventTypes: ["tunnel.log.created", "tunnel.run.ended"],
      allowPrivateTargets: false,
      signingSecretMasked: "whsec_demo••••••••7b11",
      version: 1,
      consecutiveFailures: 2,
      lastDeliveryAt: new Date(now - 3_600_000).toISOString(),
      lastError: demoWebhookError("webhook-api-audit"),
      createdAt: new Date(now - 259_200_000).toISOString(),
      updatedAt: new Date(now - 3_600_000).toISOString(),
    },
  ],
};

const demoLogs: LogEntry[] = [
  {
    id: 5,
    runId: "run-portal",
    providerId: "cloudflare",
    level: "INFO",
    message: demoLogMessage(5)!,
    createdAt: new Date(now - 12_000).toISOString(),
  },
  {
    id: 4,
    runId: "run-portal",
    providerId: "cloudflare",
    level: "INFO",
    message: demoLogMessage(4)!,
    createdAt: new Date(now - 1_900_000).toISOString(),
  },
  {
    id: 3,
    runId: "run-portal",
    providerId: "cloudflare",
    level: "INFO",
    message: demoLogMessage(3)!,
    createdAt: new Date(now - 1_920_000).toISOString(),
  },
  {
    id: 2,
    runId: "run-api",
    providerId: "serveo",
    level: "WARN",
    message: demoLogMessage(2)!,
    createdAt: new Date(now - 46_000).toISOString(),
  },
  {
    id: 1,
    runId: "run-api",
    providerId: "serveo",
    level: "INFO",
    message: demoLogMessage(1)!,
    createdAt: new Date(now - 4_100_000).toISOString(),
  },
];

export const useAppStore = defineStore("app", () => {
  const activeView = ref<ViewID>("tunnels");
  const version = ref("0.8.5-dev");
  const providers = ref<Provider[]>([]);
  const tunnels = ref<TunnelProfile[]>([]);
  const api = ref<APISettings>(demoApi);
  const mcp = ref<MCPSettings>(demoMCP);
  const webhookSettings = ref<WebhookSettings>(demoWebhookSettings);
  const webhookEvents = ref<WebhookEventTypeEntry[]>(demoWebhookEvents);
  const variables = ref<VariableCatalogEntry[]>(demoVariables);
  const webhookRevision = ref(0);
  const lastLocalURL = ref("http://127.0.0.1:8080");
  const logs = ref<Record<string, LogEntry[]>>({});
  const loading = ref(true);
  const demoMode = ref(!backend.available);
  const busy = ref<Record<string, boolean>>({});
  const healthPending = ref<Record<string, number>>({});
  const toasts = ref<ToastMessage[]>([]);
  const apiToken = ref("");
  const mcpToken = ref("");
  const staticUploadProgress = ref(0);
  const demoStaticSites = new Map<string, StaticSite>();
  const demoWebhookStore = ref<Record<string, Webhook[]>>({});
  const demoDeliveries = ref<WebhookDelivery[]>([]);
  const selectedTunnelId = ref("");
  let toastID = 0;
  let eventRefreshTimer: number | undefined;
  const pendingHealthTimers = new Map<string, number>();
  const demoHealthTimers = new Map<string, number>();

  function localizeDemoRun(run: TunnelRun): TunnelRun {
    const lastError = demoRunError(run.id);
    return lastError ? { ...run, lastError } : run;
  }

  function refreshDemoLocalization() {
    if (!demoMode.value) return;
    tunnels.value = tunnels.value.map((tunnel) => ({
      ...tunnel,
      name: demoTunnelName(tunnel.id),
      currentRun: tunnel.currentRun
        ? localizeDemoRun(tunnel.currentRun)
        : tunnel.currentRun,
      providerRuns: tunnel.providerRuns?.map(localizeDemoRun),
    }));
    demoWebhookStore.value = Object.fromEntries(
      Object.entries(demoWebhookStore.value).map(([tunnelID, entries]) => [
        tunnelID,
        entries.map((webhook) => ({
          ...webhook,
          name: demoWebhookName(webhook.id),
          lastError: demoWebhookError(webhook.id),
        })),
      ]),
    );
    logs.value = Object.fromEntries(
      Object.entries(logs.value).map(([tunnelID, entries]) => [
        tunnelID,
        entries.map((entry) => {
          const message = demoLogMessage(entry.id);
          return message ? { ...entry, message } : entry;
        }),
      ]),
    );
  }

  watch(() => currentLocale(), refreshDemoLocalization);

  const selectedTunnel = computed(
    () => tunnels.value.find((tunnel) => tunnel.id === selectedTunnelId.value) ?? tunnels.value[0],
  );
  const activeCount = computed(
    () =>
      tunnels.value.filter((tunnel) =>
        activeTunnelRuns(tunnel).some((run) => run.state === "ONLINE"),
      ).length,
  );
  const routeOnlineCount = computed(
    () =>
      tunnels.value.reduce(
        (total, tunnel) =>
          total + [...latestRunMap(tunnel).values()].filter((run) => run.state === "ONLINE").length,
        0,
      ),
  );
  const attentionCount = computed(
    () =>
      tunnels.value.filter((tunnel) =>
        [...latestRunMap(tunnel).values()].some((run) =>
          ["DEGRADED", "ERROR"].includes(run.state),
        ),
      ).length,
  );
  const providerById = computed(
    () => new Map(providers.value.map((provider) => [provider.id, provider])),
  );

  function applySnapshot(snapshot: AppSnapshot) {
    version.value = snapshot.version;
    providers.value = snapshot.providers ?? [];
    tunnels.value = snapshot.tunnels ?? [];
    api.value = snapshot.api;
    mcp.value = snapshot.mcp;
    webhookSettings.value = snapshot.webhooks;
    webhookEvents.value = snapshot.webhookEvents ?? [];
    if (tunnels.value.length === 0) {
      selectedTunnelId.value = "";
    } else if (!tunnels.value.some((tunnel) => tunnel.id === selectedTunnelId.value)) {
      selectedTunnelId.value = tunnels.value[0].id;
    }
    settleHealthPending();
  }

  function useDemoData() {
    demoMode.value = true;
    applySnapshot({
      version: "0.8.5-demo",
      providers: structuredClone(demoProviders),
      tunnels: structuredClone(demoTunnels),
      api: structuredClone(demoApi),
      mcp: structuredClone(demoMCP),
      webhooks: structuredClone(demoWebhookSettings),
      webhookEvents: structuredClone(demoWebhookEvents),
    });
    demoWebhookStore.value = structuredClone(demoWebhooks);
    logs.value = { ...logs.value, "tunnel-portal": structuredClone(demoLogs.slice(0, 3)), "tunnel-api": structuredClone(demoLogs.slice(3)) };
  }

  async function init() {
    loading.value = true;
    try {
      if (await backend.initialize()) {
        demoMode.value = false;
        applySnapshot(await backend.snapshot());
        variables.value = await backend.listVariables();
        lastLocalURL.value = await backend.lastLocalURL();
        subscribeToBackend();
      } else {
        useDemoData();
      }
    } catch (error) {
      notify(
        "error",
        t("toasts.backendUnavailable"),
        localizedErrorMessage(error),
      );
      useDemoData();
    } finally {
      loading.value = false;
    }
  }

  function subscribeToBackend() {
    const refreshSoon = () => {
      window.clearTimeout(eventRefreshTimer);
      eventRefreshTimer = window.setTimeout(() => void refresh(false), 120);
    };
    for (const name of [
      "tunnel:state",
      "tunnel:url",
      "tunnel:health",
      "provider:core-state",
      "provider:changed",
      "webhook:settings",
      "webhook:changed",
    ]) {
      onBackendEvent(name, refreshSoon);
    }
    for (const name of ["webhook:queued", "webhook:delivery"]) {
      onBackendEvent(name, () => {
        webhookRevision.value += 1;
      });
    }
    onBackendEvent("tunnel:log", () => {
      const tunnel = selectedTunnel.value;
      if (tunnel) void loadLogs(tunnel.id);
    });
  }

  async function reloadSnapshot(showLoading = true) {
    if (demoMode.value) return;
    if (showLoading) loading.value = true;
    try {
      applySnapshot(await backend.snapshot());
      lastLocalURL.value = await backend.lastLocalURL();
    } finally {
      loading.value = false;
    }
  }

  async function refresh(showLoading = true) {
    try {
      await reloadSnapshot(showLoading);
    } catch (error) {
      notify("error", t("toasts.refreshFailed"), localizedErrorMessage(error));
    }
  }

  function markBusy(key: string, value: boolean) {
    busy.value = { ...busy.value, [key]: value };
  }

  function healthKeys(tunnelId: string, providerIds: ProviderId[]): string[] {
    return providerIds.map((providerId) => healthRouteKey(tunnelId, providerId));
  }

  function clearHealthPending(keys: string[]) {
    if (keys.length === 0) return;
    const next = { ...healthPending.value };
    for (const key of keys) {
      delete next[key];
      const timer = pendingHealthTimers.get(key);
      if (timer !== undefined) window.clearTimeout(timer);
      pendingHealthTimers.delete(key);
      const demoTimer = demoHealthTimers.get(key);
      if (demoTimer !== undefined) window.clearTimeout(demoTimer);
      demoHealthTimers.delete(key);
    }
    healthPending.value = next;
  }

  function markHealthPending(tunnelId: string, providerIds: ProviderId[]) {
    const startedAt = Date.now();
    const next = { ...healthPending.value };
    for (const key of healthKeys(tunnelId, providerIds)) {
      next[key] = startedAt;
      const existing = pendingHealthTimers.get(key);
      if (existing !== undefined) window.clearTimeout(existing);
      pendingHealthTimers.set(
        key,
        window.setTimeout(() => clearHealthPending([key]), pendingHealthTimeoutMs),
      );
    }
    healthPending.value = next;
  }

  function settleHealthPending() {
    const pending = healthPending.value;
    const keys = Object.keys(pending);
    if (keys.length === 0) return;
    const fresh: string[] = [];
    for (const tunnel of tunnels.value) {
      for (const [providerId, run] of latestRunMap(tunnel)) {
        const key = healthRouteKey(tunnel.id, providerId);
        const startedAt = pending[key];
        const checkedAt = run.lastHealthAt ? Date.parse(run.lastHealthAt) : Number.NaN;
        if (startedAt !== undefined && Number.isFinite(checkedAt) && checkedAt >= startedAt) {
          fresh.push(key);
        }
      }
    }
    clearHealthPending(fresh);
  }

  function scheduleDemoHealthCheck(tunnelId: string, providerIds: ProviderId[]) {
    const keys = healthKeys(tunnelId, providerIds);
    const startedAt = healthPending.value[keys[0] ?? ""] ?? Date.now();
    for (const key of keys) {
      const existing = demoHealthTimers.get(key);
      if (existing !== undefined) window.clearTimeout(existing);
    }
    const timer = window.setTimeout(() => {
      const tunnel = tunnels.value.find((item) => item.id === tunnelId);
      if (!tunnel) {
        clearHealthPending(keys);
        return;
      }
      const runs = latestRunMap(tunnel);
      const routeCount = Math.max(configuredProviderIDs(tunnel).length, 1);
      for (const [index, key] of keys.entries()) {
        const run = runs.get(providerIds[index]!);
        if (!run || !["ONLINE", "DEGRADED"].includes(run.state)) continue;
        const score = 90 + ((index * 3) % Math.min(routeCount + 4, 9));
        run.healthScore = score;
        run.healthState = score >= 90 ? "HEALTHY" : "USABLE";
        run.latencyMs = 160 + index * 58 + Math.round(Math.random() * 80);
        run.localReachable = true;
        run.publicReachable = true;
        run.lastHealthAt = new Date().toISOString();
        run.lastError = "";
      }
      clearHealthPending(keys);
    }, Math.max(0, demoHealthCheckDelayMs - (Date.now() - startedAt)));
    for (const key of keys) demoHealthTimers.set(key, timer);
  }

  async function uploadStaticSite(files: PendingStaticFile[]): Promise<StaticSite> {
    markBusy("static-upload", true);
    staticUploadProgress.value = 0;
    if (demoMode.value) {
      try {
        for (let index = 0; index < files.length; index += 1) {
          await new Promise((resolve) => window.setTimeout(resolve, 70));
          staticUploadProgress.value = Math.round(((index + 1) / files.length) * 100);
        }
        const timestamp = new Date().toISOString();
        const indexFile =
          files.find((file) => file.path === "index.html") ??
          files.find((file) => /\.html?$/i.test(file.path));
        if (!indexFile || !hasHTMLEntry(files)) {
          throw new LocalizedError("errors.staticEntryRequired");
        }
        const site: StaticSite = {
          id: crypto.randomUUID(),
          entryPath: indexFile.path,
          fileCount: files.length,
          totalSize: files.reduce((total, file) => total + file.size, 0),
          files: files.map(({ path, size }) => ({ path, size })),
          createdAt: timestamp,
          updatedAt: timestamp,
        };
        demoStaticSites.set(site.id, site);
        return site;
      } finally {
        markBusy("static-upload", false);
      }
    }

    let draftID = "";
    try {
      const draft = await backend.beginStaticSite();
      draftID = draft.id;
      for (let index = 0; index < files.length; index += 1) {
        const pending = files[index];
        staticUploadProgress.value = Math.round((index / files.length) * 92);
        const data = await fileToBase64(pending.file);
        await backend.addStaticSiteFile(draftID, pending.path, data);
        staticUploadProgress.value = Math.round(((index + 1) / files.length) * 92);
      }
      const site = await backend.completeStaticSite(draftID);
      staticUploadProgress.value = 100;
      return site;
    } catch (error) {
      if (draftID) {
        await backend.discardStaticSiteDraft(draftID).catch(() => undefined);
      }
      throw error;
    } finally {
      markBusy("static-upload", false);
    }
  }

  async function deleteStaticSite(id: string) {
    if (!id) return;
    if (demoMode.value) {
      demoStaticSites.delete(id);
      return;
    }
    await backend.deleteStaticSite(id);
  }

  async function createTunnel(input: CreateTunnelInput) {
    markBusy("create", true);
    try {
      if (demoMode.value) {
        const timestamp = new Date().toISOString();
        const providerIds = input.providerIds?.length ? input.providerIds : [input.providerId];
        const tunnel: TunnelProfile = {
          ...input,
          staticSite: input.staticSiteId ? demoStaticSites.get(input.staticSiteId) : undefined,
          providerId: providerIds[0],
          providerIds,
          id: crypto.randomUUID(),
          isEnabled: true,
          version: 1,
          createdAt: timestamp,
          updatedAt: timestamp,
        };
        tunnels.value = [tunnel, ...tunnels.value];
        selectedTunnelId.value = tunnel.id;
      } else {
        await backend.createTunnel(input);
        await refresh(false);
      }
      if (input.sourceType === "LOCAL") lastLocalURL.value = input.localUrl;
      notify(
        "success",
        t("toasts.tunnelSaved"),
        input.sourceType === "STATIC"
          ? t("toasts.staticMounted")
          : input.localUrl,
      );
    } catch (error) {
      notify(
        "error",
        t("toasts.tunnelSaveFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy("create", false);
    }
  }

  async function createTunnels(inputs: CreateTunnelInput[]) {
    if (!inputs.length) return;
    markBusy("create", true);
    let created = 0;
    try {
      if (demoMode.value) {
        const timestamp = new Date().toISOString();
        const createdTunnels = inputs.map((input): TunnelProfile => {
          const providerIds = input.providerIds?.length ? input.providerIds : [input.providerId];
          return {
            ...input,
            staticSite: input.staticSiteId ? demoStaticSites.get(input.staticSiteId) : undefined,
            providerId: providerIds[0],
            providerIds,
            id: crypto.randomUUID(),
            isEnabled: true,
            version: 1,
            createdAt: timestamp,
            updatedAt: timestamp,
          };
        });
        tunnels.value = [...createdTunnels, ...tunnels.value];
        selectedTunnelId.value = createdTunnels[0]?.id ?? selectedTunnelId.value;
        created = createdTunnels.length;
      } else {
        let refreshError: unknown;
        for (const input of inputs) {
          await backend.createTunnel(input);
          created += 1;
        }
        try {
          await reloadSnapshot(false);
        } catch (error) {
          refreshError = error;
        }
        if (refreshError) {
          notify(
            "error",
            t("toasts.tunnelSaved"),
            localizedErrorMessage(refreshError, "toasts.refreshFailed"),
          );
        }
      }
      const localInput = inputs.find((input) => input.sourceType === "LOCAL");
      if (localInput) lastLocalURL.value = localInput.localUrl;
      notify(
        "success",
        inputs.length > 1
          ? t("toasts.tunnelsCreated", { count: inputs.length })
          : t("toasts.tunnelSaved"),
        inputs.length > 1
          ? t("toasts.tunnelsCreatedDetail", {
              url: localInput?.localUrl ?? "",
              count: inputs.length,
            })
          : inputs[0]?.sourceType === "STATIC"
            ? t("toasts.staticMounted")
            : inputs[0]?.localUrl,
      );
    } catch (error) {
      if (!demoMode.value && created > 0 && created < inputs.length) {
        await reloadSnapshot(false).catch(() => undefined);
      }
      notify(
        "error",
        inputs.length > 1
          ? t("toasts.batchCreateFailed")
          : t("toasts.tunnelSaveFailed"),
        created > 0
          ? t("toasts.partialCreateFailed", { created })
          : localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy("create", false);
    }
  }

  async function updateTunnel(id: string, input: Omit<UpdateTunnelInput, "version">) {
    const tunnel = tunnels.value.find((item) => item.id === id);
    if (!tunnel) return;
    markBusy(id, true);
    try {
      if (demoMode.value) {
        Object.assign(tunnel, input, { version: tunnel.version + 1, updatedAt: new Date().toISOString() });
        tunnel.staticSite =
          input.sourceType === "STATIC" && input.staticSiteId
            ? demoStaticSites.get(input.staticSiteId)
            : undefined;
        if (input.providerIds?.length) {
          const providerId = input.providerIds[0];
          if (providerId) tunnel.providerId = providerId;
          tunnel.providerRuns = tunnel.providerRuns?.filter((run) =>
            input.providerIds?.includes(run.providerId),
          );
          tunnel.currentRun =
            tunnel.providerRuns?.find((run) => run.providerId === tunnel.providerId) ??
            tunnel.providerRuns?.[0];
        }
      } else {
        await backend.updateTunnel(id, { ...input, version: tunnel.version });
        await refresh(false);
      }
      if (input.sourceType === "LOCAL" && input.localUrl) lastLocalURL.value = input.localUrl;
      notify("success", t("toasts.tunnelUpdated"));
    } catch (error) {
      notify(
        "error",
        t("toasts.tunnelUpdateFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy(id, false);
    }
  }

  async function deleteTunnel(id: string) {
    markBusy(id, true);
    clearHealthPending(
      Object.keys(healthPending.value).filter((key) => key.startsWith(`${id}:`)),
    );
    try {
      if (demoMode.value) {
        tunnels.value = tunnels.value.filter((tunnel) => tunnel.id !== id);
      } else {
        await backend.deleteTunnel(id);
        await refresh(false);
      }
      notify("info", t("toasts.tunnelDeleted"));
    } catch (error) {
      notify("error", t("toasts.deleteFailed"), localizedErrorMessage(error));
      throw error;
    } finally {
      markBusy(id, false);
    }
  }

  async function startTunnel(id: string, replaceActive = false) {
    const tunnel = tunnels.value.find((item) => item.id === id);
    const providerIds = tunnel ? configuredProviderIDs(tunnel) : [];
    const keys = healthKeys(id, providerIds);
    markHealthPending(id, providerIds);
    let succeeded = false;
    markBusy(id, true);
    try {
      if (demoMode.value) {
        const startedProviders = simulateStart(id);
        scheduleDemoHealthCheck(id, startedProviders);
      } else {
        await backend.startTunnel(id, replaceActive);
        await refresh(false);
      }
      succeeded = true;
    } catch (error) {
      notify(
        "error",
        replaceActive ? t("toasts.linkRefreshFailed") : t("toasts.startFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      if (!succeeded) clearHealthPending(keys);
      markBusy(id, false);
    }
  }

  async function stopTunnel(id: string) {
    markBusy(id, true);
    clearHealthPending(Object.keys(healthPending.value).filter((key) => key.startsWith(`${id}:`)));
    try {
      if (demoMode.value) {
        const tunnel = tunnels.value.find((item) => item.id === id);
        if (tunnel) {
          const endedAt = new Date().toISOString();
          tunnel.providerRuns = tunnel.providerRuns?.map((run) => ({
            ...run,
            state: "STOPPED",
            endedAt,
          }));
          tunnel.currentRun = undefined;
        }
      } else {
        await backend.stopTunnel(id);
        await refresh(false);
      }
      notify("info", t("toasts.tunnelStopped"));
    } catch (error) {
      notify("error", t("toasts.stopFailed"), localizedErrorMessage(error));
    } finally {
      markBusy(id, false);
    }
  }

  async function refreshTunnel(id: string) {
    const tunnel = tunnels.value.find((item) => item.id === id);
    const providerIds = tunnel ? configuredProviderIDs(tunnel) : [];
    const keys = healthKeys(id, providerIds);
    markHealthPending(id, providerIds);
    let succeeded = false;
    markBusy(id, true);
    try {
      if (demoMode.value) {
        await new Promise((resolve) => window.setTimeout(resolve, 650));
        const refreshedProviders = simulateStart(id);
        scheduleDemoHealthCheck(id, refreshedProviders);
      } else {
        await backend.refreshTunnelLink(id);
        await refresh(false);
      }
      succeeded = true;
      notify(
        "success",
        t("toasts.newLink"),
        t("toasts.oldLinkInvalid"),
      );
    } catch (error) {
      notify(
        "error",
        t("toasts.linkRefreshFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      if (!succeeded) clearHealthPending(keys);
      markBusy(id, false);
    }
  }

  async function refreshTunnelProvider(id: string, providerId: string) {
    const busyKey = `refresh-provider:${id}:${providerId}`;
    const routeID = providerId as ProviderId;
    const pendingKeys = healthKeys(id, [routeID]);
    markHealthPending(id, [routeID]);
    let succeeded = false;
    markBusy(busyKey, true);
    try {
      if (demoMode.value) {
        await new Promise((resolve) => window.setTimeout(resolve, 520));
        const tunnel = tunnels.value.find((item) => item.id === id);
        const provider = providers.value.find((item) => item.id === providerId);
        if (tunnel && provider?.isEnabled !== false) {
          const runs = [...(tunnel.providerRuns ?? [])];
          const existingIndex = runs.findIndex((run) => run.providerId === providerId);
          const run: TunnelRun = {
            id: crypto.randomUUID(),
            profileId: id,
            providerId: routeID,
            publicUrl: demoPublicURL(routeID),
            state: "ONLINE",
            healthScore: 0,
            healthState: "UNKNOWN",
            latencyMs: 0,
            localReachable: false,
            publicReachable: false,
            startedAt: new Date().toISOString(),
          };
          if (existingIndex >= 0) {
            runs[existingIndex] = run;
          } else {
            runs.push(run);
          }
          tunnel.providerRuns = runs;
          tunnel.currentRun =
            runs.find((candidate) => candidate.providerId === tunnel.providerId) ?? runs[0];
          scheduleDemoHealthCheck(id, [routeID]);
        }
      } else {
        await backend.refreshTunnelProviderLink(id, providerId);
        await refresh(false);
      }
      succeeded = true;
      notify(
        "success",
        t("toasts.providerLinkRefreshed", { provider: providerNames[providerId as ProviderId] }),
        t("toasts.oldLinkInvalid"),
      );
    } catch (error) {
      notify(
        "error",
        t("toasts.providerLinkRefreshFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      if (!succeeded) clearHealthPending(pendingKeys);
      markBusy(busyKey, false);
    }
  }

  async function changeProvider(id: string, providerId: string) {
    markBusy(id, true);
    try {
      if (demoMode.value) {
        const tunnel = tunnels.value.find((item) => item.id === id);
        if (tunnel) {
          tunnel.providerId = providerId as TunnelProfile["providerId"];
          tunnel.providerIds = [tunnel.providerId];
          tunnel.providerRuns = tunnel.providerRuns?.filter(
            (run) => run.providerId === tunnel.providerId,
          );
          tunnel.currentRun = tunnel.providerRuns?.[0];
        }
      } else {
        await backend.changeTunnelProvider(id, providerId);
        await refresh(false);
      }
      notify("success", t("toasts.providerChanged"));
    } catch (error) {
      notify(
        "error",
        t("toasts.providerChangeFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy(id, false);
    }
  }

  async function setTunnelEnabled(id: string, enabled: boolean) {
    const tunnel = tunnels.value.find((item) => item.id === id);
    if (!tunnel) return;
    const providerIds = configuredProviderIDs(tunnel);
    const keys = healthKeys(id, providerIds);
    if (enabled) markHealthPending(id, providerIds);
    let succeeded = false;
    markBusy(id, true);
    try {
      if (demoMode.value) {
        if (enabled) {
          const startedProviders = simulateStart(id);
          scheduleDemoHealthCheck(id, startedProviders);
          tunnel.version += 1;
          tunnel.updatedAt = new Date().toISOString();
        } else {
          const endedAt = new Date().toISOString();
          tunnel.providerRuns = tunnel.providerRuns?.map((run) => ({
            ...run,
            state: "STOPPED",
            endedAt,
          }));
          tunnel.currentRun = undefined;
          tunnel.isEnabled = false;
          tunnel.version += 1;
          tunnel.updatedAt = new Date().toISOString();
        }
      } else {
        if (enabled) {
          await backend.setTunnelEnabled(id, true);
          await backend.startTunnel(id);
        } else {
          await backend.stopTunnel(id);
          await backend.setTunnelEnabled(id, false);
        }
        await refresh(false);
      }
      succeeded = true;
      notify(
        "success",
        enabled ? t("toasts.tunnelEnabled") : t("toasts.tunnelDisabled"),
        enabled
          ? t("toasts.tunnelEnabledDetail")
          : t("toasts.tunnelDisabledDetail"),
      );
    } catch (error) {
      if (!demoMode.value) await refresh(false);
      notify(
        "error",
        enabled ? t("toasts.enableFailed") : t("toasts.disableFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      if (enabled && !succeeded) clearHealthPending(keys);
      markBusy(id, false);
    }
  }

  async function removeTunnelProvider(id: string, providerId: TunnelProfile["providerId"]) {
    const tunnel = tunnels.value.find((item) => item.id === id);
    if (!tunnel) return;
    const providerIds = configuredProviderIDs(tunnel);
    if (providerIds.length <= 1 || !providerIds.includes(providerId)) return;

    markBusy(id, true);
    clearHealthPending(healthKeys(id, [providerId]));
    try {
      if (demoMode.value) {
        const remaining = providerIds.filter((candidate) => candidate !== providerId);
        tunnel.providerIds = remaining;
        tunnel.providerId = remaining[0]!;
        tunnel.providerRuns = tunnel.providerRuns?.filter(
          (run) => run.providerId !== providerId,
        );
        tunnel.currentRun = tunnel.providerRuns?.find(
          (run) => run.providerId === tunnel.providerId,
        );
        tunnel.version += 1;
        tunnel.updatedAt = new Date().toISOString();
      } else {
        await backend.removeTunnelProvider(id, providerId);
        await refresh(false);
      }
      notify(
        "success",
        t("toasts.providerRemoved"),
        t("toasts.providerRemovedDetail", { provider: providerNames[providerId] }),
      );
    } catch (error) {
      notify(
        "error",
        t("toasts.providerRemoveFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy(id, false);
    }
  }

  async function checkHealth(id: string, runId?: string): Promise<HealthSnapshot | undefined> {
    const busyKey = `health:${runId ?? id}`;
    markBusy(busyKey, true);
    try {
      let result: HealthSnapshot | undefined;
      if (demoMode.value) {
        const tunnel = tunnels.value.find((item) => item.id === id);
        const runs = tunnel ? [...latestRunMap(tunnel).values()] : [];
        const run = runId ? runs.find((item) => item.id === runId) : tunnel?.currentRun;
        if (run) {
          result = {
            score: run.healthScore,
            state: run.healthState,
            latencyMs: run.latencyMs,
            localReachable: run.localReachable,
            publicReachable: run.publicReachable,
            checkedAt: new Date().toISOString(),
          };
          run.lastHealthAt = result.checkedAt;
        }
      } else {
        result = await backend.checkTunnelHealth(id, runId);
        await refresh(false);
      }
      notify(
        "success",
        t("toasts.healthComplete"),
        result
          ? t("toasts.healthDetail", {
              score: result.score,
              latency: result.latencyMs,
            })
          : undefined,
      );
      return result;
    } catch (error) {
      notify(
        "error",
        t("toasts.healthFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy(busyKey, false);
    }
  }

  async function loadLogs(id: string) {
    selectedTunnelId.value = id;
    if (demoMode.value) {
      logs.value[id] ??= [];
      return;
    }
    try {
      logs.value[id] = await backend.listLogs(id);
    } catch (error) {
      notify("error", t("toasts.logsFailed"), localizedErrorMessage(error));
    }
  }

  async function checkProvider(id: string) {
    markBusy(`provider:${id}`, true);
    try {
      if (demoMode.value) {
        const provider = providers.value.find((item) => item.id === id);
        if (provider) {
          provider.status = "HEALTHY";
          provider.lastCheckedAt = new Date().toISOString();
        }
      } else {
        await backend.checkProvider(id);
        await refresh(false);
      }
      notify("success", t("toasts.coreCheckComplete"));
    } catch (error) {
      notify(
        "error",
        t("toasts.coreCheckFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy(`provider:${id}`, false);
    }
  }

  async function installProviderCore(id: string) {
    markBusy(`provider:${id}`, true);
    try {
      if (demoMode.value) {
        await new Promise((resolve) => window.setTimeout(resolve, 900));
        const provider = providers.value.find((item) => item.id === id);
        if (provider) {
          provider.coreVersion = "2026.11.0";
          provider.status = "HEALTHY";
        }
      } else {
        await backend.installProviderCore(id);
      }
      notify("success", t("toasts.coreUpdateStarted"));
    } catch (error) {
      notify(
        "error",
        t("toasts.coreUpdateFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy(`provider:${id}`, false);
    }
  }

  async function rollbackProviderCore(id: string) {
    markBusy(`provider:${id}`, true);
    try {
      if (demoMode.value) {
        await new Promise((resolve) => window.setTimeout(resolve, 600));
      } else {
        await backend.rollbackProviderCore(id);
      }
      notify("success", t("toasts.coreRollbackStarted"));
    } catch (error) {
      notify(
        "error",
        t("toasts.coreRollbackFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy(`provider:${id}`, false);
    }
  }

  async function updateProvider(id: string, input: Record<string, unknown>) {
    markBusy(`provider:${id}`, true);
    try {
      if (demoMode.value) {
        const provider = providers.value.find((item) => item.id === id);
        if (provider) {
          Object.assign(provider, input);
          if (input.isEnabled === false) {
            for (const tunnel of tunnels.value) {
              const endedAt = new Date().toISOString();
              tunnel.providerRuns = tunnel.providerRuns?.map((run) =>
                run.providerId === id ? { ...run, state: "STOPPED", endedAt } : run,
              );
              tunnel.currentRun = activeTunnelRuns(tunnel)[0];
            }
          }
        }
      } else {
        await backend.updateProvider(id, input);
        await refresh(false);
      }
      notify("success", t("toasts.providerSaved"));
    } catch (error) {
      notify(
        "error",
        t("toasts.providerSaveFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy(`provider:${id}`, false);
    }
  }

  async function updateLocalInterface(listen: string) {
    markBusy("interface", true);
    try {
      if (demoMode.value) {
        const normalized = listen.trim();
        const enabled = normalized !== "";
        api.value = {
          ...api.value,
          enabled,
          listen: normalized,
          state: enabled ? "RUNNING" : "DISABLED",
          lastError: "",
        };
        mcp.value = {
          ...mcp.value,
          enabled,
          state: enabled ? "RUNNING" : "DISABLED",
          lastError: "",
        };
      } else {
        const settings: LocalInterfaceSettings =
          await backend.updateLocalInterfaceSettings(listen);
        api.value = settings.api;
        mcp.value = settings.mcp;
      }
      notify(
        "success",
        api.value.enabled
          ? t("toasts.interfaceEnabled")
          : t("toasts.interfaceDisabled"),
        api.value.enabled
          ? t("toasts.interfaceEnabledDetail", { address: api.value.listen })
          : t("toasts.interfaceDisabledDetail"),
      );
    } catch (error) {
      if (!demoMode.value) {
        const [apiSettings, mcpSettings] = await Promise.all([
          backend.getAPISettings().catch(() => api.value),
          backend.getMCPSettings().catch(() => mcp.value),
        ]);
        api.value = apiSettings;
        mcp.value = mcpSettings;
      }
      notify(
        "error",
        t("toasts.interfaceUpdateFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy("interface", false);
    }
  }

  async function updateMCP(
    enabled: boolean,
    permission: MCPPermission,
    acknowledgeRisk: boolean,
  ) {
    markBusy("mcp", true);
    try {
      if (demoMode.value) {
        if (
          permission === "FULL" &&
          mcp.value.permission !== "FULL" &&
          !acknowledgeRisk
        ) {
          throw new LocalizedError("errors.fullPermissionRisk");
        }
        mcp.value = {
          ...mcp.value,
          enabled,
          permission,
          state: enabled ? "RUNNING" : "DISABLED",
          lastError: "",
          riskAcknowledgedAt:
            permission === "FULL"
              ? acknowledgeRisk || mcp.value.permission === "FULL"
                ? new Date().toISOString()
                : undefined
              : undefined,
        };
      } else {
        mcp.value = await backend.updateMCPSettings(
          enabled,
          permission,
          acknowledgeRisk,
        );
      }
      notify(
        "success",
        enabled ? t("toasts.mcpEnabled") : t("toasts.mcpSaved"),
        t("toasts.mcpPermission", {
          permission:
            permission === "BASIC"
              ? t("settings.permissionBasicLabel")
              : permission === "ADVANCED"
                ? t("settings.permissionAdvancedLabel")
                : t("settings.permissionFullLabel"),
        }),
      );
    } catch (error) {
      if (!demoMode.value) {
        mcp.value = await backend.getMCPSettings().catch(() => mcp.value);
      }
      notify(
        "error",
        t("toasts.mcpUpdateFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy("mcp", false);
    }
  }

  async function updateWebhookSettings(input: UpdateWebhookSettingsInput) {
    markBusy("webhooks", true);
    try {
      webhookSettings.value = demoMode.value
        ? { ...webhookSettings.value, ...input }
        : await backend.updateWebhookSettings(input);
      notify(
        "success",
        webhookSettings.value.enabled
          ? t("toasts.webhookEnabled")
          : t("toasts.webhookPaused"),
        t("toasts.webhookSettingsDetail", {
          timeout: webhookSettings.value.timeoutSeconds,
          attempts: webhookSettings.value.maxAttempts,
        }),
      );
      return webhookSettings.value;
    } catch (error) {
      notify(
        "error",
        t("toasts.webhookSettingsFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy("webhooks", false);
    }
  }

  async function loadWebhooks(tunnelId: string): Promise<Webhook[]> {
    if (demoMode.value) {
      const webhooks = toRaw(demoWebhookStore.value[tunnelId] ?? []).map((webhook) =>
        toRaw(webhook),
      );
      return structuredClone(webhooks);
    }
    return backend.listWebhooks(tunnelId);
  }

  async function createWebhook(
    tunnelId: string,
    input: CreateWebhookInput,
  ): Promise<Webhook> {
    markBusy(`webhooks:${tunnelId}`, true);
    try {
      let created: Webhook;
      if (demoMode.value) {
        const timestamp = new Date().toISOString();
        created = {
          ...input,
          id: crypto.randomUUID(),
          tunnelId,
          state: "ACTIVE",
          headers: input.headers ? { ...input.headers } : undefined,
          eventTypes: [...input.eventTypes],
          signingSecretMasked: "whsec_demo••••••••new1",
          signingSecret: `whsec_${base64URL(crypto.getRandomValues(new Uint8Array(32)))}`,
          version: 1,
          consecutiveFailures: 0,
          createdAt: timestamp,
          updatedAt: timestamp,
        };
        demoWebhookStore.value = {
          ...demoWebhookStore.value,
          [tunnelId]: [
            ...(demoWebhookStore.value[tunnelId] ?? []).map((webhook) => toRaw(webhook)),
            created,
          ],
        };
        const tunnel = tunnels.value.find((item) => item.id === tunnelId);
        if (tunnel) tunnel.webhooks = [...(tunnel.webhooks ?? []), created];
      } else {
        created = await backend.createWebhook(tunnelId, input);
      }
      notify(
        "success",
        t("toasts.webhookCreated"),
        t("toasts.secretOnce"),
      );
      return created;
    } catch (error) {
      notify(
        "error",
        t("toasts.webhookCreateFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy(`webhooks:${tunnelId}`, false);
    }
  }

  async function updateWebhook(
    tunnelId: string,
    webhookId: string,
    input: UpdateWebhookInput,
  ): Promise<Webhook> {
    markBusy(`webhooks:${tunnelId}`, true);
    try {
      let updated: Webhook;
      if (demoMode.value) {
        const current = demoWebhookStore.value[tunnelId]?.find(
          (webhook) => webhook.id === webhookId,
        );
        if (!current) throw new LocalizedError("errors.webhookNotFound");
        if (current.version !== input.version) {
          throw new LocalizedError("errors.webhookChanged");
        }
        updated = {
          ...current,
          ...input,
          eventTypes: input.eventTypes ? [...input.eventTypes] : [...current.eventTypes],
          headers: input.headers ? { ...input.headers } : { ...current.headers },
          version: current.version + 1,
          updatedAt: new Date().toISOString(),
        };
        demoWebhookStore.value = {
          ...demoWebhookStore.value,
          [tunnelId]: (demoWebhookStore.value[tunnelId] ?? []).map((webhook) =>
            webhook.id === webhookId ? updated : toRaw(webhook),
          ),
        };
      } else {
        updated = await backend.updateWebhook(tunnelId, webhookId, input);
      }
      notify(
        "success",
        t("toasts.webhookSaved"),
        input.signingSecret ? t("toasts.webhookSecretRotated") : undefined,
      );
      return updated;
    } catch (error) {
      notify(
        "error",
        t("toasts.webhookSaveFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy(`webhooks:${tunnelId}`, false);
    }
  }

  async function deleteWebhook(tunnelId: string, webhookId: string) {
    markBusy(`webhooks:${tunnelId}`, true);
    try {
      if (demoMode.value) {
        demoWebhookStore.value = {
          ...demoWebhookStore.value,
          [tunnelId]: (demoWebhookStore.value[tunnelId] ?? [])
            .filter((webhook) => webhook.id !== webhookId)
            .map((webhook) => toRaw(webhook)),
        };
      } else {
        await backend.deleteWebhook(tunnelId, webhookId);
      }
      notify("info", t("toasts.webhookDeleted"));
    } catch (error) {
      notify(
        "error",
        t("toasts.webhookDeleteFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy(`webhooks:${tunnelId}`, false);
    }
  }

  async function testWebhook(
    tunnelId: string,
    webhookId: string,
    eventType = "",
  ): Promise<WebhookDelivery> {
    try {
      const delivery = demoMode.value
        ? demoDelivery(tunnelId, webhookId, eventType || "webhook.test.requested")
        : await backend.sendWebhookTest(tunnelId, webhookId, eventType);
      if (demoMode.value) demoDeliveries.value = [delivery, ...demoDeliveries.value];
      notify(
        "success",
        t("toasts.testQueued"),
        t("toasts.testQueuedDetail"),
      );
      webhookRevision.value += 1;
      return delivery;
    } catch (error) {
      notify(
        "error",
        t("toasts.testFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    }
  }

  async function listWebhookDeliveries(
    tunnelId: string,
    webhookId: string,
  ): Promise<WebhookDelivery[]> {
    if (demoMode.value) {
      return structuredClone(
        demoDeliveries.value
          .filter(
            (delivery) =>
              delivery.tunnelId === tunnelId && delivery.webhookId === webhookId,
          )
          .map((delivery) => toRaw(delivery)),
      );
    }
    return backend.listWebhookDeliveries(tunnelId, webhookId, 20);
  }

  async function replayWebhookDelivery(
    tunnelId: string,
    webhookId: string,
    deliveryId: string,
  ): Promise<WebhookDelivery> {
    try {
      const delivery = demoMode.value
        ? demoDelivery(tunnelId, webhookId, "webhook.test.requested")
        : await backend.replayWebhookDelivery(tunnelId, webhookId, deliveryId);
      if (demoMode.value) demoDeliveries.value = [delivery, ...demoDeliveries.value];
      notify("success", t("toasts.deliveryQueued"));
      webhookRevision.value += 1;
      return delivery;
    } catch (error) {
      notify(
        "error",
        t("toasts.replayFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    }
  }

  async function previewVariable(
    input: VariablePreviewInput,
  ): Promise<VariablePreviewResult> {
    if (!demoMode.value) return backend.previewVariable(input);
    const tunnel = tunnels.value.find((item) => item.id === input.tunnelId);
    const values = new Map<string, string>([
      ["system.app.name", "Apace"],
      ["system.app.version", version.value],
      ["system.time.utc", new Date().toISOString()],
      ["service.api.state", api.value.state],
      ["service.mcp.state", mcp.value.state],
      ["tunnel.id", tunnel?.id ?? ""],
      ["tunnel.name", tunnel?.name ?? ""],
      ["tunnel.url", tunnel?.currentRun?.publicUrl ?? ""],
      ["tunnel.result.status", tunnel?.currentRun?.state ?? "STOPPED"],
      ["health.score", String(tunnel?.currentRun?.healthScore ?? 0)],
      ["health.state", tunnel?.currentRun?.healthState ?? "UNKNOWN"],
      ["event.type", "tunnel.state.changed"],
      ["event.id", "demo-event"],
    ]);
    const traces: VariablePreviewResult["traces"] = [];
    const output = input.template.replace(/\{([A-Za-z][A-Za-z0-9_.-]*)\}/g, (token, key, offset) => {
      const value = values.get(key);
      if (value === undefined) return token;
      traces.push({
        key,
        token,
        start: offset,
        end: offset + token.length,
        type: "string",
        source: key,
        cacheState: "bypass",
        resolvedAt: new Date().toISOString(),
        sensitive: key.includes("id"),
        valueMasked: key.includes("id"),
      });
      return value;
    });
    return { output, destination: input.destination, traces };
  }

  async function backupData(): Promise<BackupInfo | undefined> {
    markBusy("backup", true);
    try {
      let backup: BackupInfo;
      if (demoMode.value) {
        await new Promise((resolve) => window.setTimeout(resolve, 520));
        const timestamp = new Date();
        backup = {
          path: `/demo/Apace/backups/apace-${timestamp
            .toISOString()
            .replace(/[:.]/g, "-")}.db`,
          createdAt: timestamp.toISOString(),
          size: 842_752,
        };
      } else {
        backup = await backend.backupData();
      }
      notify("success", t("toasts.backupComplete"), backup.path);
      return backup;
    } catch (error) {
      notify("error", t("toasts.backupFailed"), localizedErrorMessage(error));
      throw error;
    } finally {
      markBusy("backup", false);
    }
  }

  async function restoreData(file: File): Promise<RestoreInfo | undefined> {
    markBusy("restore", true);
    try {
      await validateRestoreFile(file);
      let info: RestoreInfo;
      if (demoMode.value) {
        await new Promise((resolve) => window.setTimeout(resolve, 760));
        const timestamp = new Date();
        info = {
          restoredAt: timestamp.toISOString(),
          sourceSize: file.size,
          schemaVersion: 4,
          safetyBackup: {
            path: `/demo/Apace/backups/apace-pre-restore-${timestamp
              .toISOString()
              .replace(/[:.]/g, "-")}.db`,
            createdAt: timestamp.toISOString(),
            size: 842_752,
          },
        };
      } else {
        info = await backend.restoreData(await fileToBase64(file));
      }

      if (!demoMode.value) {
        try {
          applySnapshot(await backend.snapshot());
          variables.value = await backend.listVariables();
          lastLocalURL.value = await backend.lastLocalURL();
          apiToken.value = "";
          mcpToken.value = "";
          logs.value = {};
        } catch (error) {
          info.warnings = [
            ...(info.warnings ?? []),
            localizedErrorMessage(error, "toasts.refreshFailed"),
          ];
        }
      }

      const restoredAt = formatDateTime(info.restoredAt);
      notify(
        "success",
        t("toasts.restoreComplete"),
        t("toasts.restoreDetail", {
          time: restoredAt,
          path: info.safetyBackup.path,
        }),
      );
      if (info.warnings?.length) {
        notify(
          "info",
          t("toasts.restoreWarnings"),
          t("toasts.restoreWarningsDetail", { count: info.warnings.length }),
        );
      }
      return info;
    } catch (error) {
      notify("error", t("toasts.restoreFailed"), localizedErrorMessage(error));
      throw error;
    } finally {
      markBusy("restore", false);
    }
  }

  async function rotateToken() {
    markBusy("token", true);
    try {
      if (demoMode.value) {
        api.value.tokenMasked = "apc_••••••••••••9d71";
        api.value.lastRotatedAt = new Date().toISOString();
        apiToken.value = "apc_demo_token_9d71";
      } else {
        api.value = await backend.rotateAPIToken();
        apiToken.value = await backend.revealAPIToken();
      }
      notify(
        "success",
        t("toasts.tokenRotated"),
        t("toasts.tokenInvalidated"),
      );
    } catch (error) {
      notify(
        "error",
        t("toasts.tokenRotationFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy("token", false);
    }
  }

  async function revealToken() {
    if (apiToken.value) return apiToken.value;
    apiToken.value = demoMode.value ? "apc_demo_token_4f2a" : await backend.revealAPIToken();
    return apiToken.value;
  }

  async function rotateMCPToken() {
    markBusy("mcp-token", true);
    try {
      if (demoMode.value) {
        mcp.value.tokenMasked = "apc_••••••••••••2b78";
        mcp.value.lastRotatedAt = new Date().toISOString();
        mcpToken.value = "apc_demo_mcp_token_2b78";
      } else {
        mcp.value = await backend.rotateMCPToken();
        mcpToken.value = await backend.revealMCPToken();
      }
      notify(
        "success",
        t("toasts.mcpTokenRotated"),
        t("toasts.mcpTokenInvalidated"),
      );
    } catch (error) {
      notify(
        "error",
        t("toasts.mcpTokenRotationFailed"),
        localizedErrorMessage(error),
      );
    } finally {
      markBusy("mcp-token", false);
    }
  }

  async function revealMCPToken() {
    if (mcpToken.value) return mcpToken.value;
    mcpToken.value = demoMode.value ? "apc_demo_mcp_token_7c31" : await backend.revealMCPToken();
    return mcpToken.value;
  }

  async function openExternal(url: string) {
    if (demoMode.value) {
      window.open(url, "_blank", "noopener,noreferrer");
      return;
    }
    await backend.openExternalURL(url);
  }

  async function copyText(value: string, label = t("toasts.copied")) {
    try {
      const copied = await backend.copyText(value);
      if (!copied) throw new Error("clipboard unavailable");
      notify("success", label);
    } catch {
      notify(
        "error",
        t("toasts.clipboardUnavailable"),
        t("toasts.clipboardManual"),
      );
    }
  }

  function notify(tone: ToastMessage["tone"], title: string, detail?: string) {
    const message = { id: ++toastID, tone, title, detail };
    toasts.value = latestToasts([...toasts.value, message]);
    window.setTimeout(() => {
      toasts.value = toasts.value.filter((toast) => toast.id !== message.id);
    }, 4_200);
  }

  function dismissToast(id: number) {
    toasts.value = toasts.value.filter((toast) => toast.id !== id);
  }

  function demoPublicURL(providerId: ProviderId, suffix = Math.random().toString(36).slice(2, 8)) {
    if (providerId === "cloudflare") return `https://${suffix}-cf.trycloudflare.com`;
    if (providerId === "serveo") return `https://${suffix}.serveo.net`;
    if (providerId === "localhost.run") return `https://${suffix}.localhost.run`;
    return `https://${suffix}-lt.loca.lt`;
  }

  function simulateStart(id: string): ProviderId[] {
    const tunnel = tunnels.value.find((item) => item.id === id);
    if (!tunnel) return [];
    const suffix = Math.random().toString(36).slice(2, 8);
    const runs = configuredProviderIDs(tunnel).map((providerId, index): TunnelRun => {
      return {
        id: crypto.randomUUID(),
        profileId: id,
        providerId,
        publicUrl: demoPublicURL(providerId, suffix),
        state: "ONLINE",
        healthScore: 0,
        healthState: "UNKNOWN",
        latencyMs: 0,
        localReachable: false,
        publicReachable: false,
        startedAt: new Date().toISOString(),
      };
    });
    tunnel.providerIds = configuredProviderIDs(tunnel);
    tunnel.providerId = tunnel.providerIds[0];
    tunnel.providerRuns = runs;
    tunnel.currentRun = runs[0];
    tunnel.isEnabled = true;
    return configuredProviderIDs(tunnel);
  }

  return {
    activeView,
    version,
    providers,
    tunnels,
    api,
    mcp,
    lastLocalURL,
    logs,
    loading,
    demoMode,
    busy,
    healthPending,
    toasts,
    apiToken,
    mcpToken,
    staticUploadProgress,
    selectedTunnelId,
    selectedTunnel,
    webhookSettings,
    webhookEvents,
    webhookRevision,
    variables,
    activeCount,
    routeOnlineCount,
    attentionCount,
    providerById,
    init,
    refresh,
    uploadStaticSite,
    deleteStaticSite,
    createTunnel,
    createTunnels,
    updateTunnel,
    deleteTunnel,
    startTunnel,
    stopTunnel,
    refreshTunnel,
    refreshTunnelProvider,
    changeProvider,
    removeTunnelProvider,
    setTunnelEnabled,
    checkHealth,
    loadLogs,
    checkProvider,
    installProviderCore,
    rollbackProviderCore,
    updateProvider,
    updateLocalInterface,
    updateMCP,
    updateWebhookSettings,
    loadWebhooks,
    createWebhook,
    updateWebhook,
    deleteWebhook,
    testWebhook,
    listWebhookDeliveries,
    replayWebhookDelivery,
    previewVariable,
    backupData,
    restoreData,
    rotateToken,
    revealToken,
    rotateMCPToken,
    revealMCPToken,
    openExternal,
    copyText,
    notify,
    dismissToast,
  };
});

function base64URL(bytes: Uint8Array): string {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function demoDelivery(
  tunnelId: string,
  webhookId: string,
  eventType: string,
): WebhookDelivery {
  const timestamp = new Date().toISOString();
  const id = crypto.randomUUID();
  return {
    id,
    webhookId,
    tunnelId,
    eventId: crypto.randomUUID(),
    eventType,
    event: {
      id: crypto.randomUUID(),
      type: eventType,
      schemaVersion: "1",
      occurredAt: timestamp,
      tunnelId,
      data: { test: true },
    },
    requestUrl: "https://hooks.example.com/apace",
    requestHeaders: { Authorization: "••••••••", "Content-Type": "application/json" },
    requestBody: '{"test":true}',
    state: "PENDING",
    attemptCount: 0,
    nextAttemptAt: timestamp,
    createdAt: timestamp,
    updatedAt: timestamp,
  };
}
