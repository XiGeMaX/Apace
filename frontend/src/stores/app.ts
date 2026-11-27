import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { formatDateTime, t } from "../i18n";
import { backend, onBackendEvent } from "../lib/backend";
import { localizedErrorMessage } from "../lib/errors";
import {
  activeTunnelRuns,
  configuredProviderIDs,
  healthRouteKey,
  latestRunMap,
  providerNames,
} from "../lib/format";
import {
  fileToBase64,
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

const pendingHealthTimeoutMs = 18_000;

const defaultWebhookSettings: WebhookSettings = {
  enabled: true,
  timeoutSeconds: 10,
  maxAttempts: 8,
  retryBaseSeconds: 300,
  failureThreshold: 8,
  maxConcurrency: 4,
  userAgent: "Apace-Webhooks/1",
};

export const useAppStore = defineStore("app", () => {
  const activeView = ref<ViewID>("tunnels");
  const version = ref("");
  const providers = ref<Provider[]>([]);
  const tunnels = ref<TunnelProfile[]>([]);
  const api = ref<APISettings>({
    enabled: false,
    listen: "",
    tokenMasked: "",
    state: "DISABLED",
  });
  const mcp = ref<MCPSettings>({
    enabled: false,
    permission: "BASIC",
    tokenMasked: "",
    state: "DISABLED",
  });
  const webhookSettings = ref<WebhookSettings>({ ...defaultWebhookSettings });
  const webhookEvents = ref<WebhookEventTypeEntry[]>([]);
  const variables = ref<VariableCatalogEntry[]>([]);
  const webhookRevision = ref(0);
  const lastLocalURL = ref("");
  const staticSites = ref<StaticSite[]>([]);
  const staticSitesHasMore = ref(false);
  const staticSitesLoaded = ref(false);
  const staticSitesError = ref("");
  const logs = ref<Record<string, LogEntry[]>>({});
  const loading = ref(true);
  const backendUnavailable = ref(false);
  const backendError = ref("");
  const busy = ref<Record<string, boolean>>({});
  const healthPending = ref<Record<string, number>>({});
  const toasts = ref<ToastMessage[]>([]);
  const apiToken = ref("");
  const mcpToken = ref("");
  const staticUploadProgress = ref(0);
  const selectedTunnelId = ref("");
  let toastID = 0;
  let subscribed = false;
  let eventRefreshTimer: number | undefined;
  const pendingHealthTimers = new Map<string, number>();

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

  async function init() {
    loading.value = true;
    backendUnavailable.value = false;
    backendError.value = "";
    try {
      if (await backend.initialize()) {
        applySnapshot(await backend.snapshot());
        variables.value = await backend.listVariables();
        lastLocalURL.value = await backend.lastLocalURL();
        subscribeToBackend();
      } else {
        backendUnavailable.value = true;
        backendError.value = t("errors.network");
      }
    } catch (error) {
      backendUnavailable.value = true;
      backendError.value = localizedErrorMessage(error);
      notify(
        "error",
        t("toasts.backendUnavailable"),
        backendError.value,
      );
    } finally {
      loading.value = false;
    }
  }

  function subscribeToBackend() {
    if (subscribed) return;
    subscribed = true;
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
    if (showLoading) loading.value = true;
    try {
      applySnapshot(await backend.snapshot());
      lastLocalURL.value = await backend.lastLocalURL();
      backendUnavailable.value = false;
      backendError.value = "";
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

  async function uploadStaticSite(files: PendingStaticFile[]): Promise<StaticSite> {
    markBusy("static-upload", true);
    staticUploadProgress.value = 0;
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
      if (staticSitesLoaded.value) {
        staticSites.value = [
          site,
          ...staticSites.value.filter((existing) => existing.id !== site.id),
        ];
      }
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
    await backend.deleteStaticSite(id);
    staticSites.value = staticSites.value.filter((site) => site.id !== id);
  }

  async function loadStaticSites(reset = true) {
    if (busy.value["static-sites"]) return;
    markBusy("static-sites", true);
    staticSitesError.value = "";
    try {
      const page = await backend.listStaticSites(
        100,
        reset ? 0 : staticSites.value.length,
      );
      const existingIDs = new Set(
        reset ? [] : staticSites.value.map((site) => site.id),
      );
      const sites = page.sites.filter((site) => !existingIDs.has(site.id));
      staticSites.value = reset ? sites : [...staticSites.value, ...sites];
      staticSitesHasMore.value = page.hasMore;
      staticSitesLoaded.value = true;
    } catch (error) {
      staticSitesError.value = localizedErrorMessage(error);
      notify(
        "error",
        t("toasts.staticSitesLoadFailed"),
        staticSitesError.value,
      );
    } finally {
      markBusy("static-sites", false);
    }
  }

  async function deleteSavedStaticSite(id: string) {
    const busyKey = `static-site-delete:${id}`;
    markBusy(busyKey, true);
    try {
      await deleteStaticSite(id);
      notify("info", t("toasts.staticSiteDeleted"));
    } catch (error) {
      notify(
        "error",
        t("toasts.staticSiteDeleteFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      markBusy(busyKey, false);
    }
  }

  async function createTunnel(input: CreateTunnelInput) {
    markBusy("create", true);
    try {
      await backend.createTunnel(input);
      await refresh(false);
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
      if (created > 0 && created < inputs.length) {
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
      await backend.updateTunnel(id, { ...input, version: tunnel.version });
      await refresh(false);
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
      await backend.deleteTunnel(id);
      await refresh(false);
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
      await backend.startTunnel(id, replaceActive);
      await refresh(false);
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
      await backend.stopTunnel(id);
      await refresh(false);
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
    const busyKey = `refresh:${id}`;
    markBusy(busyKey, true);
    try {
      await backend.refreshTunnelLink(id);
      await refresh(false);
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
      markBusy(busyKey, false);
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
      await backend.refreshTunnelProviderLink(id, providerId);
      await refresh(false);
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
      await backend.changeTunnelProvider(id, providerId);
      await refresh(false);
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
    const busyKey = `toggle:${id}`;
    markBusy(busyKey, true);
    try {
      if (enabled) {
        await backend.setTunnelEnabled(id, true);
        await backend.startTunnel(id);
      } else {
        await backend.stopTunnel(id);
        await backend.setTunnelEnabled(id, false);
      }
      await refresh(false);
      succeeded = true;
      notify(
        "success",
        enabled ? t("toasts.tunnelEnabled") : t("toasts.tunnelDisabled"),
        enabled
          ? t("toasts.tunnelEnabledDetail")
          : t("toasts.tunnelDisabledDetail"),
      );
    } catch (error) {
      await refresh(false);
      notify(
        "error",
        enabled ? t("toasts.enableFailed") : t("toasts.disableFailed"),
        localizedErrorMessage(error),
      );
      throw error;
    } finally {
      if (enabled && !succeeded) clearHealthPending(keys);
      markBusy(busyKey, false);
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
      await backend.removeTunnelProvider(id, providerId);
      await refresh(false);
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
      const result = await backend.checkTunnelHealth(id, runId);
      await refresh(false);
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
    try {
      logs.value[id] = await backend.listLogs(id);
    } catch (error) {
      notify("error", t("toasts.logsFailed"), localizedErrorMessage(error));
    }
  }

  async function checkProvider(id: string) {
    markBusy(`provider:${id}`, true);
    try {
      await backend.checkProvider(id);
      await refresh(false);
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
      await backend.installProviderCore(id);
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
      await backend.rollbackProviderCore(id);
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
      await backend.updateProvider(id, input);
      await refresh(false);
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
      const settings: LocalInterfaceSettings =
        await backend.updateLocalInterfaceSettings(listen);
      api.value = settings.api;
      mcp.value = settings.mcp;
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
      const [apiSettings, mcpSettings] = await Promise.all([
        backend.getAPISettings().catch(() => api.value),
        backend.getMCPSettings().catch(() => mcp.value),
      ]);
      api.value = apiSettings;
      mcp.value = mcpSettings;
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
      mcp.value = await backend.updateMCPSettings(
        enabled,
        permission,
        acknowledgeRisk,
      );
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
      mcp.value = await backend.getMCPSettings().catch(() => mcp.value);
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
      webhookSettings.value = await backend.updateWebhookSettings(input);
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
    return backend.listWebhooks(tunnelId);
  }

  async function createWebhook(
    tunnelId: string,
    input: CreateWebhookInput,
  ): Promise<Webhook> {
    markBusy(`webhooks:${tunnelId}`, true);
    try {
      const created = await backend.createWebhook(tunnelId, input);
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
      const updated = await backend.updateWebhook(tunnelId, webhookId, input);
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
      await backend.deleteWebhook(tunnelId, webhookId);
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
      const delivery = await backend.sendWebhookTest(tunnelId, webhookId, eventType);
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
    return backend.listWebhookDeliveries(tunnelId, webhookId, 20);
  }

  async function replayWebhookDelivery(
    tunnelId: string,
    webhookId: string,
    deliveryId: string,
  ): Promise<WebhookDelivery> {
    try {
      const delivery = await backend.replayWebhookDelivery(tunnelId, webhookId, deliveryId);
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
    return backend.previewVariable(input);
  }

  async function backupData(): Promise<BackupInfo | undefined> {
    markBusy("backup", true);
    try {
      const backup = await backend.backupData();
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
      const info = await backend.restoreData(await fileToBase64(file));

      try {
        applySnapshot(await backend.snapshot());
        variables.value = await backend.listVariables();
        lastLocalURL.value = await backend.lastLocalURL();
        apiToken.value = "";
        mcpToken.value = "";
        staticSites.value = [];
        staticSitesHasMore.value = false;
        staticSitesLoaded.value = false;
        staticSitesError.value = "";
        await loadStaticSites();
        logs.value = {};
      } catch (error) {
        info.warnings = [
          ...(info.warnings ?? []),
          localizedErrorMessage(error, "toasts.refreshFailed"),
        ];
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
      api.value = await backend.rotateAPIToken();
      apiToken.value = await backend.revealAPIToken();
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
    apiToken.value = await backend.revealAPIToken();
    return apiToken.value;
  }

  async function rotateMCPToken() {
    markBusy("mcp-token", true);
    try {
      mcp.value = await backend.rotateMCPToken();
      mcpToken.value = await backend.revealMCPToken();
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
    mcpToken.value = await backend.revealMCPToken();
    return mcpToken.value;
  }

  async function openExternal(url: string) {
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

  return {
    activeView,
    version,
    providers,
    tunnels,
    api,
    mcp,
    lastLocalURL,
    staticSites,
    staticSitesHasMore,
    staticSitesError,
    logs,
    loading,
    backendUnavailable,
    backendError,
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
    loadStaticSites,
    deleteSavedStaticSite,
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
