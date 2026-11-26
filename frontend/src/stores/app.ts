import { defineStore } from "pinia";
import { computed, ref, toRaw } from "vue";
import { backend, onBackendEvent } from "../lib/backend";
import {
  activeTunnelRuns,
  configuredProviderIDs,
  latestRunMap,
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
  lastError: "公网响应超时",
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
    name: "设计预览",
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
    name: "订单 API",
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
      lastError: "公网响应超时",
      startedAt: new Date(now - 4_100_000).toISOString(),
    },
  },
  {
    id: "tunnel-webhook",
    name: "Webhook 回放",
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
    description: "官方临时隧道，使用托管 cloudflared 核心。",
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
    description: "内置 Go 客户端，公共代理建立临时链接。",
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
    description: "内置 SSH 客户端，通过 serveo.net 建立临时链接。",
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
    description: "内置 SSH 客户端，通过 localhost.run 建立临时链接。",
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
  { type: "tunnel.log.created", description: "隧道产生一条运行日志。" },
  { type: "tunnel.state.changed", description: "隧道运行状态发生变化。" },
  { type: "tunnel.health.changed", description: "隧道健康检查产生新结果。" },
  { type: "tunnel.url.changed", description: "隧道获得或更换公网地址。" },
  { type: "tunnel.run.ended", description: "一次隧道运行结束。" },
  { type: "webhook.test.requested", description: "用户在设置中发送的测试事件。" },
];

const demoVariables: VariableCatalogEntry[] = [
  ["system.app.name", "string", "应用名称。", "系统", "none", "public"],
  ["system.app.version", "string", "当前应用版本。", "系统", "none", "public"],
  ["system.time.utc", "string", "当前 UTC 时间，RFC 3339 格式。", "系统", "none", "public"],
  ["service.api.state", "string", "REST API 运行状态。", "服务", "none", "public"],
  ["service.mcp.state", "string", "MCP 运行状态。", "服务", "none", "public"],
  ["tunnel.id", "string", "当前隧道 ID。", "隧道", "none", "internal"],
  ["tunnel.name", "string", "当前隧道名称。", "隧道", "none", "internal"],
  ["tunnel.url", "string", "当前隧道的公网 HTTP(S) 地址。", "隧道", "none", "public"],
  ["tunnel.result.status", "string", "适合通知使用的隧道结果状态。", "隧道", "none", "public"],
  ["health.score", "number", "当前隧道健康分数。", "健康", "none", "public"],
  ["health.state", "string", "当前隧道健康状态。", "健康", "none", "public"],
  ["event.id", "string", "当前 Webhook 事件 ID。", "事件", "none", "internal"],
  ["event.type", "string", "当前 Webhook 事件类型。", "事件", "none", "public"],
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
      name: "发布通知",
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
      name: "审计归档",
      state: "PAUSED",
      urlTemplate: "https://audit.example.com/apace/{event.type}",
      eventTypes: ["tunnel.log.created", "tunnel.run.ended"],
      allowPrivateTargets: false,
      signingSecretMasked: "whsec_demo••••••••7b11",
      version: 1,
      consecutiveFailures: 2,
      lastDeliveryAt: new Date(now - 3_600_000).toISOString(),
      lastError: "端点返回 HTTP 503",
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
    message: "健康检查通过 · 本地 12ms · 公网 214ms",
    createdAt: new Date(now - 12_000).toISOString(),
  },
  {
    id: 4,
    runId: "run-portal",
    providerId: "cloudflare",
    level: "INFO",
    message: "公网入口已建立 https://quiet-forest-17.trycloudflare.com",
    createdAt: new Date(now - 1_900_000).toISOString(),
  },
  {
    id: 3,
    runId: "run-portal",
    providerId: "cloudflare",
    level: "INFO",
    message: "cloudflared 已启动",
    createdAt: new Date(now - 1_920_000).toISOString(),
  },
  {
    id: 2,
    runId: "run-api",
    providerId: "serveo",
    level: "WARN",
    message: "公网健康检查连续失败 3 次，运行状态转为 DEGRADED",
    createdAt: new Date(now - 46_000).toISOString(),
  },
  {
    id: 1,
    runId: "run-api",
    providerId: "serveo",
    level: "INFO",
    message: "SSH 远端转发已创建",
    createdAt: new Date(now - 4_100_000).toISOString(),
  },
];

export const useAppStore = defineStore("app", () => {
  const activeView = ref<ViewID>("tunnels");
  const version = ref("0.5.5-dev");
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
  }

  function useDemoData() {
    demoMode.value = true;
    applySnapshot({
      version: "0.5.5-demo",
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
      notify("error", "无法连接后端", errorMessage(error));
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
      notify("error", "刷新失败", errorMessage(error));
    }
  }

  function markBusy(key: string, value: boolean) {
    busy.value = { ...busy.value, [key]: value };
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
        if (!indexFile || !hasHTMLEntry(files)) throw new Error("静态站点需要至少一个 HTML 文件");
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
        "隧道已保存",
        input.sourceType === "STATIC" ? "静态站点已挂载到所选服务商路由" : input.localUrl,
      );
    } catch (error) {
      notify("error", "保存隧道失败", errorMessage(error));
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
          notify("error", "隧道已创建，但列表刷新失败", errorMessage(refreshError));
        }
      }
      const localInput = inputs.find((input) => input.sourceType === "LOCAL");
      if (localInput) lastLocalURL.value = localInput.localUrl;
      notify(
        "success",
        inputs.length > 1 ? `已创建 ${inputs.length} 条端口隧道` : "隧道已保存",
        inputs.length > 1
          ? `${localInput?.localUrl ?? ""} 等 ${inputs.length} 个入口`
          : inputs[0]?.sourceType === "STATIC"
            ? "静态站点已挂载到所选服务商路由"
            : inputs[0]?.localUrl,
      );
    } catch (error) {
      if (!demoMode.value && created > 0 && created < inputs.length) {
        await reloadSnapshot(false).catch(() => undefined);
      }
      notify(
        "error",
        inputs.length > 1 ? "批量创建隧道失败" : "保存隧道失败",
        created > 0 ? `已创建 ${created} 条，剩余配置未保存：${errorMessage(error)}` : errorMessage(error),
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
      notify("success", "隧道配置已更新");
    } catch (error) {
      notify("error", "更新隧道失败", errorMessage(error));
      throw error;
    } finally {
      markBusy(id, false);
    }
  }

  async function deleteTunnel(id: string) {
    markBusy(id, true);
    try {
      if (demoMode.value) {
        tunnels.value = tunnels.value.filter((tunnel) => tunnel.id !== id);
      } else {
        await backend.deleteTunnel(id);
        await refresh(false);
      }
      notify("info", "隧道已删除");
    } catch (error) {
      notify("error", "删除失败", errorMessage(error));
      throw error;
    } finally {
      markBusy(id, false);
    }
  }

  async function startTunnel(id: string, replaceActive = false) {
    markBusy(id, true);
    try {
      if (demoMode.value) {
        simulateStart(id);
      } else {
        await backend.startTunnel(id, replaceActive);
        await refresh(false);
      }
    } catch (error) {
      notify("error", replaceActive ? "更新链接失败" : "启动失败", errorMessage(error));
    } finally {
      markBusy(id, false);
    }
  }

  async function stopTunnel(id: string) {
    markBusy(id, true);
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
      notify("info", "隧道已停止");
    } catch (error) {
      notify("error", "停止失败", errorMessage(error));
    } finally {
      markBusy(id, false);
    }
  }

  async function refreshTunnel(id: string) {
    markBusy(id, true);
    try {
      if (demoMode.value) {
        simulateStart(id);
      } else {
        await backend.refreshTunnelLink(id);
        await refresh(false);
      }
      notify("success", "已生成新链接", "旧链接随之失效");
    } catch (error) {
      notify("error", "更新链接失败", errorMessage(error));
    } finally {
      markBusy(id, false);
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
      notify("success", "服务商已更换");
    } catch (error) {
      notify("error", "更换服务商失败", errorMessage(error));
    } finally {
      markBusy(id, false);
    }
  }

  async function setTunnelEnabled(id: string, enabled: boolean) {
    const tunnel = tunnels.value.find((item) => item.id === id);
    if (!tunnel) return;
    markBusy(id, true);
    try {
      if (demoMode.value) {
        if (!enabled) {
          const endedAt = new Date().toISOString();
          tunnel.providerRuns = tunnel.providerRuns?.map((run) => ({
            ...run,
            state: "STOPPED",
            endedAt,
          }));
          tunnel.currentRun = undefined;
        }
        tunnel.isEnabled = enabled;
        tunnel.version += 1;
        tunnel.updatedAt = new Date().toISOString();
      } else {
        if (!enabled && activeTunnelRuns(tunnel).length) {
          await backend.stopTunnel(id);
        }
        await backend.setTunnelEnabled(id, enabled);
        await refresh(false);
      }
      notify(
        "success",
        enabled ? "隧道已启用" : "隧道已停用",
        enabled ? "现在可以重新启动这条隧道。" : "运行已停止，自动启动已禁止。",
      );
    } catch (error) {
      notify("error", enabled ? "启用隧道失败" : "停用隧道失败", errorMessage(error));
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
      notify("success", "健康检查完成", result ? `得分 ${result.score} · ${result.latencyMs}ms` : undefined);
      return result;
    } catch (error) {
      notify("error", "健康检查失败", errorMessage(error));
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
      notify("error", "读取日志失败", errorMessage(error));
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
      notify("success", "核心检查完成");
    } catch (error) {
      notify("error", "核心检查失败", errorMessage(error));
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
      notify("success", "核心更新已开始");
    } catch (error) {
      notify("error", "核心更新失败", errorMessage(error));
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
      notify("success", "核心回滚已开始");
    } catch (error) {
      notify("error", "核心回滚失败", errorMessage(error));
    } finally {
      markBusy(`provider:${id}`, false);
    }
  }

  async function updateProvider(id: string, input: Record<string, unknown>) {
    markBusy(`provider:${id}`, true);
    try {
      if (demoMode.value) {
        const provider = providers.value.find((item) => item.id === id);
        if (provider) Object.assign(provider, input);
      } else {
        await backend.updateProvider(id, input);
        await refresh(false);
      }
      notify("success", "服务商配置已保存");
    } catch (error) {
      notify("error", "保存服务商配置失败", errorMessage(error));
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
        api.value.enabled ? "本机接口已启用" : "本机接口已关闭",
        api.value.enabled
          ? `REST 与 MCP 同步监听 ${api.value.listen}`
          : "REST 与 MCP 已停止监听",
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
      notify("error", "更新本机接口设置失败", errorMessage(error));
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
          throw new Error("完全权限需要确认风险");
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
        enabled ? "MCP 已启用" : "MCP 设置已保存",
        `权限：${permission === "BASIC" ? "基础" : permission === "ADVANCED" ? "进阶" : "完全"}`,
      );
    } catch (error) {
      if (!demoMode.value) {
        mcp.value = await backend.getMCPSettings().catch(() => mcp.value);
      }
      notify("error", "更新 MCP 设置失败", errorMessage(error));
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
        webhookSettings.value.enabled ? "Webhook 投递已启用" : "Webhook 投递已暂停",
        `超时 ${webhookSettings.value.timeoutSeconds}s · 最多 ${webhookSettings.value.maxAttempts} 次`,
      );
      return webhookSettings.value;
    } catch (error) {
      notify("error", "保存 Webhook 设置失败", errorMessage(error));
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
      notify("success", "Webhook 已创建", "签名密钥只显示一次");
      return created;
    } catch (error) {
      notify("error", "创建 Webhook 失败", errorMessage(error));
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
        if (!current) throw new Error("Webhook 不存在");
        if (current.version !== input.version) throw new Error("Webhook 已被其他操作更新");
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
      notify("success", "Webhook 已保存", input.signingSecret ? "签名密钥已轮换" : undefined);
      return updated;
    } catch (error) {
      notify("error", "保存 Webhook 失败", errorMessage(error));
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
      notify("info", "Webhook 已删除");
    } catch (error) {
      notify("error", "删除 Webhook 失败", errorMessage(error));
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
      notify("success", "测试事件已排队", "可稍后在投递记录中查看结果");
      webhookRevision.value += 1;
      return delivery;
    } catch (error) {
      notify("error", "发送测试事件失败", errorMessage(error));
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
      notify("success", "投递已重新排队");
      webhookRevision.value += 1;
      return delivery;
    } catch (error) {
      notify("error", "重放投递失败", errorMessage(error));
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
      notify("success", "数据备份完成", backup.path);
      return backup;
    } catch (error) {
      notify("error", "数据备份失败", errorMessage(error));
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
            `数据已恢复，但界面刷新失败：${errorMessage(error)}`,
          ];
        }
      }

      const restoredAt = new Date(info.restoredAt).toLocaleString("zh-CN", {
        hour12: false,
      });
      notify("success", "数据恢复完成", `${restoredAt} · 安全快照 ${info.safetyBackup.path}`);
      if (info.warnings?.length) {
        notify("info", "恢复提示", info.warnings.join("；"));
      }
      return info;
    } catch (error) {
      notify("error", "恢复数据失败", errorMessage(error));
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
      notify("success", "Token 已轮换", "旧 Token 已立即失效");
    } catch (error) {
      notify("error", "轮换 Token 失败", errorMessage(error));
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
      notify("success", "MCP Token 已轮换", "旧 MCP Token 已立即失效，REST Token 不受影响");
    } catch (error) {
      notify("error", "轮换 MCP Token 失败", errorMessage(error));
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

  async function copyText(value: string, label = "已复制") {
    try {
      await navigator.clipboard.writeText(value);
      notify("success", label);
    } catch {
      notify("error", "无法访问剪贴板", "请手动选择文本复制");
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

  function simulateStart(id: string) {
    const tunnel = tunnels.value.find((item) => item.id === id);
    if (!tunnel) return;
    const suffix = Math.random().toString(36).slice(2, 8);
    const runs = configuredProviderIDs(tunnel).map((providerId, index): TunnelRun => {
      const publicURL =
        providerId === "cloudflare"
          ? `https://${suffix}-cf.trycloudflare.com`
          : providerId === "serveo"
            ? `https://${suffix}.serveo.net`
            : providerId === "localhost.run"
              ? `https://${suffix}.localhost.run`
              : `https://${suffix}-lt.loca.lt`;
      return {
        id: crypto.randomUUID(),
        profileId: id,
        providerId,
        publicUrl: publicURL,
        state: "ONLINE",
        healthScore: 90 + ((index * 3) % 9),
        healthState: "HEALTHY",
        latencyMs: 160 + index * 70 + Math.round(Math.random() * 120),
        localReachable: true,
        publicReachable: true,
        lastHealthAt: new Date().toISOString(),
        startedAt: new Date().toISOString(),
      };
    });
    tunnel.providerIds = configuredProviderIDs(tunnel);
    tunnel.providerId = tunnel.providerIds[0];
    tunnel.providerRuns = runs;
    tunnel.currentRun = runs[0];
    tunnel.isEnabled = true;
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
    changeProvider,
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

function errorMessage(error: unknown): string {
  if (error instanceof Error) return error.message;
  return String(error);
}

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
