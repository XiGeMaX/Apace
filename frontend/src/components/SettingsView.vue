<script setup lang="ts">
import {
  Braces,
  Copy,
  Database,
  ExternalLink,
  Eye,
  EyeOff,
  HardDrive,
  Info,
  KeyRound,
  LockKeyhole,
  MonitorSmartphone,
  RadioTower,
  RefreshCw,
  RotateCcw,
  Shield,
  ShieldAlert,
  TimerReset,
  Webhook,
  X,
} from "lucide-vue-next";
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useBodyScrollLock } from "../lib/scroll-lock";
import { relativeTime } from "../lib/format";
import { trapFocus } from "../lib/focus";
import { enterSurface, leaveSurface } from "../lib/motion";
import {
  RESTORE_ACCEPT,
  validateRestoreFileName,
  validateRestoreFileSize,
} from "../lib/restore-file";
import { formatFileSize } from "../lib/static-files";
import {
  apiBaseURL,
  mcpEndpoint,
  mcpPermissionCopy,
  needsFullPermissionRisk,
} from "../lib/settings";
import type {
  APISettings,
  MCPSettings,
  MCPPermission,
  RestoreInfo,
  VariableCatalogEntry,
  VariablePreviewInput,
  VariablePreviewResult,
  WebhookEventTypeEntry,
  WebhookSettings,
} from "../types";
import StatusMark from "./StatusMark.vue";
import VariableInspector from "./VariableInspector.vue";
import UiButton from "../ui/UiButton.vue";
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
  token: string;
  mcpToken: string;
  demoMode: boolean;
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
}>();

const apiListen = ref(props.api.listen);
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
let previousFocus: HTMLElement | null = null;
let previousShellInert = false;
let restorePreviousFocus: HTMLElement | null = null;
let restorePreviousShellInert = false;
const settingsSections = [
  { id: "settings-interface", label: "本机接口", icon: Braces },
  { id: "settings-webhooks", label: "Webhook", icon: Webhook },
  { id: "settings-storage", label: "本地数据", icon: HardDrive },
  { id: "settings-application", label: "应用", icon: Info },
];
const activeSettingsSection = ref(settingsSections[0].id);
let sectionObserver: IntersectionObserver | undefined;

useBodyScrollLock(() => riskOpen.value || restoreOpen.value);

watch(
  () => props.api,
  (api) => {
    apiListen.value = api.listen;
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
  window.setTimeout(() => previousFocus?.focus(), 0);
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
  window.setTimeout(() => restorePreviousFocus?.focus(), 0);
});

onMounted(() => {
  const root = document.querySelector<HTMLElement>(".app-main");
  if (!root || !("IntersectionObserver" in window)) return;
  sectionObserver = new IntersectionObserver(
    (entries) => {
      const visible = entries
        .filter((entry) => entry.isIntersecting)
        .sort((left, right) => right.intersectionRatio - left.intersectionRatio)[0];
      if (visible?.target.id) activeSettingsSection.value = visible.target.id;
    },
    { root, rootMargin: "-12% 0px -68% 0px", threshold: [0.05, 0.25, 0.5] },
  );
  for (const section of settingsSections) {
    const element = document.getElementById(section.id);
    if (element) sectionObserver.observe(element);
  }
});

onBeforeUnmount(() => {
  sectionObserver?.disconnect();
  const shell = document.querySelector<HTMLElement>(".app-shell");
  if (shell) shell.inert = previousShellInert || restorePreviousShellInert;
});

const baseURL = computed(() => apiBaseURL(apiListen.value));
const mcpURL = computed(() => mcpEndpoint(apiListen.value));
const openapiURL = computed(() => (baseURL.value ? `${baseURL.value}/openapi.json` : ""));
const docsURL = computed(() => (baseURL.value ? `${baseURL.value}/docs` : ""));
const interfaceDirty = computed(() => apiListen.value.trim() !== props.api.listen);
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
const permission = computed(() => mcpPermissionCopy[permissionDraft.value]);
const permissionItems = (["BASIC", "ADVANCED", "FULL"] as const).map((value) => ({
  value,
  label: mcpPermissionCopy[value].label,
}));
const permissionDirty = computed(() => permissionDraft.value !== props.mcp.permission);
const anyInterfaceEnabled = computed(() => props.api.enabled || props.mcp.enabled);
const interfaceStateTone = computed(() => {
  if (props.api.state === "ERROR" || props.mcp.state === "ERROR") return "error";
  if (!anyInterfaceEnabled.value) return "idle";
  if (props.api.state === "RUNNING" && props.mcp.state === "RUNNING") return "live";
  return "warn";
});
const interfaceStateLabel = computed(() => {
  if (!anyInterfaceEnabled.value) return "未监听";
  if (props.api.state === "ERROR" || props.mcp.state === "ERROR") return "启动失败";
  if (props.api.state === "RUNNING" && props.mcp.state === "RUNNING") {
    return "REST 与 MCP 已同步";
  }
  return "正在应用";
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
      return "运行中";
    case "ERROR":
      return "启动失败";
    case "RESTART_REQUIRED":
      return "等待应用";
    default:
      return "已停用";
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
  emit("updateInterface", apiListen.value.trim());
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

function scrollToSettingsSection(id: string) {
  activeSettingsSection.value = id;
  document.getElementById(id)?.scrollIntoView({
    behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
      ? "auto"
      : "smooth",
    block: "start",
  });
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
    restoreError.value = error instanceof Error ? error.message : String(error);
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
    restoreError.value = error instanceof Error ? error.message : String(error);
  }
}

function closeRestoreDialog(force = false) {
  if (props.restoreBusy && !force) return;
  restoreOpen.value = false;
  restoreFile.value = undefined;
  restoreConfirmed.value = false;
  restoreError.value = "";
}
</script>

<template>
  <section class="view">
    <input
      ref="restoreInput"
      class="sr-only"
      type="file"
      :accept="RESTORE_ACCEPT"
      tabindex="-1"
      @change="selectRestoreFile"
    />
    <header class="view-header">
      <div>
        <h1 id="active-view-title">设置</h1>
        <p>控制本机接口、MCP 权限、数据位置和运行边界。</p>
      </div>
      <StatusMark
        :label="interfaceStateLabel"
        :tone="interfaceStateTone"
      />
    </header>

    <div class="settings-layout">
      <nav class="settings-index" aria-label="设置分区">
        <span class="settings-index__label">设置分区</span>
        <UiButton
          v-for="section in settingsSections"
          :key="section.id"
          variant="text"
          class="settings-index__item"
          :title="section.label"
          :class="{ 'settings-index__item--active': activeSettingsSection === section.id }"
          :aria-current="activeSettingsSection === section.id ? 'location' : undefined"
          @click="scrollToSettingsSection(section.id)"
        >
          <component :is="section.icon" :size="15" aria-hidden="true" />
          <span class="settings-index__item-label">{{ section.label }}</span>
        </UiButton>
      </nav>

      <div class="settings-content">
    <div id="settings-interface" class="settings-section settings-section--interface">
      <div class="section-heading">
        <div>
          <h2>本机接口</h2>
          <p>手动设置一个回环监听地址，REST 与 MCP 会同步更新并使用该地址。</p>
        </div>
        <span class="section-meta">{{ interfaceDirty ? "地址尚未应用" : "仅限本机回环访问" }}</span>
      </div>

      <div class="interface-listener">
        <div class="interface-listener__heading">
          <div class="interface-protocol__identity">
            <span class="interface-glyph">
              <RadioTower :size="19" aria-hidden="true" />
            </span>
            <div>
              <h3>监听地址</h3>
              <p>保存后立即重启本机接口；留空保存会停止监听并同步关闭 REST 与 MCP。</p>
            </div>
          </div>
          <StatusMark :label="interfaceStateLabel" :tone="interfaceStateTone" compact />
        </div>
        <UiField
          label="主机与端口"
          hint="支持 localhost、127.0.0.1 或 ::1，例如 127.0.0.1:17890。"
        >
          <div class="input-action">
            <UiInput
              v-model="apiListen"
              class="machine-value"
              placeholder="127.0.0.1:17890"
              :disabled="interfaceBusy"
              :spellcheck="false"
              @keydown.enter.prevent="applyInterface"
            />
            <UiButton
              variant="primary"
              size="compact"
              :busy="interfaceBusy"
              @click="applyInterface"
            >
              <RadioTower :size="15" aria-hidden="true" />
              保存并应用
            </UiButton>
          </div>
        </UiField>
      </div>

      <div class="interface-protocol">
        <div class="interface-protocol__heading">
          <div class="interface-protocol__identity">
            <span class="interface-glyph"><Braces :size="19" aria-hidden="true" /></span>
            <div>
              <h3>REST API</h3>
              <p>给本机脚本和自动化工具提供版本化控制接口。</p>
            </div>
          </div>
          <div class="interface-protocol__switch">
            <StatusMark :label="apiStateLabel" :tone="apiStateTone" compact />
          </div>
        </div>

        <div class="interface-fields interface-fields--single">
          <div class="field">
            <span>Base URL</span>
            <div class="readonly-value machine-value">
              <span>{{ baseURL || "未监听" }}</span>
              <UiIconButton
                label="复制 Base URL"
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
              <span class="endpoint-row__label">OpenAPI 契约</span>
              <code>{{ openapiURL || "保存监听地址后可用" }}</code>
            </div>
            <UiButton
              variant="secondary"
              size="compact"
              :disabled="!openapiURL"
              @click="emit('open', openapiURL)"
            >
              <ExternalLink :size="15" aria-hidden="true" />
              打开
            </UiButton>
          </div>
          <div class="endpoint-row">
            <div>
              <span class="endpoint-row__label">API 概览</span>
              <code>{{ docsURL || "保存监听地址后可用" }}</code>
            </div>
            <UiButton
              variant="secondary"
              size="compact"
              :disabled="!docsURL"
              @click="emit('open', docsURL)"
            >
              <ExternalLink :size="15" aria-hidden="true" />
              打开
            </UiButton>
          </div>
        </div>
        <p v-if="api.lastError" class="field-error interface-error">{{ api.lastError }}</p>
      </div>

      <div class="interface-protocol">
        <div class="interface-protocol__heading">
          <div class="interface-protocol__identity">
            <span class="interface-glyph interface-glyph--mcp">
              <Shield :size="19" aria-hidden="true" />
            </span>
            <div>
              <h3>MCP</h3>
              <p>向支持 Streamable HTTP 的 MCP 客户端开放 Apace 工具。</p>
            </div>
          </div>
          <div class="interface-protocol__switch">
            <StatusMark :label="mcpStateLabel" :tone="mcpStateTone" compact />
          </div>
        </div>

        <div class="interface-fields interface-fields--single">
          <div class="field">
            <span>MCP 地址</span>
            <div class="readonly-value machine-value">
              <span>{{ mcpURL || "未监听" }}</span>
              <UiIconButton
                label="复制 MCP 地址"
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
              <h4>权限档位</h4>
              <p>权限在保存后立即用于新的工具调用；基础与进阶的历史窗口仅覆盖隧道、运行、日志和 Webhook。</p>
            </div>
            <UiButton
              variant="secondary"
              size="compact"
              :disabled="mcpBusy || !permissionDirty"
              @click="savePermission"
            >
              保存权限
            </UiButton>
          </div>
          <UiSegmented
            :model-value="permissionDraft"
            :items="permissionItems"
            label="MCP 权限档位"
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
            当前运行权限仍为{{ mcpPermissionCopy[mcp.permission].label }}，保存后更新。
          </p>
        </div>
        <p v-if="mcp.lastError" class="field-error interface-error">{{ mcp.lastError }}</p>
      </div>

      <div class="interface-token">
        <div class="section-heading">
          <div>
            <h2>REST API 访问令牌</h2>
            <p>仅用于 REST API。轮换后旧 REST 令牌立即失效，不影响 MCP。</p>
          </div>
          <span class="section-meta">上次轮换 {{ relativeTime(api.lastRotatedAt) }}</span>
        </div>
        <div class="token-row">
          <code>{{ revealed && token ? token : api.tokenMasked }}</code>
          <UiIconButton
            :label="revealed ? '隐藏 Token' : '显示 Token'"
            @click="showToken"
          >
            <EyeOff v-if="revealed" :size="16" />
            <Eye v-else :size="16" />
          </UiIconButton>
          <UiIconButton label="复制 Token" @click="emit('copyToken')">
            <Copy :size="16" />
          </UiIconButton>
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="tokenBusy"
            @click="emit('rotate')"
          >
            <RefreshCw :size="15" :class="{ spin: tokenBusy }" aria-hidden="true" />
            轮换
          </UiButton>
        </div>
      </div>

      <div class="interface-token">
        <div class="section-heading">
          <div>
            <h2>MCP 访问令牌</h2>
            <p>仅用于 MCP。基础或进阶 MCP Token 无法调用 REST 管理接口。</p>
          </div>
          <span class="section-meta">上次轮换 {{ relativeTime(mcp.lastRotatedAt) }}</span>
        </div>
        <div class="token-row">
          <code>{{ mcpRevealed && mcpToken ? mcpToken : mcp.tokenMasked }}</code>
          <UiIconButton
            :label="mcpRevealed ? '隐藏 MCP Token' : '显示 MCP Token'"
            @click="showMCPToken"
          >
            <EyeOff v-if="mcpRevealed" :size="16" />
            <Eye v-else :size="16" />
          </UiIconButton>
          <UiIconButton label="复制 MCP Token" @click="emit('copyMcpToken')">
            <Copy :size="16" />
          </UiIconButton>
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="mcpTokenBusy"
            @click="emit('rotateMcp')"
          >
            <RefreshCw :size="15" :class="{ spin: mcpTokenBusy }" aria-hidden="true" />
            轮换
          </UiButton>
        </div>
      </div>

      <div class="interface-security">
        <LockKeyhole :size="18" aria-hidden="true" />
        <div>
          <strong>默认不开放公网访问</strong>
          <span>如经反向代理暴露，请在代理层终止 TLS，并限制可访问网络。</span>
        </div>
      </div>
    </div>

    <div id="settings-webhooks" class="settings-section settings-section--webhooks">
      <div class="section-heading">
        <div>
          <h2>Webhook 投递</h2>
          <p>控制所有隧道的外发事件、重试预算、超时和并发上限。</p>
        </div>
        <div class="webhook-settings-state">
          <StatusMark
            :label="webhooks.enabled ? '投递已启用' : '投递已关闭'"
            :tone="webhooks.enabled ? 'live' : 'idle'"
            compact
          />
          <UiSwitch
            :model-value="webhookEnabled"
            label="Webhook 投递"
            :disabled="webhookBusy"
            @update:model-value="setWebhookEnabled"
          />
        </div>
      </div>

      <div class="webhook-settings">
        <div class="webhook-settings__identity">
          <span class="interface-glyph interface-glyph--webhook">
            <Webhook :size="18" aria-hidden="true" />
          </span>
          <div>
            <h3>投递策略</h3>
            <p>
              事件采用至少一次投递。重试复用已冻结的 URL、Header 和正文快照。
            </p>
          </div>
        </div>

        <div class="field-grid webhook-settings__fields">
          <UiField label="请求超时（秒）">
            <UiInput
              v-model.number="webhookTimeout"
              type="number"
              min="1"
              max="60"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField label="最大尝试次数">
            <UiInput
              v-model.number="webhookAttempts"
              type="number"
              min="1"
              max="20"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField label="重试基础延迟（秒）">
            <UiInput
              v-model.number="webhookRetryBase"
              type="number"
              min="1"
              max="86400"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField label="连续失败停用阈值">
            <UiInput
              v-model.number="webhookFailureThreshold"
              type="number"
              min="1"
              max="100"
              :disabled="webhookBusy"
            />
          </UiField>
          <UiField label="最大并发">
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
            <span><RadioTower :size="14" aria-hidden="true" />{{ webhookEvents.length }} 种事件</span>
            <span><TimerReset :size="14" aria-hidden="true" />指数退避 + Retry-After</span>
          </div>
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="webhookBusy || !webhookDirty"
            @click="saveWebhookSettings"
          >
            <RefreshCw :size="14" :class="{ spin: webhookBusy }" aria-hidden="true" />
            保存投递策略
          </UiButton>
        </div>
      </div>

      <div class="variable-settings">
        <div class="section-heading">
          <div>
            <h2>运行时变量</h2>
            <p>Webhook 模板只允许调用已注册变量，不执行表达式或脚本。</p>
          </div>
          <span class="section-meta">{{ variables.length }} 个变量</span>
        </div>
        <VariableInspector
          :variables="variables"
          :preview="previewVariable"
          @copy="(value, label) => emit('copy', value, label)"
        />
      </div>
    </div>

    <div id="settings-storage" class="settings-section">
      <div class="section-heading">
        <div>
          <h2>本地数据</h2>
          <p>隧道、运行记录、日志和接口配置统一保存在本机。</p>
        </div>
        <div class="section-heading__actions button-group">
          <UiButton
            variant="secondary"
            size="compact"
            :busy="backupBusy"
            :disabled="restoreBusy"
            @click="emit('backup')"
          >
            <Database :size="15" aria-hidden="true" />
            {{ backupBusy ? "正在备份" : "备份数据" }}
          </UiButton>
          <UiButton
            variant="secondary"
            size="compact"
            :busy="restoreBusy"
            :disabled="backupBusy"
            @click="openRestorePicker"
          >
            <RotateCcw :size="15" aria-hidden="true" />
            {{ restoreBusy ? "正在恢复" : "恢复数据" }}
          </UiButton>
        </div>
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
          <strong>最近使用的地址</strong>
          <span>新建隧道时默认填入最近一次保存的穿透地址。</span>
        </div>
        <code class="machine-value">{{ lastLocalURL }}</code>
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><Database :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>SQLite 与备份</strong>
          <span>数据库、核心文件和 Token 保存在当前用户的数据目录，备份位于 backups 文件夹。</span>
        </div>
        <span class="setting-value">WAL · 一致性快照</span>
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><KeyRound :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>权限与访问边界</strong>
          <span>REST 与 MCP 默认关闭；启用后仅接受 Bearer Token，并只监听回环地址。</span>
        </div>
        <span class="setting-value">仅回环地址</span>
      </div>
    </div>

    <div id="settings-application" class="settings-section">
      <div class="section-heading">
        <div>
          <h2>应用</h2>
          <p>桌面界面与本机接口由桌面应用内嵌的同一套 Go 服务驱动。</p>
        </div>
        <StatusMark
          :label="demoMode ? '演示数据' : '本地运行'"
          :tone="demoMode ? 'warn' : 'live'"
          compact
        />
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><MonitorSmartphone :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>跨平台构建</strong>
          <span>支持 macOS、Windows 和 Linux；使用系统 WebView。</span>
        </div>
        <span class="setting-value machine-value">v{{ version }}</span>
      </div>
    </div>

    <div class="release-note">
      <div class="release-note__icon"><Info :size="20" aria-hidden="true" /></div>
      <div>
        <h3>未签名发布版本</h3>
        <p>
          macOS 版本未经公证，Windows 版本未经代码签名。系统可能显示 Gatekeeper 或
          SmartScreen 提示；下载后可使用发布页提供的 SHA-256 文件核验产物。
        </p>
      </div>
    </div>
      </div>
    </div>
  </section>

  <Teleport to="body">
    <Transition :css="false" @enter="enterSurface" @leave="leaveSurface">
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
              <h2 id="mcp-risk-title">完全权限需要额外确认</h2>
              <p>MCP 客户端将获得全部资源数据与 MCP 管理工具的访问能力。</p>
            </div>
            <UiIconButton label="关闭" :disabled="mcpBusy" @click="closeRiskDialog()">
              <X :size="18" />
            </UiIconButton>
          </header>

          <div class="mcp-risk-dialog__body">
            <div class="risk-callout">
              <ShieldAlert :size="20" aria-hidden="true" />
              <div>
                <strong>高风险权限</strong>
                <p>完全权限可读取全部历史数据，并修改或删除隧道、服务商、静态站点、Webhook、投递设置、运行时变量及运行记录。管理操作还可能安装或回滚核心组件。</p>
                <p>监听地址、MCP 权限档位及 REST/MCP Token 轮换仍只能在应用设置中操作。</p>
              </div>
            </div>

            <div class="backup-callout">
              <Database :size="20" aria-hidden="true" />
              <div>
                <strong>先备份再开启</strong>
                <p>建议创建一份 SQLite 一致性快照。备份保存在应用数据目录的 backups 文件夹，不会上传到任何第三方服务。</p>
              </div>
              <UiButton
                variant="secondary"
                size="compact"
                :busy="backupBusy"
                :disabled="restoreBusy"
                @click="emit('backup')"
              >
                <Database :size="15" aria-hidden="true" />
                {{ backupBusy ? "正在备份" : "立即备份" }}
              </UiButton>
            </div>

            <label class="risk-confirm">
              <input v-model="riskChecked" type="checkbox" :disabled="mcpBusy" />
              <span>我已了解完全权限的风险，并已备份数据或确认无需备份。</span>
            </label>

            <p v-if="mcp.lastError" class="field-error">{{ mcp.lastError }}</p>
          </div>

          <footer class="qr-dialog__footer button-group">
            <UiButton variant="secondary" :disabled="mcpBusy" @click="closeRiskDialog()">
              取消
            </UiButton>
            <UiButton
              variant="danger"
              :disabled="!riskChecked || mcpBusy"
              @click="confirmFullPermission"
            >
              <ShieldAlert :size="16" aria-hidden="true" />
              {{ mcpBusy ? "正在保存" : "确认完全权限" }}
            </UiButton>
          </footer>
        </section>
      </div>
    </Transition>

    <Transition :css="false" @enter="enterSurface" @leave="leaveSurface">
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
              <h2 id="restore-data-title">恢复本地数据</h2>
              <p>用所选 SQLite 备份替换当前隧道、运行记录、Webhook 和接口配置。</p>
            </div>
            <UiIconButton
              label="关闭"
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
                <span>{{ restoreFile ? formatFileSize(restoreFile.size) : "SQLite 备份" }}</span>
              </div>
            </div>

            <div class="restore-warning">
              <ShieldAlert :size="20" aria-hidden="true" />
              <div>
                <strong>当前数据将被替换</strong>
                <p>恢复前会自动创建一份安全快照。核心文件、API/MCP Token 和静态站点文件不会被覆盖。</p>
                <p>跨安装恢复后，依赖原 Webhook 密钥的签名配置可能无法解密，界面会显示相应提示。</p>
              </div>
            </div>

            <label class="risk-confirm restore-confirm">
              <input v-model="restoreConfirmed" type="checkbox" :disabled="restoreBusy" />
              <span>我了解当前本地数据会被所选备份替换。</span>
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
              取消
            </UiButton>
            <UiButton
              variant="danger"
              :busy="restoreBusy"
              :disabled="!restoreConfirmed || !restoreFile"
              @click="confirmRestore"
            >
              <RotateCcw :size="16" aria-hidden="true" />
              {{ restoreBusy ? "正在恢复" : "确认恢复" }}
            </UiButton>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
