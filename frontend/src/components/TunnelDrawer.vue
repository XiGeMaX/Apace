<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from "vue";
import {
  ChevronDown,
  FileText,
  FolderOpen,
  LoaderCircle,
  Plus,
  Trash2,
  Upload,
  X,
} from "lucide-vue-next";
import { trapFocus } from "../lib/focus";
import { enterSurface, leaveSurface } from "../lib/motion";
import {
  providerIDsFromProviders,
  providerMarks,
  providerNames,
} from "../lib/format";
import {
  formatFileSize,
  hasHTMLEntry,
  mergePendingFiles,
  pendingFilesFromDrop,
  pendingFilesFromFileList,
  type PendingStaticFile,
} from "../lib/static-files";
import {
  hostTargetFromAddress,
  hostTunnelName,
  localUrlForHost,
  parsePortList,
} from "../lib/tunnel-host";
import { defaultTunnelInput, tunnelInputFromProfile } from "../lib/tunnel-form";
import type {
  CreateTunnelInput,
  CreateWebhookInput,
  Provider,
  ProviderId,
  StaticSite,
  TunnelProfile,
  UpdateWebhookInput,
  VariableCatalogEntry,
  VariablePreviewInput,
  VariablePreviewResult,
  Webhook,
  WebhookDelivery,
  WebhookEventTypeEntry,
  WebhookSettings,
} from "../types";
import TunnelWebhookSettings from "./TunnelWebhookSettings.vue";
import UiButton from "../ui/UiButton.vue";
import UiField from "../ui/UiField.vue";
import UiIconButton from "../ui/UiIconButton.vue";
import UiInput from "../ui/UiInput.vue";
import UiSelect from "../ui/UiSelect.vue";
import UiSegmented from "../ui/UiSegmented.vue";
import UiSwitch from "../ui/UiSwitch.vue";

const props = defineProps<{
  open: boolean;
  tunnel?: TunnelProfile;
  providers: Provider[];
  defaultLocalUrl: string;
  saving?: boolean;
  uploading: boolean;
  uploadProgress: number;
  uploadFiles: (files: PendingStaticFile[]) => Promise<StaticSite>;
  webhookSettings: WebhookSettings;
  webhookEvents: WebhookEventTypeEntry[];
  webhookRevision: number;
  variables: VariableCatalogEntry[];
  loadWebhooks: (tunnelId: string) => Promise<Webhook[]>;
  createWebhook: (tunnelId: string, input: CreateWebhookInput) => Promise<Webhook>;
  updateWebhook: (
    tunnelId: string,
    webhookId: string,
    input: UpdateWebhookInput,
  ) => Promise<Webhook>;
  deleteWebhook: (tunnelId: string, webhookId: string) => Promise<void>;
  testWebhook: (
    tunnelId: string,
    webhookId: string,
    eventType: string,
  ) => Promise<WebhookDelivery>;
  loadWebhookDeliveries: (
    tunnelId: string,
    webhookId: string,
  ) => Promise<WebhookDelivery[]>;
  replayWebhookDelivery: (
    tunnelId: string,
    webhookId: string,
    deliveryId: string,
  ) => Promise<WebhookDelivery>;
  previewVariable: (input: VariablePreviewInput) => Promise<VariablePreviewResult>;
}>();

const emit = defineEmits<{
  close: [];
  save: [inputs: CreateTunnelInput[]];
  delete: [id: string];
  copy: [value: string, label?: string];
}>();

const form = reactive<CreateTunnelInput>(defaultTunnelInput(props.defaultLocalUrl, props.providers));
const advancedOpen = ref(false);
const pendingProviderId = ref("");
const panel = ref<HTMLElement>();
const fileInput = ref<HTMLInputElement>();
const folderInput = ref<HTMLInputElement>();
const stagedFiles = ref<PendingStaticFile[]>([]);
const uploadedSite = ref<StaticSite>();
const staticError = ref("");
const dragActive = ref(false);
const sourceMode = ref<"HOST" | "LOCAL" | "STATIC">("LOCAL");
const hostAddress = ref("");
const hostPorts = ref<number[]>([]);
const hostPortDraft = ref("");
const hostError = ref("");
let dragDepth = 0;
let previousFocus: HTMLElement | null = null;

const editing = computed(() => Boolean(props.tunnel));
const title = computed(() => (editing.value ? "编辑隧道" : "新建隧道"));
const description = computed(() =>
  sourceMode.value === "HOST"
    ? "一个主机地址下可创建多个端口入口，之后仍可在主面板继续增删。"
    : "本地目标与健康规则会随配置保存。",
);
const availableProviderIDs = computed(() => providerIDsFromProviders(props.providers));
const selectedProviderIDs = computed(() =>
  [...new Set(form.providerIds ?? [])].sort(
    (left, right) => availableProviderIDs.value.indexOf(left) - availableProviderIDs.value.indexOf(right),
  ),
);
const selectedProviders = computed(() =>
  selectedProviderIDs.value
    .map((providerId) => props.providers.find((provider) => provider.id === providerId))
    .filter((provider): provider is Provider => Boolean(provider)),
);
const unselectedProviderIDs = computed(() =>
  availableProviderIDs.value.filter((providerId) => !selectedProviderIDs.value.includes(providerId)),
);
const providerOptions = computed(() =>
  unselectedProviderIDs.value.map((providerId) => {
    const provider = props.providers.find((item) => item.id === providerId);
    return {
      value: providerId,
      label: providerNames[providerId],
      detail: provider?.coreMode === "BUILTIN" ? "内置核心" : "托管核心",
    };
  }),
);
const sourceItems = computed(() =>
  editing.value
    ? [
        { value: "LOCAL", label: "本地地址" },
        { value: "STATIC", label: "静态站点" },
      ]
    : [
        { value: "LOCAL", label: "本地地址" },
        { value: "HOST", label: "主机端口" },
        { value: "STATIC", label: "静态站点" },
      ],
);
const hostTarget = computed(() => hostTargetFromAddress(hostAddress.value));
const stagedHostPorts = computed(() => parsePortList(hostPortDraft.value).ports);
const previewHostPorts = computed(() => {
  const ports = [
    ...(hostTarget.value?.port ? [hostTarget.value.port] : []),
    ...hostPorts.value,
    ...stagedHostPorts.value,
  ];
  return [...new Set(ports)];
});
const existingSite = computed(() => {
  const site = props.tunnel?.staticSite;
  return site && site.id === form.staticSiteId ? site : undefined;
});
const activeSite = computed(() => uploadedSite.value ?? existingSite.value);
const visibleFiles = computed(() =>
  stagedFiles.value.length
    ? stagedFiles.value.map(({ path, size }) => ({ path, size }))
    : (activeSite.value?.files ?? []),
);
const stagedTotalSize = computed(() =>
  stagedFiles.value.reduce((total, file) => total + file.size, 0),
);
const sourceReady = computed(() => {
  if (sourceMode.value === "HOST") return Boolean(hostTarget.value);
  if (sourceMode.value === "LOCAL") return Boolean(form.localUrl.trim());
  if (stagedFiles.value.length) return false;
  return Boolean(form.staticSiteId && activeSite.value);
});
const canSave = computed(
  () =>
    Boolean(form.name.trim()) &&
    selectedProviderIDs.value.length > 0 &&
    sourceReady.value,
);
const saveLabel = computed(() => {
  if (props.saving) return "保存中…";
  if (props.uploading) return "等待上传完成";
  if (sourceMode.value !== "HOST") return "保存隧道";
  const count = previewHostPorts.value.length || 1;
  return count > 1 ? `创建 ${count} 条隧道` : "创建隧道";
});
const routeTargetLabel = computed(() =>
  sourceMode.value === "STATIC"
    ? "同一静态站点"
    : sourceMode.value === "HOST"
      ? "每个端口"
      : "同一地址",
);

watch(
  () => [props.open, props.tunnel, props.defaultLocalUrl] as const,
  async ([open]) => {
    if (!open) return;
    previousFocus = document.activeElement as HTMLElement | null;
    stagedFiles.value = [];
    uploadedSite.value = undefined;
    staticError.value = "";
    dragActive.value = false;
    dragDepth = 0;
    hostPortDraft.value = "";
    hostError.value = "";
    if (props.tunnel) {
      Object.assign(form, tunnelInputFromProfile(props.tunnel));
      sourceMode.value = form.sourceType === "STATIC" ? "STATIC" : "LOCAL";
      hostAddress.value = "";
      hostPorts.value = [];
    } else {
      const input = defaultTunnelInput(props.defaultLocalUrl, props.providers);
      Object.assign(form, { ...input, providerIds: [] });
      sourceMode.value = "LOCAL";
      const target = hostTargetFromAddress(props.defaultLocalUrl);
      hostAddress.value = target?.baseUrl ?? props.defaultLocalUrl;
      hostPorts.value = [];
    }
    pendingProviderId.value = unselectedProviderIDs.value[0] ?? "";
    await nextTick();
    panel.value?.querySelector<HTMLInputElement>("input")?.focus();
  },
  { immediate: true },
);

watch(sourceMode, (mode) => {
  form.sourceType = mode === "STATIC" ? "STATIC" : "LOCAL";
  staticError.value = "";
  hostError.value = "";
});

watch(
  () => unselectedProviderIDs.value,
  (providerIds) => {
    if (
      pendingProviderId.value &&
      providerIds.includes(pendingProviderId.value as ProviderId)
    ) {
      return;
    }
    pendingProviderId.value = providerIds[0] ?? "";
  },
  { immediate: true },
);

function close() {
  emit("close");
  window.setTimeout(() => previousFocus?.focus(), 0);
}

function submit() {
  const providerIds = selectedProviderIDs.value;
  if (!providerIds.length || !canSave.value || props.uploading) return;
  const baseInput: CreateTunnelInput = {
    ...form,
    name: form.name.trim(),
    sourceType: form.sourceType,
    localUrl: sourceMode.value === "LOCAL" ? form.localUrl.trim() : form.localUrl,
    staticSiteId: sourceMode.value === "STATIC" ? form.staticSiteId : undefined,
    providerId: providerIds[0]!,
    providerIds,
  };

  if (sourceMode.value === "HOST") {
    const target = hostTarget.value;
    const parsed = parsePortList(hostPortDraft.value);
    if (!target) {
      hostError.value = "请输入有效的主机地址，例如 localhost 或 https://192.168.1.20";
      return;
    }
    if (parsed.invalid.length) {
      hostError.value = `无法识别端口：${parsed.invalid.join("、")}`;
      return;
    }
    const ports = previewHostPorts.value;
    const inputs = (ports.length ? ports : [undefined]).map(
      (port): CreateTunnelInput => ({
        ...baseInput,
        name: ports.length > 1 ? hostTunnelName(baseInput.name, port) : baseInput.name,
        sourceType: "LOCAL",
        localUrl: localUrlForHost(target, port),
        staticSiteId: undefined,
      }),
    );
    emit("save", inputs);
    return;
  }

  emit("save", [baseInput]);
}

function addHostPorts() {
  const parsed = parsePortList(hostPortDraft.value);
  if (parsed.invalid.length) {
    hostError.value = `无法识别端口：${parsed.invalid.join("、")}`;
    return;
  }
  if (!parsed.ports.length) {
    hostError.value = "输入端口后再添加，例如 3000 或 3000, 5173";
    return;
  }
  hostPorts.value = [...new Set([...hostPorts.value, ...parsed.ports])];
  hostPortDraft.value = "";
  hostError.value = "";
}

function removeHostPort(port: number) {
  hostPorts.value = hostPorts.value.filter((item) => item !== port);
  hostError.value = "";
}

function addProvider() {
  const providerId = availableProviderIDs.value.find((id) => id === pendingProviderId.value);
  if (!providerId || selectedProviderIDs.value.includes(providerId)) return;
  const providerIds = availableProviderIDs.value.filter(
    (id) => selectedProviderIDs.value.includes(id) || id === providerId,
  );
  form.providerIds = providerIds;
  form.providerId = providerIds[0];
}

function removeProvider(providerId: ProviderId) {
  const providerIds = selectedProviderIDs.value.filter((id) => id !== providerId);
  form.providerIds = providerIds;
  if (providerIds[0]) {
    form.providerId = providerIds[0];
  }
}

function openFilePicker() {
  if (props.uploading) return;
  fileInput.value?.click();
}

function openFolderPicker() {
  if (props.uploading) return;
  folderInput.value?.click();
}

function onFileInput(event: Event) {
  const input = event.target as HTMLInputElement;
  const files = Array.from(input.files ?? []);
  input.value = "";
  stageFiles(pendingFilesFromFileList(files));
}

async function stageFiles(files: PendingStaticFile[]) {
  if (!files.length || props.uploading) return;
  if (!hasHTMLEntry(files)) {
    staticError.value = "静态站点至少需要一个 .html 或 .htm 入口文件";
    return;
  }
  try {
    stagedFiles.value = mergePendingFiles(stagedFiles.value, files);
    staticError.value = "";
  } catch (error) {
    staticError.value = error instanceof Error ? error.message : String(error);
  }
}

function onDragEnter(event: DragEvent) {
  if (!hasDraggedFiles(event) || props.uploading) return;
  event.preventDefault();
  dragDepth += 1;
  dragActive.value = true;
}

function onDragOver(event: DragEvent) {
  if (!hasDraggedFiles(event) || props.uploading) return;
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "copy";
}

function onDragLeave(event: DragEvent) {
  if (!hasDraggedFiles(event)) return;
  event.preventDefault();
  dragDepth = Math.max(0, dragDepth - 1);
  if (dragDepth === 0) dragActive.value = false;
}

async function onDrop(event: DragEvent) {
  if (props.uploading) return;
  event.preventDefault();
  dragDepth = 0;
  dragActive.value = false;
  if (!event.dataTransfer) return;
  try {
    await stageFiles(await pendingFilesFromDrop(event.dataTransfer));
  } catch (error) {
    staticError.value = error instanceof Error ? error.message : String(error);
  }
}

function onDropZoneKeydown(event: KeyboardEvent) {
  if (event.key !== "Enter" && event.key !== " ") return;
  event.preventDefault();
  openFilePicker();
}

function removeStagedFile(path: string) {
  stagedFiles.value = stagedFiles.value.filter((file) => file.path !== path);
  staticError.value = "";
}

function clearStagedFiles() {
  stagedFiles.value = [];
  staticError.value = "";
}

async function uploadStagedFiles() {
  if (!stagedFiles.value.length || props.uploading) return;
  if (!hasHTMLEntry(stagedFiles.value)) {
    staticError.value = "静态站点至少需要一个 .html 或 .htm 入口文件";
    return;
  }
  staticError.value = "";
  try {
    const site = await props.uploadFiles(stagedFiles.value);
    uploadedSite.value = site;
    form.staticSiteId = site.id;
    stagedFiles.value = [];
  } catch (error) {
    staticError.value = error instanceof Error ? error.message : String(error);
  }
}

function hasDraggedFiles(event: DragEvent) {
  return Array.from(event.dataTransfer?.types ?? []).includes("Files");
}
</script>

<template>
  <Teleport to="body">
    <Transition :css="false" @enter="enterSurface" @leave="leaveSurface">
      <div
        v-if="open"
        class="overlay overlay--drawer"
        @click.self="close"
        @keydown.esc="close"
        @keydown.tab="trapFocus($event, panel)"
      >
        <section
          ref="panel"
          class="drawer"
          data-motion-panel
          role="dialog"
          aria-modal="true"
          :aria-label="title"
        >
          <header class="drawer__header">
            <div>
              <h2>{{ title }}</h2>
              <p>{{ description }}</p>
            </div>
            <UiIconButton label="关闭" @click="close">
              <X :size="18" />
            </UiIconButton>
          </header>

          <form class="drawer__body" @submit.prevent="submit">
            <UiField
              label="名称"
              :hint="
                sourceMode === 'HOST'
                  ? '同一主机创建多个端口时，名称会自动追加端口号。'
                  : undefined
              "
            >
              <UiInput v-model="form.name" required placeholder="例如：设计预览" maxlength="80" />
            </UiField>

            <UiField
              label="创建方式"
              :hint="
                sourceMode === 'STATIC'
                  ? '上传 HTML 文件或整个站点文件夹，由 Apace 启动本地 Web 服务。'
                  : sourceMode === 'HOST'
                    ? '输入服务所在主机，可一次添加多个端口。'
                    : '下次打开会恢复最近使用的地址。'
              "
            >
              <UiSegmented
                v-model="sourceMode"
                :items="sourceItems"
                label="选择隧道创建方式"
                :class="{ 'tunnel-source-switch--three': sourceItems.length === 3 }"
              />
            </UiField>

            <section
              v-if="sourceMode === 'HOST'"
              class="host-source"
              aria-labelledby="host-source-label"
            >
              <div class="host-source__heading">
                <div>
                  <h3 id="host-source-label">服务主机</h3>
                  <p>未填写协议时使用 HTTP。创建后可在主面板继续快速增删端口。</p>
                </div>
                <span class="host-source__count">
                  {{ previewHostPorts.length || 1 }} 个入口
                </span>
              </div>

              <UiField label="主机地址">
                <UiInput
                  v-model="hostAddress"
                  required
                  :spellcheck="false"
                  placeholder="localhost、127.0.0.1 或 https://192.168.1.20"
                  @blur="
                    hostAddress.trim() && !hostTarget
                      ? (hostError = '请输入有效的主机地址，不要包含查询参数或登录信息')
                      : undefined
                  "
                />
              </UiField>

              <div class="host-port-builder">
                <div class="host-port-builder__heading">
                  <span>
                    <strong>端口</strong>
                    <small>可留空使用主机默认端口；支持逗号或空格分隔多个端口。</small>
                  </span>
                  <b>{{ hostPorts.length }} 个已添加</b>
                </div>
                <div class="host-port-builder__input">
                  <span aria-hidden="true">:</span>
                  <UiInput
                    v-model="hostPortDraft"
                    input-mode="numeric"
                    placeholder="3000, 5173, 8080"
                    aria-label="输入要创建隧道的端口"
                    @keydown.enter.prevent="addHostPorts"
                  />
                  <UiButton variant="secondary" @click="addHostPorts">
                    <Plus :size="15" aria-hidden="true" />
                    添加
                  </UiButton>
                </div>

                <div v-if="hostPorts.length" class="host-port-chips" aria-label="待创建端口">
                  <span v-for="port in hostPorts" :key="port" class="host-port-chip">
                    <span>{{ port }}</span>
                    <button
                      type="button"
                      :aria-label="`移除端口 ${port}`"
                      @click="removeHostPort(port)"
                    >
                      <X :size="13" />
                    </button>
                  </span>
                </div>

                <p v-if="hostError" class="host-source__error" role="alert">
                  {{ hostError }}
                </p>
              </div>

              <div v-if="hostTarget" class="host-source__preview">
                <span>
                  <small>分组主机</small>
                  <strong class="machine-value">{{ hostTarget.key }}</strong>
                </span>
                <span>
                  <small>创建结果</small>
                  <strong>
                    {{
                      previewHostPorts.length
                        ? previewHostPorts.map((port) => `:${port}`).join("、")
                        : "默认端口"
                    }}
                  </strong>
                </span>
              </div>
            </section>

            <UiField v-else-if="sourceMode === 'LOCAL'" label="本地穿透地址">
              <UiInput v-model="form.localUrl" required type="url" :spellcheck="false" />
            </UiField>

            <section
              v-else-if="sourceMode === 'STATIC'"
              class="static-source"
              aria-labelledby="static-source-label"
            >
              <div class="static-source__heading">
                <div>
                  <h3 id="static-source-label">静态站点文件</h3>
                  <p>最多 500 个文件，单文件 20 MiB，总计 100 MiB。</p>
                </div>
                <span
                  v-if="activeSite"
                  class="static-source__state"
                  :class="{ 'static-source__state--pending': uploadedSite }"
                >
                  {{ uploadedSite ? "待保存" : "已保存" }}
                </span>
              </div>

              <div
                class="static-drop"
                :class="{ 'static-drop--active': dragActive }"
                @dragenter="onDragEnter"
                @dragover="onDragOver"
                @dragleave="onDragLeave"
                @drop="onDrop"
              >
                <div
                  class="static-drop__signal"
                  role="button"
                  tabindex="0"
                  :aria-label="activeSite ? '选择替换的静态文件' : '选择静态文件'"
                  @click="openFilePicker"
                  @keydown="onDropZoneKeydown"
                >
                  <Upload :size="20" aria-hidden="true" />
                  <span>
                    <strong>{{ dragActive ? "释放以上传文件" : "拖入 HTML 或站点文件夹" }}</strong>
                    <small>也可选择文件，或保留当前目录结构选择整个文件夹。</small>
                  </span>
                </div>
                <div class="static-drop__actions">
                  <UiButton
                    size="compact"
                    variant="secondary"
                    :disabled="uploading"
                    @click="openFilePicker"
                  >
                    <FileText :size="15" aria-hidden="true" />
                    选择文件
                  </UiButton>
                  <UiButton
                    size="compact"
                    variant="secondary"
                    :disabled="uploading"
                    @click="openFolderPicker"
                  >
                    <FolderOpen :size="15" aria-hidden="true" />
                    选择文件夹
                  </UiButton>
                </div>
              </div>

              <input
                ref="fileInput"
                class="sr-only"
                type="file"
                multiple
                tabindex="-1"
                @change="onFileInput"
              />
              <input
                ref="folderInput"
                class="sr-only"
                type="file"
                multiple
                webkitdirectory
                tabindex="-1"
                @change="onFileInput"
              />

              <div v-if="activeSite" class="static-site-summary">
                <span>
                  <small>入口文件</small>
                  <code>{{ activeSite.entryPath }}</code>
                </span>
                <span>
                  <small>站点规模</small>
                  <strong>{{ activeSite.fileCount }} 个文件 · {{ formatFileSize(activeSite.totalSize) }}</strong>
                </span>
              </div>

              <div
                v-if="uploading"
                class="static-upload-meter"
                role="progressbar"
                aria-label="静态站点上传进度"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-valuenow="uploadProgress"
              >
                <div class="static-upload-meter__label">
                  <span>正在写入静态站点</span>
                  <b>{{ uploadProgress }}%</b>
                </div>
                <div class="static-upload-meter__track">
                  <i :style="{ width: `${uploadProgress}%` }"></i>
                </div>
              </div>

              <p v-if="staticError" class="static-error" role="alert">{{ staticError }}</p>

              <div v-if="visibleFiles.length" class="static-file-ledger">
                <div class="static-file-ledger__header">
                  <span>
                    {{ stagedFiles.length ? "待上传" : "站点文件" }}
                    <b>{{ visibleFiles.length }}</b>
                  </span>
                  <span v-if="stagedFiles.length">
                    {{ formatFileSize(stagedTotalSize) }}
                  </span>
                  <button
                    v-if="stagedFiles.length"
                    type="button"
                    class="static-file-ledger__clear"
                    :disabled="uploading"
                    @click="clearStagedFiles"
                  >
                    清空
                  </button>
                </div>
                <div class="static-file-ledger__scroll">
                  <div
                    v-for="file in visibleFiles"
                    :key="file.path"
                    class="static-file-row"
                  >
                    <FileText :size="14" aria-hidden="true" />
                    <code :title="file.path">{{ file.path }}</code>
                    <span>{{ formatFileSize(file.size) }}</span>
                    <UiIconButton
                      v-if="stagedFiles.length"
                      :label="`移除 ${file.path}`"
                      size="compact"
                      :disabled="uploading"
                      @click="removeStagedFile(file.path)"
                    >
                      <X :size="14" />
                    </UiIconButton>
                    <span v-else class="static-file-row__spacer" aria-hidden="true"></span>
                  </div>
                </div>
              </div>

              <div v-else-if="!activeSite" class="static-source__empty">
                尚未添加文件。选择或拖入包含 HTML 入口的站点后，可先预览文件清单再上传。
              </div>

              <div v-if="stagedFiles.length" class="static-upload-actions">
                <span>暂存文件尚未发布，保存隧道前需要先上传。</span>
                <UiButton
                  variant="secondary"
                  :disabled="uploading"
                  @click="uploadStagedFiles"
                >
                  <LoaderCircle v-if="uploading" class="spin" :size="15" aria-hidden="true" />
                  <Upload v-else :size="15" aria-hidden="true" />
                  {{ activeSite ? "上传替换站点" : "上传并创建站点" }}
                </UiButton>
              </div>
            </section>

            <fieldset class="provider-selection">
              <legend>服务商路由</legend>
              <div class="provider-add-line">
                <UiSelect
                  v-model="pendingProviderId"
                  :options="providerOptions"
                  :disabled="!providerOptions.length"
                  label="选择要添加的服务商"
                  :placeholder="providers.length ? '选择要添加的服务商' : '暂无可用服务商'"
                />
                <UiButton
                  variant="secondary"
                  :disabled="!pendingProviderId"
                  @click="addProvider"
                >
                  <Plus :size="15" aria-hidden="true" />
                  添加
                </UiButton>
              </div>

              <div v-if="selectedProviders.length" class="provider-added-list">
                <div
                  v-for="provider in selectedProviders"
                  :key="provider.id"
                  class="provider-added-row"
                >
                  <span class="provider-added-row__mark" aria-hidden="true">
                    {{ providerMarks[provider.id] }}
                  </span>
                  <span class="provider-added-row__copy">
                    <strong>{{ providerNames[provider.id] }}</strong>
                    <small>{{ provider.coreMode === "BUILTIN" ? "内置核心" : "托管核心" }}</small>
                  </span>
                  <UiIconButton
                    :label="`移除 ${providerNames[provider.id]}`"
                    size="compact"
                    @click="removeProvider(provider.id)"
                  >
                    <X :size="15" />
                  </UiIconButton>
                </div>
              </div>
              <div v-else class="provider-selection__empty">
                选择服务商并添加。每条服务商路由都会生成独立入口。
              </div>
              <small>
                {{
                  selectedProviderIDs.length
                    ? `已添加 ${selectedProviderIDs.length} 条路由，保存后${routeTargetLabel}会创建对应入口`
                    : "至少添加一条服务商路由后才能保存"
                }}
              </small>
            </fieldset>

            <div class="switch-row">
              <span>
                <strong>自动启动</strong>
                <small>应用打开后启动此隧道。</small>
              </span>
              <UiSwitch v-model="form.autoStart" label="自动启动隧道" />
            </div>

            <div class="field-grid">
              <UiField label="健康路径">
                <UiInput v-model="form.healthPath" required :spellcheck="false" />
              </UiField>
              <UiField label="检查间隔（秒）">
                <UiInput
                  v-model.number="form.healthIntervalSeconds"
                  required
                  type="number"
                  min="5"
                  max="3600"
                />
              </UiField>
            </div>

            <UiButton
              variant="text"
              class="advanced-toggle"
              :aria-expanded="advancedOpen"
              @click="advancedOpen = !advancedOpen"
            >
              <ChevronDown :size="16" :class="{ 'rotate-180': advancedOpen }" aria-hidden="true" />
              <span>高级健康规则</span>
            </UiButton>

            <Transition name="reveal">
              <div v-if="advancedOpen" class="advanced-panel">
                <div class="field-grid">
                  <UiField label="最小状态码">
                    <UiInput
                      v-model.number="form.expectedStatusMin"
                      type="number"
                      min="100"
                      max="599"
                    />
                  </UiField>
                  <UiField label="最大状态码">
                    <UiInput
                      v-model.number="form.expectedStatusMax"
                      type="number"
                      min="100"
                      max="599"
                    />
                  </UiField>
                </div>
                <p>连续三次公网失败时会标记为降级，不会自动更换链接。</p>
              </div>
            </Transition>

            <TunnelWebhookSettings
              v-if="tunnel"
              :tunnel-id="tunnel.id"
              :settings="webhookSettings"
              :events="webhookEvents"
              :variables="variables"
              :revision="webhookRevision"
              :load="loadWebhooks"
              :create="createWebhook"
              :update="updateWebhook"
              :remove="deleteWebhook"
              :test="testWebhook"
              :load-deliveries="loadWebhookDeliveries"
              :replay="replayWebhookDelivery"
              :preview="previewVariable"
              @copy="(value, label) => emit('copy', value, label)"
            />
          </form>

          <footer class="drawer__footer">
            <UiButton
              v-if="tunnel"
              variant="danger"
              @click="emit('delete', tunnel.id)"
            >
              <Trash2 :size="16" aria-hidden="true" />
              删除
            </UiButton>
            <span v-else></span>
            <div class="drawer__footer-actions button-group">
              <UiButton variant="secondary" @click="close">取消</UiButton>
              <UiButton
                variant="primary"
                :disabled="saving || uploading || !canSave"
                @click="submit"
              >
                {{ saveLabel }}
              </UiButton>
            </div>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
