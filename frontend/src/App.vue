<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useAppStore } from "./stores/app";
import { useBodyScrollLock } from "./lib/scroll-lock";
import { localizedErrorMessage } from "./lib/errors";
import { providerNames } from "./lib/format";
import type { PendingStaticFile } from "./lib/static-files";
import type {
  CreateTunnelInput,
  StaticSite,
  TunnelProfile,
  TunnelRun,
  ViewID,
} from "./types";
import AppSidebar from "./components/AppSidebar.vue";
import LogsView from "./components/LogsView.vue";
import ProvidersView from "./components/ProvidersView.vue";
import QrDialog from "./components/QrDialog.vue";
import SettingsView from "./components/SettingsView.vue";
import ToastStack from "./components/ToastStack.vue";
import TunnelDrawer from "./components/TunnelDrawer.vue";
import TunnelList from "./components/TunnelList.vue";
import WorkspaceStage from "./components/WorkspaceStage.vue";
import UiConfirmDialog from "./ui/UiConfirmDialog.vue";

const { t } = useI18n();
const store = useAppStore();
const drawerOpen = ref(false);
const editingTunnel = ref<TunnelProfile>();
const qrTunnel = ref<TunnelProfile>();
const qrRun = ref<TunnelRun>();
const pendingStaticSiteId = ref("");
const pendingDeleteTunnel = ref<TunnelProfile>();
const deletingTunnel = ref(false);
let drawerSession = 0;

const drawerSaving = computed(() =>
  editingTunnel.value ? Boolean(store.busy[editingTunnel.value.id]) : Boolean(store.busy.create),
);
const qrURL = computed(() => qrRun.value?.publicUrl ?? "");
const qrTitle = computed(() =>
  qrTunnel.value && qrRun.value
    ? `${qrTunnel.value.name} · ${providerNames[qrRun.value.providerId]}`
    : t("tunnels.fallbackName"),
);
const overlayOpen = computed(
  () =>
    drawerOpen.value ||
    Boolean(qrTunnel.value) ||
    Boolean(pendingDeleteTunnel.value),
);
useBodyScrollLock(() => overlayOpen.value);

onMounted(() => {
  void store.init();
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
  discardPendingStaticSite();
  drawerSession += 1;
  editingTunnel.value = undefined;
  drawerOpen.value = true;
}

function openEdit(tunnel: TunnelProfile) {
  discardPendingStaticSite();
  drawerSession += 1;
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
  qrTunnel.value = tunnel;
  qrRun.value = run;
}

function showLogs(tunnel: TunnelProfile) {
  void store.loadLogs(tunnel.id);
  store.activeView = "logs";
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
  <div class="app-shell" :inert="overlayOpen">
    <AppSidebar
      :active="store.activeView"
      :version="store.version"
      :demo-mode="store.demoMode"
      :tunnel-count="store.activeCount"
      :attention-count="store.attentionCount"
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

      <template v-else>
        <TunnelList
          v-if="store.activeView === 'tunnels'"
          :tunnels="store.tunnels"
          :providers="store.providers"
          :busy="store.busy"
          :active-count="store.activeCount"
          :route-online-count="store.routeOnlineCount"
          :attention-count="store.attentionCount"
          :create-tunnels="store.createTunnels"
          @create="openCreate"
          @edit="openEdit"
          @qr="showQR"
          @logs="showLogs"
          @copy="(url) => store.copyText(url, $t('toasts.publicLinkCopied'))"
          @open="(url) => store.openExternal(url)"
          @toggle-enabled="(id, enabled) => store.setTunnelEnabled(id, enabled)"
          @refresh="(id) => store.refreshTunnel(id)"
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
          :token="store.apiToken"
          :mcp-token="store.mcpToken"
          :demo-mode="store.demoMode"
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
        />
      </template>
    </WorkspaceStage>
  </div>

  <TunnelDrawer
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
    @save="saveTunnel"
    @delete="deleteTunnel"
    @copy="(value, label) => store.copyText(value, label)"
  />

  <QrDialog
    :open="Boolean(qrTunnel)"
    :title="qrTitle"
    :url="qrURL"
    @close="qrTunnel = undefined; qrRun = undefined"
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
