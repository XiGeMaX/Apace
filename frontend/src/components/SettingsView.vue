<script setup lang="ts">
import {
  Braces,
  ChevronRight,
  Copy,
  Database,
  ExternalLink,
  Eye,
  EyeOff,
  FileText,
  HardDrive,
  Info,
  KeyRound,
  Languages,
  LockKeyhole,
  MonitorSmartphone,
  RadioTower,
  RefreshCw,
  RotateCcw,
  Shield,
  ShieldAlert,
  TimerReset,
  Trash2,
  Webhook,
  X,
} from "lucide-vue-next";
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { setLocale, type SupportedLocale } from "../i18n";
import { localizedErrorMessage } from "../lib/errors";
import { useBodyScrollLock } from "../lib/scroll-lock";
import { relativeTime } from "../lib/format";
import { restoreFocus as restoreElementFocus, trapFocus } from "../lib/focus";
import { enterSurface, leaveSurface } from "../lib/motion";
import {
  RESTORE_ACCEPT,
  validateRestoreFileName,
  validateRestoreFileSize,
} from "../lib/restore-file";
import { formatFileSize } from "../lib/static-files";
import {
  apiBaseURL,
  joinListenAddress,
  listenAddressIssue,
  mcpEndpoint,
  mcpPermissionCopy,
  needsFullPermissionRisk,
  splitListenAddress,
} from "../lib/settings";
import type {
  APISettings,
  MCPSettings,
  MCPPermission,
  RestoreInfo,
  StaticSite,
  VariableCatalogEntry,
  VariablePreviewInput,
  VariablePreviewResult,
  WebhookEventTypeEntry,
  WebhookSettings,
} from "../types";
import StatusMark from "./StatusMark.vue";
import VariableInspector from "./VariableInspector.vue";
import UiButton from "../ui/UiButton.vue";
import UiConfirmDialog from "../ui/UiConfirmDialog.vue";
import UiField from "../ui/UiField.vue";
import UiIconButton from "../ui/UiIconButton.vue";
import UiInput from "../ui/UiInput.vue";
import UiSegmented from "../ui/UiSegmented.vue";
import UiSwitch from "../ui/UiSwitch.vue";

const props = defineProps<{
  version: string;
  lastLocalURL: string;
  api: APISettings;
  mcp: MCPSettings;
  webhooks: WebhookSettings;
  webhookEvents: WebhookEventTypeEntry[];
  variables: VariableCatalogEntry[];
  staticSites: StaticSite[];
  staticSitesLoading: boolean;
  staticSitesHasMore: boolean;
  staticSitesError: string;
  staticSiteUsage: Record<string, string[]>;
  deleteStaticSite: (id: string) => Promise<void>;
  token: string;
  mcpToken: string;
  interfaceBusy: boolean;
  tokenBusy: boolean;
  mcpTokenBusy: boolean;
  mcpBusy: boolean;
  webhookBusy: boolean;
  backupBusy: boolean;
  restoreBusy: boolean;
  restoreData: (file: File) => Promise<RestoreInfo | undefined>;
  previewVariable: (input: VariablePreviewInput) => Promise<VariablePreviewResult>;
}>();

const emit = defineEmits<{
  updateInterface: [listen: string];
  updateMcp: [enabled: boolean, permission: MCPPermission, acknowledgeRisk: boolean];
  updateWebhooks: [settings: WebhookSettings];
  rotate: [];
  reveal: [];
  rotateMcp: [];
  revealMcp: [];
  copyToken: [];
  copyMcpToken: [];
  copy: [value: string, label?: string];
  open: [url: string];
  backup: [];
  loadStaticSites: [];
  loadMoreStaticSites: [];
}>();
const { t, locale } = useI18n();

const initialListen = splitListenAddress(props.api.listen);
const apiHost = ref(initialListen.host);
const apiPort = ref(initialListen.port);
const revealed = ref(false);
const mcpRevealed = ref(false);
const permissionDraft = ref<MCPPermission>(props.mcp.permission);
const webhookEnabled = ref(props.webhooks.enabled);
const webhookTimeout = ref(props.webhooks.timeoutSeconds);
const webhookAttempts = ref(props.webhooks.maxAttempts);
const webhookRetryBase = ref(props.webhooks.retryBaseSeconds);
const webhookFailureThreshold = ref(props.webhooks.failureThreshold);
const webhookConcurrency = ref(props.webhooks.maxConcurrency);
const webhookUserAgent = ref(props.webhooks.userAgent);
const riskOpen = ref(false);
const riskChecked = ref(false);
const riskWaiting = ref(false);
const riskPanel = ref<HTMLElement>();
const restoreOpen = ref(false);
const restoreFile = ref<File>();
const restoreConfirmed = ref(false);
const restoreError = ref("");
const restorePanel = ref<HTMLElement>();
const restoreInput = ref<HTMLInputElement>();
const pendingStaticSiteDelete = ref<StaticSite>();
const deletingStaticSite = ref(false);
const staticSiteDeleteError = ref("");
let previousFocus: HTMLElement | null = null;
let previousShellInert = false;
let restorePreviousFocus: HTMLElement | null = null;
let restorePreviousShellInert = false;
useBodyScrollLock(() => riskOpen.value || restoreOpen.value);

onMounted(() => emit("loadStaticSites"));

watch(
  () => props.api,
  (api) => {
    const listen = splitListenAddress(api.listen);
    apiHost.value = listen.host;
    apiPort.value = listen.port;
  },
);

watch(
  () => props.mcp,
  (settings) => {
    permissionDraft.value = settings.permission;
    if (riskWaiting.value && settings.permission === "FULL") {
      riskWaiting.value = false;
      closeRiskDialog(true);
    }
  },
);

watch(
  () => props.webhooks,
  (settings) => {
    webhookEnabled.value = settings.enabled;
    webhookTimeout.value = settings.timeoutSeconds;
    webhookAttempts.value = settings.maxAttempts;
    webhookRetryBase.value = settings.retryBaseSeconds;
    webhookFailureThreshold.value = settings.failureThreshold;
    webhookConcurrency.value = settings.maxConcurrency;
    webhookUserAgent.value = settings.userAgent;
  },
);

watch(riskOpen, async (open) => {
  const shell = document.querySelector<HTMLElement>(".app-shell");
  if (open) {
    previousFocus = document.activeElement as HTMLElement | null;
    previousShellInert = shell?.inert ?? false;
    if (shell) shell.inert = true;
    await nextTick();
    riskPanel.value?.querySelector<HTMLButtonElement>("button")?.focus();
    return;
  }
  if (shell) shell.inert = previousShellInert;
});

watch(restoreOpen, async (open) => {
  const shell = document.querySelector<HTMLElement>(".app-shell");
  if (open) {
    restorePreviousFocus = document.activeElement as HTMLElement | null;
    restorePreviousShellInert = shell?.inert ?? false;
    if (shell) shell.inert = true;
    await nextTick();
    restorePanel.value?.querySelector<HTMLButtonElement>("button")?.focus();
    return;
  }
  if (shell) shell.inert = restorePreviousShellInert;
});

function restoreRiskFocus() {
  const focusTarget = previousFocus;
  previousFocus = null;
  restoreElementFocus(focusTarget);
}

function restoreRestoreFocus() {
  const focusTarget = restorePreviousFocus;
  restorePreviousFocus = null;
  restoreElementFocus(focusTarget);
}

onBeforeUnmount(() => {
  const shell = document.querySelector<HTMLElement>(".app-shell");
  if (shell) shell.inert = previousShellInert || restorePreviousShellInert;
});

const apiListen = computed(() => joinListenAddress(apiHost.value, apiPort.value));
const baseURL = computed(() => apiBaseURL(apiListen.value));
const mcpURL = computed(() => mcpEndpoint(apiListen.value));
const openapiURL = computed(() => (baseURL.value ? `${baseURL.value}/openapi.json` : ""));
const docsURL = computed(() => (baseURL.value ? `${baseURL.value}/docs` : ""));
const interfaceIssue = computed(() => listenAddressIssue(apiHost.value, apiPort.value));
const interfaceError = computed(() => {
  if (interfaceIssue.value === "incomplete") return t("settings.listenIncomplete");
  if (interfaceIssue.value === "invalid-port") return t("settings.listenPortInvalid");
  return "";
});
const interfaceDirty = computed(() => apiListen.value !== props.api.listen.trim());
const apiStateTone = computed(() => {
  if (props.api.state === "RUNNING") return "live";
  if (props.api.state === "ERROR") return "error";
  return "idle";
});
const mcpStateTone = computed(() => {
  if (props.mcp.state === "RUNNING") return "live";
  if (props.mcp.state === "ERROR") return "error";
  return "idle";
});
const apiStateLabel = computed(() => stateLabel(props.api.state));
const mcpStateLabel = computed(() => stateLabel(props.mcp.state));
const permission = computed(() => mcpPermissionCopy(permissionDraft.value));
const permissionItems = computed(() =>
  (["BASIC", "ADVANCED", "FULL"] as const).map((value) => ({
    value,
    label: mcpPermissionCopy(value).label,
  })),
);
const activeLocale = computed(() => locale.value as SupportedLocale);
const languageItems = computed(() => [
  { value: "en-US", label: t("settings.languageEnglish") },
  { value: "zh-CN", label: t("settings.languageChinese") },
]);
const permissionDirty = computed(() => permissionDraft.value !== props.mcp.permission);
const anyInterfaceEnabled = computed(() => props.api.enabled || props.mcp.enabled);
const interfaceStateTone = computed(() => {
  if (props.api.state === "ERROR" || props.mcp.state === "ERROR") return "error";
  if (!anyInterfaceEnabled.value) return "idle";
  if (props.api.state === "RUNNING" && props.mcp.state === "RUNNING") return "live";
  return "warn";
});
const interfaceStateLabel = computed(() => {
  if (!anyInterfaceEnabled.value) return t("settings.interfaceState.notListening");
  if (props.api.state === "ERROR" || props.mcp.state === "ERROR") {
    return t("settings.interfaceState.error");
  }
  if (props.api.state === "RUNNING" && props.mcp.state === "RUNNING") {
    return t("settings.interfaceState.synced");
  }
  return t("settings.interfaceState.applying");
});
const webhookDirty = computed(
  () =>
    webhookEnabled.value !== props.webhooks.enabled ||
    webhookTimeout.value !== props.webhooks.timeoutSeconds ||
    webhookAttempts.value !== props.webhooks.maxAttempts ||
    webhookRetryBase.value !== props.webhooks.retryBaseSeconds ||
    webhookFailureThreshold.value !== props.webhooks.failureThreshold ||
    webhookConcurrency.value !== props.webhooks.maxConcurrency ||
    webhookUserAgent.value.trim() !== props.webhooks.userAgent,
);

function stateLabel(state: string): string {
  switch (state) {
    case "RUNNING":
      return t("settings.state.running");
    case "ERROR":
      return t("settings.state.error");
    case "RESTART_REQUIRED":
      return t("settings.state.restartRequired");
    default:
      return t("settings.state.disabled");
  }
}

async function showToken() {
  if (!revealed.value) emit("reveal");
  revealed.value = !revealed.value;
}

async function showMCPToken() {
  if (!mcpRevealed.value) emit("revealMcp");
  mcpRevealed.value = !mcpRevealed.value;
}

function applyInterface() {
  if (props.interfaceBusy || interfaceIssue.value) return;
  emit("updateInterface", apiListen.value);
}

function choosePermission(value: string) {
  permissionDraft.value = value as MCPPermission;
}

function savePermission() {
  if (!permissionDirty.value) return;
  if (needsFullPermissionRisk(props.mcp.permission, permissionDraft.value)) {
    riskChecked.value = false;
    riskOpen.value = true;
    return;
  }
  emit("updateMcp", props.mcp.enabled, permissionDraft.value, false);
}

function chooseLocale(value: string) {
  if (value === activeLocale.value) return;
  setLocale(value as SupportedLocale);
}

function confirmFullPermission() {
  if (!riskChecked.value || props.mcpBusy) return;
  riskWaiting.value = true;
  emit("updateMcp", props.mcp.enabled, "FULL", true);
}

function closeRiskDialog(force = false) {
  if (props.mcpBusy && !force) return;
  riskOpen.value = false;
  riskChecked.value = false;
  riskWaiting.value = false;
}

function webhookSettings(): WebhookSettings {
  return {
    enabled: webhookEnabled.value,
    timeoutSeconds: Number(webhookTimeout.value),
    maxAttempts: Number(webhookAttempts.value),
    retryBaseSeconds: Number(webhookRetryBase.value),
    failureThreshold: Number(webhookFailureThreshold.value),
    maxConcurrency: Number(webhookConcurrency.value),
    userAgent: webhookUserAgent.value.trim(),
  };
}

function setWebhookEnabled(value: boolean) {
  webhookEnabled.value = value;
  emit("updateWebhooks", webhookSettings());
}

function saveWebhookSettings() {
  emit("updateWebhooks", webhookSettings());
}

function openRestorePicker() {
  restoreError.value = "";
  restoreInput.value?.click();
}

function selectRestoreFile(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = "";
  if (!file) return;
  try {
    validateRestoreFileName(file.name);
    validateRestoreFileSize(file.size);
    restoreFile.value = file;
    restoreConfirmed.value = false;
    restoreError.value = "";
    restoreOpen.value = true;
  } catch (error) {
    restoreError.value = localizedErrorMessage(error);
  }
}

async function confirmRestore() {
  const file = restoreFile.value;
  if (!file || props.restoreBusy) return;
  restoreError.value = "";
  try {
    await props.restoreData(file);
    closeRestoreDialog(true);
  } catch (error) {
    restoreError.value = localizedErrorMessage(error);
  }
}

function closeRestoreDialog(force = false) {
  if (props.restoreBusy && !force) return;
  restoreOpen.value = false;
  restoreFile.value = undefined;
  restoreConfirmed.value = false;
  restoreError.value = "";
}

function requestStaticSiteDelete(site: StaticSite) {
  if (staticSiteInUse(site)) return;
  staticSiteDeleteError.value = "";
  pendingStaticSiteDelete.value = site;
}

function staticSiteInUse(site: StaticSite): boolean {
  return Boolean(props.staticSiteUsage[site.id]?.length);
}

function staticSiteUsers(site: StaticSite): string {
  return (props.staticSiteUsage[site.id] ?? []).join(", ");
}

async function confirmStaticSiteDelete() {
  const site = pendingStaticSiteDelete.value;
  if (!site || deletingStaticSite.value) return;
  deletingStaticSite.value = true;
  staticSiteDeleteError.value = "";
  try {
    await props.deleteStaticSite(site.id);
    pendingStaticSiteDelete.value = undefined;
  } catch (error) {
    staticSiteDeleteError.value = localizedErrorMessage(error);
    pendingStaticSiteDelete.value = undefined;
  } finally {
    deletingStaticSite.value = false;
  }
}

function closeStaticSiteDelete() {
  if (deletingStaticSite.value) return;
  pendingStaticSiteDelete.value = undefined;
}
</script>

<template>
  <section class="view">
    <input
      ref="restoreInput"
      class="sr-only"
      type="file"
      :accept="RESTORE_ACCEPT"
      :aria-label="$t('settings.sqliteBackupLabel')"
      tabindex="-1"
      @change="selectRestoreFile"
    />
    <header class="view-header">
      <div>
        <h1 id="active-view-title">{{ $t("settings.title") }}</h1>
        <p>{{ $t("settings.subtitle") }}</p>
      </div>
      <StatusMark
        :label="interfaceStateLabel"
        :tone="interfaceStateTone"
      />
    </header>

    <div
      class="settings-accordion"
      role="group"
      :aria-label="$t('settings.sectionsLabel')"
    >
    <details id="settings-interface" class="settings-section settings-section--interface">
      <summary class="settings-section__summary">
        <span class="settings-section__glyph">
          <Braces :size="18" aria-hidden="true" />
        </span>
        <span class="settings-section__copy">
          <strong>{{ $t("settings.interface") }}</strong>
          <span>{{ $t("settings.localInterfaceBody") }}</span>
        </span>
        <span class="settings-section__end">
          <StatusMark :label="interfaceStateLabel" :tone="interfaceStateTone" compact />
          <ChevronRight class="settings-section__chevron" :size="17" aria-hidden="true" />
        </span>
      </summary>
      <div class="settings-section__body">

      <div class="interface-listener">
        <div class="interface-listener__heading">
          <div class="interface-protocol__identity">
            <span class="interface-glyph">
              <RadioTower :size="19" aria-hidden="true" />
            </span>
            <div>
              <h3>{{ $t("settings.listenAddress") }}</h3>
              <p>{{ $t("settings.listenBody") }}</p>
            </div>
          </div>
          <div class="interface-status-cluster">
            <span v-if="interfaceDirty" class="section-meta">
              {{ $t("settings.addressUnapplied") }}
            </span>
            <StatusMark :label="interfaceStateLabel" :tone="interfaceStateTone" compact />
          </div>
        </div>
        <div class="listen-address-editor">
          <UiField
            class="listen-address-editor__host"
            :label="$t('settings.listenHost')"
          >
            <UiInput
              v-model="apiHost"
              class="machine-value"
              placeholder="127.0.0.1"
              :disabled="interfaceBusy"
              :spellcheck="false"
              :aria-invalid="Boolean(interfaceError)"
              @keydown.enter.prevent="applyInterface"
            />
          </UiField>
          <UiField class="listen-address-editor__port" :label="$t('settings.listenPort')">
            <UiInput
              v-model="apiPort"
              class="machine-value"
              input-mode="numeric"
              placeholder="17890"
              :disabled="interfaceBusy"
              :spellcheck="false"
              :aria-invalid="Boolean(interfaceError)"
              @keydown.enter.prevent="applyInterface"
            />
          </UiField>
          <UiButton
            class="listen-address-editor__save"
            variant="primary"
            size="compact"
            :busy="interfaceBusy"
            :disabled="Boolean(interfaceError) || !interfaceDirty"
            @click="applyInterface"
          >
            <RadioTower :size="15" aria-hidden="true" />
            {{ $t("settings.saveAndApply") }}
          </UiButton>
        </div>
        <p class="listen-address-hint">{{ $t("settings.listenHostHint") }}</p>
        <p v-if="interfaceError" class="field-error section-action-error" role="alert">
          {{ interfaceError }}
        </p>
        <div class="interface-mapping-hint">
          <Info :size="15" aria-hidden="true" />
          <span>{{ $t("settings.dockerListenHint") }}</span>
        </div>
      </div>

      <div class="interface-protocol">
        <div class="interface-protocol__heading">
          <div class="interface-protocol__identity">
            <span class="interface-glyph"><Braces :size="19" aria-hidden="true" /></span>
            <div>
              <h3>REST API</h3>
              <p>{{ $t("settings.restDescription") }}</p>
            </div>
          </div>
          <div class="interface-protocol__switch">
            <StatusMark :label="apiStateLabel" :tone="apiStateTone" compact />
          </div>
        </div>

        <div class="interface-fields interface-fields--single">
          <div class="field">
            <span>{{ $t("settings.baseUrl") }}</span>
            <div class="readonly-value machine-value">
              <span>{{ baseURL || $t("common.notListening") }}</span>
              <UiIconButton
                :label="$t('settings.copyBaseUrl')"
                :disabled="!baseURL"
                @click="emit('copy', baseURL)"
              >
                <Copy :size="15" />
              </UiIconButton>
            </div>
          </div>
        </div>

        <div class="interface-links">
          <div class="endpoint-row">
            <div>
              <span class="endpoint-row__label">{{ $t("settings.openapiContract") }}</span>
              <code>{{ openapiURL || $t("settings.availableAfterListen") }}</code>
            </div>
            <UiButton
              variant="secondary"
              size="compact"
              :disabled="!openapiURL"
              @click="emit('open', openapiURL)"
            >
              <ExternalLink :size="15" aria-hidden="true" />
              {{ $t("settings.open") }}
            </UiButton>
          </div>
          <div class="endpoint-row">
            <div>
              <span class="endpoint-row__label">{{ $t("settings.apiOverview") }}</span>
              <code>{{ docsURL || $t("settings.availableAfterListen") }}</code>
            </div>
            <UiButton
              variant="secondary"
              size="compact"
              :disabled="!docsURL"
              @click="emit('open', docsURL)"
            >
              <ExternalLink :size="15" aria-hidden="true" />
              {{ $t("settings.open") }}
            </UiButton>
          </div>
        </div>
        <p v-if="api.lastError" class="field-error interface-error">
          {{ $t("errors.localInterfaceFailed") }}
        </p>
      </div>

      <div class="interface-protocol">
        <div class="interface-protocol__heading">
          <div class="interface-protocol__identity">
            <span class="interface-glyph interface-glyph--mcp">
              <Shield :size="19" aria-hidden="true" />
            </span>
            <div>
              <h3>MCP</h3>
              <p>{{ $t("settings.mcpDescription") }}</p>
            </div>
          </div>
          <div class="interface-protocol__switch">
            <StatusMark :label="mcpStateLabel" :tone="mcpStateTone" compact />
          </div>
        </div>

        <div class="interface-fields interface-fields--single">
          <div class="field">
            <span>{{ $t("settings.mcpAddress") }}</span>
            <div class="readonly-value machine-value">
              <span>{{ mcpURL || $t("common.notListening") }}</span>
              <UiIconButton
                :label="$t('settings.copyMcpAddress')"
                :disabled="!mcpURL"
                @click="emit('copy', mcpURL)"
              >
                <Copy :size="15" />
              </UiIconButton>
            </div>
          </div>
        </div>

        <div class="mcp-permission">
          <div class="mcp-permission__heading">
            <div>
              <h4>{{ $t("settings.permissionLevel") }}</h4>
              <p>{{ $t("settings.permissionBody") }}</p>
            </div>
            <UiButton
              variant="secondary"
              size="compact"
              :disabled="mcpBusy || !permissionDirty"
              @click="savePermission"
            >
              {{ $t("settings.savePermission") }}
            </UiButton>
          </div>
          <UiSegmented
            :model-value="permissionDraft"
            :items="permissionItems"
            :label="$t('settings.permissionLabel')"
            class="mcp-permission-switch"
            @update:model-value="choosePermission"
          />
          <div
            class="permission-summary"
            :class="{ 'permission-summary--full': permissionDraft === 'FULL' }"
          >
            <ShieldAlert
              v-if="permissionDraft === 'FULL'"
              :size="18"
              aria-hidden="true"
            />
            <Shield v-else :size="18" aria-hidden="true" />
            <div>
              <strong>{{ permission.summary }}</strong>
              <p>{{ permission.detail }}</p>
            </div>
          </div>
          <p v-if="permissionDirty" class="permission-dirty">
            {{
              $t("settings.permissionPending", {
                current: mcpPermissionCopy(mcp.permission).label,
              })
            }}
          </p>
        </div>
        <p v-if="mcp.lastError" class="field-error interface-error">
          {{ $t("errors.localInterfaceFailed") }}
        </p>
      </div>

      <div class="interface-token">
        <div class="section-heading">
          <div>
            <h2>{{ $t("settings.restToken") }}</h2>
            <p>{{ $t("settings.restTokenBody") }}</p>
          </div>
          <span class="section-meta">
            {{ $t("settings.lastRotated", { time: relativeTime(api.lastRotatedAt) }) }}
          </span>
        </div>
        <div class="token-row">
          <code>{{ revealed && token ? token : api.tokenMasked }}</code>
          <UiIconButton
            :label="revealed ? $t('settings.hideToken') : $t('settings.showToken')"
            @click="showToken"
          >
            <EyeOff v-if="revealed" :size="16" />
            <Eye v-else :size="16" />
          </UiIconButton>
          <UiIconButton :label="$t('settings.copyToken')" @click="emit('copyToken')">
            <Copy :size="16" />
          </UiIconButton>
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="tokenBusy"
            @click="emit('rotate')"
          >
            <RefreshCw :size="15" :class="{ spin: tokenBusy }" aria-hidden="true" />
            {{ $t("settings.rotate") }}
          </UiButton>
        </div>
      </div>

      <div class="interface-token">
        <div class="section-heading">
          <div>
            <h2>{{ $t("settings.mcpToken") }}</h2>
            <p>{{ $t("settings.mcpTokenBody") }}</p>
          </div>
          <span class="section-meta">
            {{ $t("settings.lastRotated", { time: relativeTime(mcp.lastRotatedAt) }) }}
          </span>
        </div>
        <div class="token-row">
          <code>{{ mcpRevealed && mcpToken ? mcpToken : mcp.tokenMasked }}</code>
          <UiIconButton
            :label="mcpRevealed ? $t('settings.hideMcpToken') : $t('settings.showMcpToken')"
            @click="showMCPToken"
          >
            <EyeOff v-if="mcpRevealed" :size="16" />
            <Eye v-else :size="16" />
          </UiIconButton>
          <UiIconButton :label="$t('settings.copyMcpToken')" @click="emit('copyMcpToken')">
            <Copy :size="16" />
          </UiIconButton>
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="mcpTokenBusy"
            @click="emit('rotateMcp')"
          >
            <RefreshCw :size="15" :class="{ spin: mcpTokenBusy }" aria-hidden="true" />
            {{ $t("settings.rotate") }}
          </UiButton>
        </div>
      </div>

      <div class="interface-security">
        <LockKeyhole :size="18" aria-hidden="true" />
        <div>
          <strong>{{ $t("settings.securityTitle") }}</strong>
          <span>{{ $t("settings.securityBody") }}</span>
        </div>
      </div>
      </div>
    </details>

    <details id="settings-webhooks" class="settings-section settings-section--webhooks">
      <summary class="settings-section__summary">
        <span class="settings-section__glyph">
          <Webhook :size="18" aria-hidden="true" />
        </span>
        <span class="settings-section__copy">
          <strong>{{ $t("settings.webhooks") }}</strong>
          <span>{{ $t("settings.webhookBody") }}</span>
        </span>
        <span class="settings-section__end">
          <StatusMark
            :label="
              webhookEnabled
                ? $t('settings.deliveryEnabled')
                : $t('settings.deliveryDisabled')
            "
            :tone="webhookEnabled ? 'live' : 'idle'"
            compact
          />
          <ChevronRight class="settings-section__chevron" :size="17" aria-hidden="true" />
        </span>
      </summary>
      <div class="settings-section__body">
      <div class="webhook-settings">
        <div class="webhook-settings__heading">
        <div class="webhook-settings__identity">
          <span class="interface-glyph">
            <Webhook :size="18" aria-hidden="true" />
          </span>
          <div>
            <h3>{{ $t("settings.deliveryPolicy") }}</h3>
            <p>{{ $t("settings.deliveryPolicyBody") }}</p>
          </div>
        </div>
        <UiSwitch
          :model-value="webhookEnabled"
          :label="$t('settings.webhookDelivery')"
          :disabled="webhookBusy"
          @update:model-value="setWebhookEnabled"
        />
        </div>

        <div class="field-grid webhook-settings__fields">
          <UiField :label="$t('settings.requestTimeout')">
            <UiInput
              v-model.number="webhookTimeout"
              type="number"
              min="1"
              max="60"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField :label="$t('settings.maxAttempts')">
            <UiInput
              v-model.number="webhookAttempts"
              type="number"
              min="1"
              max="20"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField :label="$t('settings.retryBase')">
            <UiInput
              v-model.number="webhookRetryBase"
              type="number"
              min="1"
              max="86400"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField :label="$t('settings.failureThreshold')">
            <UiInput
              v-model.number="webhookFailureThreshold"
              type="number"
              min="1"
              max="100"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField :label="$t('settings.maxConcurrency')">
            <UiInput
              v-model.number="webhookConcurrency"
              type="number"
              min="1"
              max="32"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField label="User-Agent">
            <UiInput
              v-model="webhookUserAgent"
              maxlength="128"
              :spellcheck="false"
              :disabled="webhookBusy"
            />
          </UiField>
        </div>

        <div class="webhook-settings__footer">
          <div class="webhook-settings__facts">
            <span>
              <RadioTower :size="14" aria-hidden="true" />
              {{ $t("settings.eventTypes", { count: webhookEvents.length }) }}
            </span>
            <span>
              <TimerReset :size="14" aria-hidden="true" />
              {{ $t("settings.backoff") }}
            </span>
          </div>
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="webhookBusy || !webhookDirty"
            @click="saveWebhookSettings"
          >
            <RefreshCw :size="14" :class="{ spin: webhookBusy }" aria-hidden="true" />
            {{ $t("settings.savePolicy") }}
          </UiButton>
        </div>
      </div>

      <div class="variable-settings">
        <div class="section-heading">
          <div>
            <h2>{{ $t("settings.runtimeVariables") }}</h2>
            <p>{{ $t("settings.runtimeVariablesBody") }}</p>
          </div>
          <span class="section-meta">
            {{ $t("settings.variableCount", { count: variables.length }) }}
          </span>
        </div>
        <VariableInspector
          :variables="variables"
          :preview="previewVariable"
          @copy="(value, label) => emit('copy', value, label)"
        />
      </div>
      </div>
    </details>

    <details id="settings-storage" class="settings-section">
      <summary class="settings-section__summary">
        <span class="settings-section__glyph">
          <HardDrive :size="18" aria-hidden="true" />
        </span>
        <span class="settings-section__copy">
          <strong>{{ $t("settings.storage") }}</strong>
          <span>{{ $t("settings.localDataBody") }}</span>
        </span>
        <span class="settings-section__end">
          <span class="settings-section__tag">{{ $t("settings.consistentSnapshot") }}</span>
          <ChevronRight class="settings-section__chevron" :size="17" aria-hidden="true" />
        </span>
      </summary>
      <div class="settings-section__body">
        <div class="settings-section__tools button-group">
          <UiButton
            variant="secondary"
            size="compact"
            :busy="backupBusy"
            :disabled="restoreBusy"
            @click="emit('backup')"
          >
            <Database :size="15" aria-hidden="true" />
            {{ backupBusy ? $t("settings.backingUp") : $t("settings.backup") }}
          </UiButton>
          <UiButton
            variant="secondary"
            size="compact"
            :busy="restoreBusy"
            :disabled="backupBusy"
            @click="openRestorePicker"
          >
            <RotateCcw :size="15" aria-hidden="true" />
            {{ restoreBusy ? $t("settings.restoring") : $t("settings.restore") }}
          </UiButton>
        </div>
      <p
        v-if="restoreError && !restoreOpen"
        class="field-error section-action-error"
        role="alert"
      >
        {{ restoreError }}
      </p>
      <div class="setting-row">
        <div class="setting-row__icon"><HardDrive :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>{{ $t("settings.lastLocalAddress") }}</strong>
          <span>{{ $t("settings.lastLocalAddressBody") }}</span>
        </div>
        <code class="machine-value">{{ lastLocalURL }}</code>
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><Database :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>{{ $t("settings.sqliteBackup") }}</strong>
          <span>{{ $t("settings.sqliteBackupBody") }}</span>
        </div>
        <span class="setting-value">{{ $t("settings.consistentSnapshot") }}</span>
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><KeyRound :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>{{ $t("settings.permissionsBoundary") }}</strong>
          <span>{{ $t("settings.permissionsBoundaryBody") }}</span>
        </div>
        <span class="setting-value">{{ $t("settings.loopback") }}</span>
      </div>

      <section class="static-site-inventory" aria-labelledby="static-site-inventory-title">
        <div class="static-site-inventory__heading">
          <div>
            <h3 id="static-site-inventory-title">
              {{ $t("settings.staticSiteInventory") }}
            </h3>
            <p>
              {{
                $t("settings.staticSiteInventoryBody", {
                  count: staticSites.length,
                })
              }}
            </p>
          </div>
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="staticSitesLoading"
            @click="emit('loadStaticSites')"
          >
            <RefreshCw
              :size="14"
              :class="{ spin: staticSitesLoading }"
              aria-hidden="true"
            />
            {{
              staticSitesLoading
                ? $t("settings.staticSitesRefreshing")
                : $t("settings.staticSitesRefresh")
            }}
          </UiButton>
        </div>

        <p
          v-if="staticSitesError || staticSiteDeleteError"
          class="field-error section-action-error"
          role="alert"
        >
          {{ staticSiteDeleteError || staticSitesError }}
        </p>

        <div
          v-if="staticSitesLoading && !staticSites.length"
          class="static-site-inventory__skeleton"
          role="status"
          :aria-label="$t('settings.staticSitesLoading')"
        >
          <span v-for="index in 2" :key="index"></span>
        </div>

        <div v-else-if="!staticSites.length" class="static-site-inventory__empty">
          <FileText :size="18" aria-hidden="true" />
          <span>{{ $t("settings.staticSitesEmpty") }}</span>
        </div>

        <div v-else class="static-site-inventory__ledger">
          <div
            v-for="site in staticSites"
            :key="site.id"
            class="static-site-inventory__row"
          >
            <span class="static-site-inventory__mark" aria-hidden="true">
              <FileText :size="16" />
            </span>
            <div class="static-site-inventory__copy">
              <code :title="site.entryPath">{{ site.entryPath }}</code>
              <span>
                {{
                  $t("settings.staticSiteMeta", {
                    count: site.fileCount,
                    size: formatFileSize(site.totalSize),
                    time: relativeTime(site.updatedAt),
                  })
                }}
              </span>
              <small v-if="staticSiteInUse(site)">
                {{ $t("settings.staticSiteUsedBy", { names: staticSiteUsers(site) }) }}
              </small>
            </div>
            <code class="static-site-inventory__id machine-value">
              {{ site.id.slice(0, 8) }}
            </code>
            <UiIconButton
              class="icon-button--danger"
              :label="
                staticSiteInUse(site)
                  ? $t('settings.staticSiteDeleteBlocked')
                  : $t('settings.deleteStaticSite')
              "
              size="compact"
              :disabled="
                staticSiteInUse(site) ||
                deletingStaticSite
              "
              @click="requestStaticSiteDelete(site)"
            >
              <Trash2 :size="15" />
            </UiIconButton>
          </div>
        </div>

        <div v-if="staticSitesHasMore" class="static-site-inventory__more">
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="staticSitesLoading"
            @click="emit('loadMoreStaticSites')"
          >
            <RefreshCw
              v-if="staticSitesLoading"
              class="spin"
              :size="14"
              aria-hidden="true"
            />
            {{ $t("settings.staticSitesLoadMore") }}
          </UiButton>
        </div>
      </section>
      </div>
    </details>

    <details id="settings-language" class="settings-section">
      <summary class="settings-section__summary">
        <span class="settings-section__glyph">
          <Languages :size="18" aria-hidden="true" />
        </span>
        <span class="settings-section__copy">
          <strong>{{ $t("settings.language") }}</strong>
          <span>{{ $t("settings.languageBody") }}</span>
        </span>
        <span class="settings-section__end">
          <span class="settings-section__tag">
            {{
              activeLocale === "zh-CN"
                ? $t("settings.languageChinese")
                : $t("settings.languageEnglish")
            }}
          </span>
          <ChevronRight class="settings-section__chevron" :size="17" aria-hidden="true" />
        </span>
      </summary>
      <div class="settings-section__body">
      <div class="setting-row language-setting">
        <div class="setting-row__icon"><Languages :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>{{ $t("settings.languageLabel") }}</strong>
          <span>{{ $t("settings.languageHint") }}</span>
        </div>
        <UiSegmented
          :model-value="activeLocale"
          :items="languageItems"
          :label="$t('settings.languageLabel')"
          class="language-setting__switch"
          @update:model-value="chooseLocale"
        />
      </div>
      </div>
    </details>

    <details id="settings-application" class="settings-section">
      <summary class="settings-section__summary">
        <span class="settings-section__glyph">
          <Info :size="18" aria-hidden="true" />
        </span>
        <span class="settings-section__copy">
          <strong>{{ $t("settings.application") }}</strong>
          <span>{{ $t("settings.appBody") }}</span>
        </span>
        <span class="settings-section__end">
          <ChevronRight class="settings-section__chevron" :size="17" aria-hidden="true" />
        </span>
      </summary>
      <div class="settings-section__body">
      <div class="setting-row">
        <div class="setting-row__icon"><MonitorSmartphone :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>{{ $t("settings.crossPlatform") }}</strong>
          <span>{{ $t("settings.crossPlatformBody") }}</span>
        </div>
        <span class="setting-value machine-value">v{{ version }}</span>
      </div>
      </div>
    </details>
    </div>
  </section>

  <Teleport to="body">
    <Transition
      :css="false"
      @enter="enterSurface"
      @leave="leaveSurface"
      @after-leave="restoreRiskFocus"
    >
      <div
        v-if="riskOpen"
        class="overlay"
        @click.self="closeRiskDialog()"
        @keydown.esc="closeRiskDialog()"
        @keydown.tab="trapFocus($event, riskPanel)"
      >
        <section
          ref="riskPanel"
          class="qr-dialog mcp-risk-dialog"
          data-motion-panel
          role="dialog"
          aria-modal="true"
          aria-labelledby="mcp-risk-title"
        >
          <header class="qr-dialog__header">
            <div>
              <h2 id="mcp-risk-title">{{ $t("settings.riskTitle") }}</h2>
              <p>{{ $t("settings.riskBody") }}</p>
            </div>
            <UiIconButton
              :label="$t('common.close')"
              :disabled="mcpBusy"
              @click="closeRiskDialog()"
            >
              <X :size="18" />
            </UiIconButton>
          </header>

          <div class="mcp-risk-dialog__body">
            <div class="risk-callout">
              <ShieldAlert :size="20" aria-hidden="true" />
              <div>
                <strong>{{ $t("settings.highRisk") }}</strong>
                <p>{{ $t("settings.highRiskBody") }}</p>
                <p>{{ $t("settings.highRiskSettings") }}</p>
              </div>
            </div>

            <div class="backup-callout">
              <Database :size="20" aria-hidden="true" />
              <div>
                <strong>{{ $t("settings.backupFirst") }}</strong>
                <p>{{ $t("settings.backupFirstBody") }}</p>
              </div>
              <UiButton
                variant="secondary"
                size="compact"
                :busy="backupBusy"
                :disabled="restoreBusy"
                @click="emit('backup')"
              >
                <Database :size="15" aria-hidden="true" />
                {{ backupBusy ? $t("settings.backingUp") : $t("settings.backupNow") }}
              </UiButton>
            </div>

            <label class="risk-confirm">
              <input v-model="riskChecked" type="checkbox" :disabled="mcpBusy" />
              <span>{{ $t("settings.riskAcknowledge") }}</span>
            </label>

            <p v-if="mcp.lastError" class="field-error">
              {{ $t("errors.localInterfaceFailed") }}
            </p>
          </div>

          <footer class="qr-dialog__footer button-group">
            <UiButton variant="secondary" :disabled="mcpBusy" @click="closeRiskDialog()">
              {{ $t("common.cancel") }}
            </UiButton>
            <UiButton
              variant="danger"
              :disabled="!riskChecked || mcpBusy"
              @click="confirmFullPermission"
            >
              <ShieldAlert :size="16" aria-hidden="true" />
              {{
                mcpBusy ? $t("common.processing") : $t("settings.confirmFullAccess")
              }}
            </UiButton>
          </footer>
        </section>
      </div>
    </Transition>

    <Transition
      :css="false"
      @enter="enterSurface"
      @leave="leaveSurface"
      @after-leave="restoreRestoreFocus"
    >
      <div
        v-if="restoreOpen"
        class="overlay"
        @click.self="closeRestoreDialog()"
        @keydown.esc="closeRestoreDialog()"
        @keydown.tab="trapFocus($event, restorePanel)"
      >
        <section
          ref="restorePanel"
          class="qr-dialog restore-dialog"
          data-motion-panel
          role="dialog"
          aria-modal="true"
          aria-labelledby="restore-data-title"
          :aria-busy="restoreBusy"
        >
          <header class="qr-dialog__header">
            <div>
              <h2 id="restore-data-title">{{ $t("settings.restoreTitle") }}</h2>
              <p>{{ $t("settings.restoreBody") }}</p>
            </div>
            <UiIconButton
              :label="$t('common.close')"
              :disabled="restoreBusy"
              @click="closeRestoreDialog()"
            >
              <X :size="18" />
            </UiIconButton>
          </header>

          <div class="restore-dialog__body">
            <div class="restore-file">
              <span class="restore-file__icon">
                <Database :size="20" aria-hidden="true" />
              </span>
              <div>
                <strong>{{ restoreFile?.name }}</strong>
                <span>
                  {{
                    restoreFile
                      ? formatFileSize(restoreFile.size)
                      : $t("settings.sqliteBackupLabel")
                  }}
                </span>
              </div>
            </div>

            <div class="restore-warning">
              <ShieldAlert :size="20" aria-hidden="true" />
              <div>
                <strong>{{ $t("settings.replaceWarning") }}</strong>
                <p>{{ $t("settings.replaceWarningBody") }}</p>
                <p>{{ $t("settings.replaceWarningCrossInstall") }}</p>
              </div>
            </div>

            <label class="risk-confirm restore-confirm">
              <input v-model="restoreConfirmed" type="checkbox" :disabled="restoreBusy" />
              <span>{{ $t("settings.restoreAcknowledge") }}</span>
            </label>

            <p v-if="restoreError" class="field-error restore-dialog__error" role="alert">
              {{ restoreError }}
            </p>
          </div>

          <footer class="qr-dialog__footer button-group">
            <UiButton
              variant="secondary"
              :disabled="restoreBusy"
              @click="closeRestoreDialog()"
            >
              {{ $t("common.cancel") }}
            </UiButton>
            <UiButton
              variant="danger"
              :busy="restoreBusy"
              :disabled="!restoreConfirmed || !restoreFile"
              @click="confirmRestore"
            >
              <RotateCcw :size="16" aria-hidden="true" />
              {{
                restoreBusy ? $t("settings.restoring") : $t("settings.confirmRestore")
              }}
            </UiButton>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>

  <UiConfirmDialog
    :open="Boolean(pendingStaticSiteDelete)"
    :title="$t('settings.deleteStaticSiteTitle')"
    :description="
      $t('settings.deleteStaticSiteDescription', {
        entry: pendingStaticSiteDelete?.entryPath ?? '',
      })
    "
    :confirm-label="$t('settings.deleteStaticSite')"
    :busy="deletingStaticSite"
    @cancel="closeStaticSiteDelete"
    @confirm="confirmStaticSiteDelete"
  />
</template>
