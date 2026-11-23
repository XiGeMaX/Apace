import { Events } from "@wailsio/runtime";
import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { backend } from "../lib/backend";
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
import { latestToasts } from "../lib/toast";
import type {
  APISettings,
  AppSnapshot,
  CreateTunnelInput,
  HealthSnapshot,
  LogEntry,
  Provider,
  StaticSite,
  ToastMessage,
  TunnelProfile,
  TunnelRun,
  UpdateTunnelInput,
  ViewID,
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
  const version = ref("0.1.0-dev");
  const providers = ref<Provider[]>([]);
  const tunnels = ref<TunnelProfile[]>([]);
  const api = ref<APISettings>(demoApi);
  const lastLocalURL = ref("http://127.0.0.1:8080");
  const logs = ref<Record<string, LogEntry[]>>({});
  const loading = ref(true);
  const demoMode = ref(!backend.available);
  const busy = ref<Record<string, boolean>>({});
  const toasts = ref<ToastMessage[]>([]);
  const apiToken = ref("");
  const staticUploadProgress = ref(0);
  const demoStaticSites = new Map<string, StaticSite>();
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
    providers.value = snapshot.providers;
    tunnels.value = snapshot.tunnels;
    api.value = snapshot.api;
    if (!selectedTunnelId.value && snapshot.tunnels[0]) {
      selectedTunnelId.value = snapshot.tunnels[0].id;
    }
  }

  function useDemoData() {
    demoMode.value = true;
    applySnapshot({
      version: "0.1.0-demo",
      providers: structuredClone(demoProviders),
      tunnels: structuredClone(demoTunnels),
      api: structuredClone(demoApi),
    });
    logs.value = { ...logs.value, "tunnel-portal": structuredClone(demoLogs.slice(0, 3)), "tunnel-api": structuredClone(demoLogs.slice(3)) };
  }

  async function init() {
    loading.value = true;
    try {
      if (backend.available) {
        applySnapshot(await backend.snapshot());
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
    for (const name of ["tunnel:state", "tunnel:url", "tunnel:health", "provider:core-state"]) {
      Events.On(name, refreshSoon);
    }
    Events.On("tunnel:log", () => {
      const tunnel = selectedTunnel.value;
      if (tunnel) void loadLogs(tunnel.id);
    });
  }

  async function refresh(showLoading = true) {
    if (demoMode.value) return;
    if (showLoading) loading.value = true;
    try {
      applySnapshot(await backend.snapshot());
      lastLocalURL.value = await backend.lastLocalURL();
    } catch (error) {
      notify("error", "刷新失败", errorMessage(error));
    } finally {
      loading.value = false;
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

  async function updateAPI(enabled: boolean, listen: string) {
    markBusy("api", true);
    try {
      if (demoMode.value) {
        api.value = { ...api.value, enabled, listen, state: enabled ? "RUNNING" : "DISABLED", lastError: "" };
      } else {
        api.value = await backend.updateAPISettings(enabled, listen);
      }
      notify("success", enabled ? "REST API 已启用" : "REST API 已停用", `http://${listen}/api/v1`);
    } catch (error) {
      notify("error", "更新 API 设置失败", errorMessage(error));
      throw error;
    } finally {
      markBusy("api", false);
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
    lastLocalURL,
    logs,
    loading,
    demoMode,
    busy,
    toasts,
    apiToken,
    staticUploadProgress,
    selectedTunnelId,
    selectedTunnel,
    activeCount,
    routeOnlineCount,
    attentionCount,
    providerById,
    init,
    refresh,
    uploadStaticSite,
    deleteStaticSite,
    createTunnel,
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
    updateAPI,
    rotateToken,
    revealToken,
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
