<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  onBeforeUnmount,
  onMounted,
  ref,
  useTemplateRef,
  watch,
} from "vue";
import { useI18n } from "vue-i18n";
import { useAppStore } from "./stores/app";
import { useBodyScrollLock } from "./lib/scroll-lock";
import { localizedErrorMessage } from "./lib/errors";
import { restoreFocus as restoreElementFocus } from "./lib/focus";
import { installGlobalMotion } from "./lib/motion";
import { providerNames } from "./lib/format";
import type { PendingStaticFile } from "./lib/static-files";
import type {
  CreateTunnelInput,
  StaticSite,
  TunnelProfile,
  TunnelRun,
  ViewID,
} from "./types";
import AppHeader from "./components/AppHeader.vue";
import ToastStack from "./components/ToastStack.vue";
import TunnelList from "./components/TunnelList.vue";
import WorkspaceStage from "./components/WorkspaceStage.vue";
import UiButton from "./ui/UiButton.vue";
import UiConfirmDialog from "./ui/UiConfirmDialog.vue";
import UiLoadingView from "./ui/UiLoadingView.vue";

const ProvidersView = defineAsyncComponent({
  loader: () => import("./components/ProvidersView.vue"),
  loadingComponent: UiLoadingView,
  delay: 0,
});
const LogsView = defineAsyncComponent({
  loader: () => import("./components/LogsView.vue"),
  loadingComponent: UiLoadingView,
  delay: 0,
});
const SettingsView = defineAsyncComponent({
  loader: () => import("./components/SettingsView.vue"),
  loadingComponent: UiLoadingView,
  delay: 0,
});
const TunnelDrawer = defineAsyncComponent({
  loader: () => import("./components/TunnelDrawer.vue"),
  loadingComponent: UiLoadingView,
  delay: 0,
});
const QrDialog = defineAsyncComponent({
  loader: () => import("./components/QrDialog.vue"),
  loadingComponent: UiLoadingView,
  delay: 0,
});

const { t } = useI18n();
const store = useAppStore();
const appShell = useTemplateRef<HTMLElement>("app-shell");
const drawerOpen = ref(false);
const editingTunnel = ref<TunnelProfile>();
const qrMounted = ref(false);
const qrOpen = ref(false);
const qrTunnel = ref<TunnelProfile>();
const qrRun = ref<TunnelRun>();
const pendingStaticSiteId = ref("");
const pendingDeleteTunnel = ref<TunnelProfile>();
const deletingTunnel = ref(false);
const drawerMounted = ref(false);
let drawerSession = 0;
let drawerReturnFocus: HTMLElement | null = null;
let qrReturnFocus: HTMLElement | null = null;
let disposeGlobalMotion: (() => void) | undefined;

const drawerSaving = computed(() =>
  editingTunnel.value ? Boolean(store.busy[editingTunnel.value.id]) : Boolean(store.busy.create),
);
const qrURL = computed(() => qrRun.value?.publicUrl ?? "");
const qrTitle = computed(() =>
  qrTunnel.value && qrRun.value
    ? `${qrTunnel.value.name} · ${providerNames[qrRun.value.providerId]}`
    : t("tunnels.fallbackName"),
);
const staticSiteUsage = computed(() => {
  const usage: Record<string, string[]> = {};
  for (const tunnel of store.tunnels) {
    const siteID = tunnel.staticSiteId;
    if (!siteID) continue;
    (usage[siteID] ??= []).push(tunnel.name);
  }
  return usage;
});
const overlayOpen = computed(
  () =>
    drawerOpen.value ||
    qrOpen.value ||
    Boolean(pendingDeleteTunnel.value),
);
useBodyScrollLock(() => overlayOpen.value);

onMounted(() => {
  if (appShell.value) {
    disposeGlobalMotion = installGlobalMotion(appShell.value);
  }
  void store.init();
});

onBeforeUnmount(() => {
  disposeGlobalMotion?.();
});

watch(
  () => store.activeView,
  (view) => {
    if (view === "logs" && store.selectedTunnelId) {
      void store.loadLogs(store.selectedTunnelId);
    }
  },
);

function navigate(view: ViewID) {
  store.activeView = view;
}

function openCreate() {
  drawerReturnFocus = currentFocusTarget();
  discardPendingStaticSite();
  drawerSession += 1;
  drawerMounted.value = true;
  editingTunnel.value = undefined;
  drawerOpen.value = true;
}

function openEdit(tunnel: TunnelProfile) {
  drawerReturnFocus = currentFocusTarget();
  discardPendingStaticSite();
  drawerSession += 1;
  drawerMounted.value = true;
  editingTunnel.value = tunnel;
  drawerOpen.value = true;
}

async function saveTunnel(inputs: CreateTunnelInput[]) {
  const primary = inputs[0];
  if (!primary) return;
  try {
    if (editingTunnel.value) {
      await store.updateTunnel(editingTunnel.value.id, primary);
    } else {
      await store.createTunnels(inputs);
    }
    if (
      pendingStaticSiteId.value === primary.staticSiteId &&
      primary.sourceType === "STATIC"
    ) {
      pendingStaticSiteId.value = "";
    } else {
      discardPendingStaticSite();
    }
    drawerOpen.value = false;
    editingTunnel.value = undefined;
  } catch {
    // The store keeps the drawer context and reports the actionable backend error.
  }
}

function deleteTunnel(id: string) {
  const tunnel = store.tunnels.find((item) => item.id === id);
  if (!tunnel) return;
  pendingDeleteTunnel.value = tunnel;
}

function cancelDeleteTunnel() {
  if (deletingTunnel.value) return;
  pendingDeleteTunnel.value = undefined;
}

async function confirmDeleteTunnel() {
  const tunnel = pendingDeleteTunnel.value;
  if (!tunnel || deletingTunnel.value) return;
  deletingTunnel.value = true;
  try {
    await store.deleteTunnel(tunnel.id);
    discardPendingStaticSite();
    drawerOpen.value = false;
    editingTunnel.value = undefined;
    pendingDeleteTunnel.value = undefined;
  } catch {
    // Keep the drawer open so the user can retry or correct the active tunnel.
  } finally {
    deletingTunnel.value = false;
  }
}

async function uploadStaticFiles(files: PendingStaticFile[]): Promise<StaticSite> {
  const session = drawerSession;
  const previousPendingID = pendingStaticSiteId.value;
  const site = await store.uploadStaticSite(files);
  if (session !== drawerSession || !drawerOpen.value) {
    discardStaticSite(site.id);
    throw new Error(t("tunnels.drawer.uploadCanceled"));
  }
  pendingStaticSiteId.value = site.id;
  if (previousPendingID && previousPendingID !== site.id) {
    discardStaticSite(previousPendingID);
  }
  return site;
}

function closeDrawer() {
  drawerSession += 1;
  discardPendingStaticSite();
  pendingDeleteTunnel.value = undefined;
  drawerOpen.value = false;
  editingTunnel.value = undefined;
}

function restoreDrawerFocus() {
  const focusTarget = drawerReturnFocus;
  drawerReturnFocus = null;
  restoreElementFocus(focusTarget);
}

function discardPendingStaticSite() {
  const siteID = pendingStaticSiteId.value;
  pendingStaticSiteId.value = "";
  if (siteID) discardStaticSite(siteID);
}

function discardStaticSite(siteID: string) {
  void store.deleteStaticSite(siteID).catch((error) => {
    store.notify(
      "error",
      t("toasts.unsavedStaticCleanupFailed"),
      localizedErrorMessage(error),
    );
  });
}

function showQR(tunnel: TunnelProfile, run: TunnelRun) {
  if (!run.publicUrl) return;
  qrReturnFocus = currentFocusTarget();
  qrMounted.value = true;
  qrOpen.value = true;
  qrTunnel.value = tunnel;
  qrRun.value = run;
}

function closeQR() {
  qrOpen.value = false;
}

function restoreQrFocus() {
  const focusTarget = qrReturnFocus;
  qrReturnFocus = null;
  restoreElementFocus(focusTarget);
}

function currentFocusTarget(): HTMLElement | null {
  return document.activeElement instanceof HTMLElement
    ? document.activeElement
    : null;
}

async function copyAPIToken() {
  try {
    const value = await store.revealToken();
    await store.copyText(value, t("toasts.apiTokenCopied"));
  } catch (error) {
    store.notify(
      "error",
      t("toasts.tokenReadFailed"),
      localizedErrorMessage(error),
    );
  }
}

async function copyMCPToken() {
  try {
    const value = await store.revealMCPToken();
    await store.copyText(value, t("toasts.mcpTokenCopied"));
  } catch (error) {
    store.notify(
      "error",
      t("toasts.mcpTokenReadFailed"),
      localizedErrorMessage(error),
    );
  }
}
</script>

<template>
  <a class="skip-link" href="#main-content">{{ $t("app.skipToContent") }}</a>
  <div ref="app-shell" class="app-shell" :inert="overlayOpen">
    <AppHeader
      :active="store.activeView"
      @navigate="navigate"
    />

    <WorkspaceStage :view-id="store.activeView" labelled-by="active-view-title">
      <div
        v-if="store.loading"
        class="loading-ledger"
        aria-live="polite"
        :aria-label="$t('app.loadingTunnels')"
      >
        <div class="loading-ledger__header"></div>
        <div v-for="index in 3" :key="index" class="loading-ledger__row">
          <span></span>
          <span></span>
          <span></span>
        </div>
      </div>

      <div
        v-else-if="store.backendUnavailable"
        class="empty-state backend-unavailable"
        role="alert"
      >
        <h2>{{ $t("app.backendUnavailableTitle") }}</h2>
        <p>{{ $t("app.backendUnavailableBody") }}</p>
        <UiButton variant="primary" @click="store.init">
          {{ $t("app.retryConnection") }}
        </UiButton>
      </div>

      <template v-else>
        <TunnelList
          v-if="store.activeView === 'tunnels'"
          :tunnels="store.tunnels"
          :providers="store.providers"
          :busy="store.busy"
          :health-pending="store.healthPending"
          :active-count="store.activeCount"
          :route-online-count="store.routeOnlineCount"
          :attention-count="store.attentionCount"
          :create-tunnels="store.createTunnels"
          @create="openCreate"
          @edit="openEdit"
          @qr="showQR"
          @copy="(url) => store.copyText(url, $t('toasts.publicLinkCopied'))"
          @open="(url) => store.openExternal(url)"
          @toggle-enabled="(id, enabled) => store.setTunnelEnabled(id, enabled)"
          @refresh="(id) => store.refreshTunnel(id)"
          @refresh-provider="(id, providerId) => store.refreshTunnelProvider(id, providerId)"
          @health="(id, runId) => store.checkHealth(id, runId)"
          @remove="deleteTunnel"
          @remove-provider="(id, providerId) => store.removeTunnelProvider(id, providerId)"
        />

        <ProvidersView
          v-else-if="store.activeView === 'providers'"
          :providers="store.providers"
          :busy="store.busy"
          @check="(id) => store.checkProvider(id)"
          @install="(id) => store.installProviderCore(id)"
          @rollback="(id) => store.rollbackProviderCore(id)"
          @save="(id, input) => store.updateProvider(id, input)"
          @toggle="(id, enabled) => store.updateProvider(id, { isEnabled: enabled })"
        />

        <LogsView
          v-else-if="store.activeView === 'logs'"
          :tunnels="store.tunnels"
          :selected-id="store.selectedTunnelId"
          :logs="store.logs[store.selectedTunnelId] ?? []"
          @select="(id) => store.loadLogs(id)"
          @refresh="(id) => store.loadLogs(id)"
        />

        <SettingsView
          v-else
          :version="store.version"
          :lastLocalURL="store.lastLocalURL"
          :api="store.api"
          :mcp="store.mcp"
          :webhooks="store.webhookSettings"
          :webhook-events="store.webhookEvents"
          :variables="store.variables"
          :static-sites="store.staticSites"
          :static-sites-loading="Boolean(store.busy['static-sites'])"
          :static-sites-has-more="store.staticSitesHasMore"
          :static-sites-error="store.staticSitesError"
          :static-site-usage="staticSiteUsage"
          :delete-static-site="store.deleteSavedStaticSite"
          :token="store.apiToken"
          :mcp-token="store.mcpToken"
          :interface-busy="Boolean(store.busy.interface)"
          :token-busy="Boolean(store.busy.token)"
          :mcp-token-busy="Boolean(store.busy['mcp-token'])"
          :mcp-busy="Boolean(store.busy.mcp)"
          :webhook-busy="Boolean(store.busy.webhooks)"
          :backup-busy="Boolean(store.busy.backup)"
          :restore-busy="Boolean(store.busy.restore)"
          :restore-data="store.restoreData"
          :preview-variable="store.previewVariable"
          @update-interface="store.updateLocalInterface"
          @update-mcp="
            (enabled, permission, acknowledgeRisk) =>
              store.updateMCP(enabled, permission, acknowledgeRisk)
          "
          @update-webhooks="store.updateWebhookSettings"
          @rotate="store.rotateToken"
          @reveal="store.revealToken"
          @rotate-mcp="store.rotateMCPToken"
          @reveal-mcp="store.revealMCPToken"
          @copy-token="copyAPIToken"
          @copy-mcp-token="copyMCPToken"
          @copy="(value, label) => store.copyText(value, label)"
          @open="(url) => store.openExternal(url)"
          @backup="store.backupData"
          @load-static-sites="store.loadStaticSites()"
          @load-more-static-sites="store.loadStaticSites(false)"
        />
      </template>
    </WorkspaceStage>
  </div>

  <TunnelDrawer
    v-if="drawerMounted"
    :open="drawerOpen"
    :tunnel="editingTunnel"
    :providers="store.providers"
    :default-local-url="store.lastLocalURL"
    :saving="drawerSaving"
    :uploading="Boolean(store.busy['static-upload'])"
    :upload-progress="store.staticUploadProgress"
    :upload-files="uploadStaticFiles"
    :webhook-settings="store.webhookSettings"
    :webhook-events="store.webhookEvents"
    :webhook-revision="store.webhookRevision"
    :variables="store.variables"
    :load-webhooks="store.loadWebhooks"
    :create-webhook="store.createWebhook"
    :update-webhook="store.updateWebhook"
    :delete-webhook="store.deleteWebhook"
    :test-webhook="store.testWebhook"
    :load-webhook-deliveries="store.listWebhookDeliveries"
    :replay-webhook-delivery="store.replayWebhookDelivery"
    :preview-variable="store.previewVariable"
    @close="closeDrawer"
    @closed="restoreDrawerFocus"
    @save="saveTunnel"
    @delete="deleteTunnel"
    @copy="(value, label) => store.copyText(value, label)"
  />

  <QrDialog
    v-if="qrMounted"
    :open="qrOpen"
    :title="qrTitle"
    :url="qrURL"
    @close="closeQR"
    @closed="restoreQrFocus"
    @copy="(url) => store.copyText(url, $t('toasts.publicLinkCopied'))"
  />

  <UiConfirmDialog
    :open="Boolean(pendingDeleteTunnel)"
    :title="$t('tunnels.deleteTitle', { name: pendingDeleteTunnel?.name ?? '' })"
    :description="$t('tunnels.deleteDescription')"
    :confirm-label="$t('tunnels.deleteConfirm')"
    :busy="deletingTunnel"
    @cancel="cancelDeleteTunnel"
    @confirm="confirmDeleteTunnel"
  />

  <ToastStack :messages="store.toasts" @dismiss="store.dismissToast" />
</template>
