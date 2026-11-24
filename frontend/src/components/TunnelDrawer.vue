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
  save: [input: CreateTunnelInput];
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
let dragDepth = 0;
let previousFocus: HTMLElement | null = null;

const editing = computed(() => Boolean(props.tunnel));
const title = computed(() => (editing.value ? "编辑隧道" : "新建隧道"));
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
const sourceItems = [
  { value: "LOCAL", label: "本地地址" },
  { value: "STATIC", label: "静态站点" },
];
const sourceMode = computed({
  get: () => form.sourceType,
  set: (value: string) => {
    if (value === "LOCAL" || value === "STATIC") {
      form.sourceType = value;
      staticError.value = "";
    }
  },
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
const routeTargetLabel = computed(() =>
  sourceMode.value === "STATIC" ? "同一静态站点" : "同一地址",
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
    if (props.tunnel) {
      Object.assign(form, tunnelInputFromProfile(props.tunnel));
    } else {
      const input = defaultTunnelInput(props.defaultLocalUrl, props.providers);
      Object.assign(form, { ...input, providerIds: [] });
    }
    pendingProviderId.value = unselectedProviderIDs.value[0] ?? "";
    await nextTick();
    panel.value?.querySelector<HTMLInputElement>("input")?.focus();
  },
  { immediate: true },
);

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
  emit("save", {
    ...form,
    name: form.name.trim(),
    sourceType: form.sourceType,
    localUrl: sourceMode.value === "LOCAL" ? form.localUrl.trim() : form.localUrl,
    staticSiteId: sourceMode.value === "STATIC" ? form.staticSiteId : undefined,
    providerId: providerIds[0],
    providerIds,
  });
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
              <p>本地目标与健康规则会随配置保存。</p>
            </div>
            <UiIconButton label="关闭" @click="close">
              <X :size="18" />
            </UiIconButton>
          </header>

          <form class="drawer__body" @submit.prevent="submit">
            <UiField label="名称">
              <UiInput v-model="form.name" required placeholder="例如：设计预览" maxlength="80" />
            </UiField>

            <UiField
              label="穿透来源"
              :hint="
                sourceMode === 'STATIC'
                  ? '上传 HTML 文件或整个站点文件夹，由 Apace 启动本地 Web 服务。'
                  : '下次打开会恢复最近使用的地址。'
              "
            >
              <UiSegmented v-model="sourceMode" :items="sourceItems" label="选择穿透来源" />
            </UiField>

            <UiField v-if="sourceMode === 'LOCAL'" label="本地穿透地址">
              <UiInput v-model="form.localUrl" required type="url" :spellcheck="false" />
            </UiField>

            <section v-else class="static-source" aria-labelledby="static-source-label">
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
            <div class="drawer__footer-actions">
              <UiButton variant="secondary" @click="close">取消</UiButton>
              <UiButton
                variant="primary"
                :disabled="saving || uploading || !canSave"
                @click="submit"
              >
                {{ saving ? "保存中…" : uploading ? "等待上传完成" : "保存隧道" }}
              </UiButton>
            </div>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
