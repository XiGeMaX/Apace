<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { localizedErrorMessage } from "../lib/errors";
import {
  ChevronDown,
  CircleCheck,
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
  closed: [];
  save: [inputs: CreateTunnelInput[]];
  delete: [id: string];
  copy: [value: string, label?: string];
}>();
const { t } = useI18n();

const form = reactive<CreateTunnelInput>(defaultTunnelInput(props.defaultLocalUrl, props.providers));
const advancedOpen = ref(false);
const pendingProviderId = ref("");
const panel = ref<HTMLElement>();
const providerSelection = ref<HTMLFieldSetElement>();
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

const editing = computed(() => Boolean(props.tunnel));
const title = computed(() =>
  editing.value
    ? t("tunnels.drawer.editTitle")
    : t("tunnels.drawer.createTitle"),
);
const description = computed(() =>
  sourceMode.value === "HOST"
    ? t("tunnels.drawer.hostDescription")
    : t("tunnels.drawer.defaultDescription"),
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
const hasEnabledSelectedProvider = computed(() =>
  selectedProviders.value.some((provider) => provider.isEnabled !== false),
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
      detail:
        provider?.coreMode === "BUILTIN"
          ? t("providers.builtinCore")
          : t("providers.managedCore"),
    };
  }),
);
const sourceItems = computed(() =>
  editing.value
    ? [
        { value: "LOCAL", label: t("tunnels.drawer.localTarget") },
        { value: "STATIC", label: t("tunnels.drawer.staticFiles") },
      ]
    : [
        { value: "LOCAL", label: t("tunnels.drawer.localTarget") },
        { value: "HOST", label: t("tunnels.drawer.serviceHost") },
        { value: "STATIC", label: t("tunnels.drawer.staticFiles") },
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
    hasEnabledSelectedProvider.value &&
    sourceReady.value,
);
const saveLabel = computed(() => {
  if (props.saving) return t("tunnels.drawer.saving");
  if (props.uploading) return t("tunnels.drawer.waitingUpload");
  if (sourceMode.value !== "HOST") return t("tunnels.drawer.saveTunnel");
  const count = previewHostPorts.value.length || 1;
  return count > 1
    ? t("tunnels.drawer.createCount", { count })
    : t("tunnels.drawer.createTunnel");
});
const routeTargetLabel = computed(() =>
  sourceMode.value === "STATIC"
    ? t("tunnels.drawer.routeTargetStatic")
    : sourceMode.value === "HOST"
      ? t("tunnels.drawer.routeTargetHost")
      : t("tunnels.drawer.routeTargetLocal"),
);

watch(
  () => [props.open, props.tunnel, props.defaultLocalUrl] as const,
  async ([open]) => {
    if (!open) return;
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
      hostError.value = t("tunnels.drawer.invalidHostExample");
      return;
    }
    if (parsed.invalid.length) {
      hostError.value = t("tunnels.invalidPorts", {
        ports: parsed.invalid.join(", "),
      });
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
    hostError.value = t("tunnels.invalidPorts", {
      ports: parsed.invalid.join(", "),
    });
    return;
  }
  if (!parsed.ports.length) {
    hostError.value = t("tunnels.drawer.addPortsFirst");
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
    staticError.value = t("tunnels.drawer.staticEntryRequired");
    return;
  }
  try {
    stagedFiles.value = mergePendingFiles(stagedFiles.value, files);
    staticError.value = "";
    await uploadStagedFiles(true);
  } catch (error) {
    staticError.value = localizedErrorMessage(error);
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
    staticError.value = localizedErrorMessage(error);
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

async function uploadStagedFiles(focusProvider = false) {
  if (!stagedFiles.value.length || props.uploading) return;
  if (!hasHTMLEntry(stagedFiles.value)) {
    staticError.value = t("tunnels.drawer.staticEntryRequired");
    return;
  }
  staticError.value = "";
  try {
    const site = await props.uploadFiles(stagedFiles.value);
    uploadedSite.value = site;
    form.staticSiteId = site.id;
    stagedFiles.value = [];
    if (focusProvider && sourceMode.value === "STATIC") {
      await nextTick();
      providerSelection.value?.scrollIntoView({
        behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
          ? "auto"
          : "smooth",
        block: "start",
      });
      providerSelection.value
        ?.querySelector<HTMLButtonElement>(".ui-select__trigger")
        ?.focus({ preventScroll: true });
    }
  } catch (error) {
    staticError.value = localizedErrorMessage(error);
  }
}

function hasDraggedFiles(event: DragEvent) {
  return Array.from(event.dataTransfer?.types ?? []).includes("Files");
}
</script>

<template>
  <Teleport to="body">
    <Transition
      :css="false"
      @enter="enterSurface"
      @leave="leaveSurface"
      @after-leave="emit('closed')"
    >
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
            <UiIconButton :label="$t('common.close')" @click="close">
              <X :size="18" />
            </UiIconButton>
          </header>

          <form class="drawer__body" @submit.prevent="submit">
            <UiField
              :label="$t('tunnels.drawer.name')"
              :hint="
                sourceMode === 'HOST'
                  ? $t('tunnels.drawer.hostNameHint')
                  : undefined
              "
            >
              <UiInput
                v-model="form.name"
                required
                :placeholder="$t('tunnels.drawer.namePlaceholder')"
                maxlength="80"
              />
            </UiField>

            <UiField
              :label="$t('tunnels.drawer.creationMode')"
              :hint="
                sourceMode === 'STATIC'
                  ? $t('tunnels.drawer.staticModeHint')
                  : sourceMode === 'HOST'
                    ? $t('tunnels.drawer.hostModeHint')
                    : $t('tunnels.drawer.localModeHint')
              "
            >
              <UiSegmented
                v-model="sourceMode"
                :items="sourceItems"
                :label="$t('tunnels.drawer.creationModeLabel')"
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
                  <h3 id="host-source-label">{{ $t("tunnels.drawer.serviceHost") }}</h3>
                  <p>{{ $t("tunnels.drawer.serviceHostBody") }}</p>
                </div>
                <span class="host-source__count">
                  {{ $t("tunnels.drawer.entryCount", { count: previewHostPorts.length || 1 }) }}
                </span>
              </div>

              <UiField :label="$t('tunnels.drawer.hostAddress')">
                <UiInput
                  v-model="hostAddress"
                  required
                  :spellcheck="false"
                  :placeholder="$t('tunnels.drawer.hostPlaceholder')"
                  @blur="
                    hostAddress.trim() && !hostTarget
                      ? (hostError = $t('tunnels.drawer.invalidHost'))
                      : undefined
                  "
                />
              </UiField>

              <div class="host-port-builder">
                <div class="host-port-builder__heading">
                  <span>
                    <strong>{{ $t("tunnels.drawer.ports") }}</strong>
                    <small>{{ $t("tunnels.drawer.portsHint") }}</small>
                  </span>
                  <b>{{ $t("tunnels.drawer.portsAdded", { count: hostPorts.length }) }}</b>
                </div>
                <div class="host-port-builder__input">
                  <span aria-hidden="true">:</span>
                  <UiInput
                    v-model="hostPortDraft"
                    input-mode="numeric"
                    placeholder="3000, 5173, 8080"
                    :aria-label="$t('tunnels.drawer.portsInputLabel')"
                    @keydown.enter.prevent="addHostPorts"
                  />
                  <UiButton variant="secondary" @click="addHostPorts">
                    <Plus :size="15" aria-hidden="true" />
                    {{ $t("common.add") }}
                  </UiButton>
                </div>

                <div
                  v-if="hostPorts.length"
                  class="host-port-chips"
                  :aria-label="$t('tunnels.drawer.pendingPorts')"
                >
                  <span v-for="port in hostPorts" :key="port" class="host-port-chip">
                    <span>{{ port }}</span>
                    <button
                      type="button"
                      :aria-label="$t('tunnels.drawer.removePort', { port })"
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
                  <small>{{ $t("tunnels.drawer.groupedHost") }}</small>
                  <strong class="machine-value">{{ hostTarget.key }}</strong>
                </span>
                <span>
                  <small>{{ $t("tunnels.drawer.creationResult") }}</small>
                  <strong>
                    {{
                      previewHostPorts.length
                        ? previewHostPorts.map((port) => `:${port}`).join(", ")
                        : $t("tunnels.entry.defaultPort")
                    }}
                  </strong>
                </span>
              </div>
            </section>

            <UiField
              v-else-if="sourceMode === 'LOCAL'"
              :label="$t('tunnels.drawer.localTarget')"
            >
              <UiInput v-model="form.localUrl" required type="url" :spellcheck="false" />
            </UiField>

            <section
              v-else-if="sourceMode === 'STATIC'"
              class="static-source"
              aria-labelledby="static-source-label"
            >
              <div class="static-source__heading">
                <div>
                  <h3 id="static-source-label">{{ $t("tunnels.drawer.staticFiles") }}</h3>
                  <p>{{ $t("tunnels.drawer.staticLimits") }}</p>
                </div>
                <span
                  v-if="activeSite"
                  class="static-source__state"
                  :class="{ 'static-source__state--pending': uploadedSite }"
                >
                  {{ uploadedSite ? $t("tunnels.drawer.pendingSave") : $t("tunnels.drawer.saved") }}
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
                  :aria-label="
                    activeSite
                      ? $t('tunnels.drawer.chooseReplacementFiles')
                      : $t('tunnels.drawer.chooseStaticFiles')
                  "
                  @click="openFilePicker"
                  @keydown="onDropZoneKeydown"
                >
                  <Upload :size="20" aria-hidden="true" />
                  <span>
                    <strong>
                      {{
                        dragActive
                          ? $t("tunnels.drawer.dropActive")
                          : $t("tunnels.drawer.dropIdle")
                      }}
                    </strong>
                    <small>{{ $t("tunnels.drawer.dropHint") }}</small>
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
                    {{ $t("tunnels.drawer.chooseFiles") }}
                  </UiButton>
                  <UiButton
                    size="compact"
                    variant="secondary"
                    :disabled="uploading"
                    @click="openFolderPicker"
                  >
                    <FolderOpen :size="15" aria-hidden="true" />
                    {{ $t("tunnels.drawer.chooseFolder") }}
                  </UiButton>
                </div>
              </div>

              <input
                ref="fileInput"
                class="sr-only"
                type="file"
                multiple
                :aria-label="$t('tunnels.drawer.chooseFiles')"
                tabindex="-1"
                @change="onFileInput"
              />
              <input
                ref="folderInput"
                class="sr-only"
                type="file"
                multiple
                webkitdirectory
                :aria-label="$t('tunnels.drawer.chooseFolder')"
                tabindex="-1"
                @change="onFileInput"
              />

              <div v-if="activeSite" class="static-site-summary">
                <span>
                  <small>{{ $t("tunnels.drawer.entryFile") }}</small>
                  <code>{{ activeSite.entryPath }}</code>
                </span>
                <span>
                  <small>{{ $t("tunnels.drawer.siteSize") }}</small>
                  <strong>
                    {{
                      $t("tunnels.drawer.siteFileCount", {
                        count: activeSite.fileCount,
                        size: formatFileSize(activeSite.totalSize),
                      })
                    }}
                  </strong>
                </span>
              </div>

              <div
                v-if="uploadedSite && !stagedFiles.length"
                class="static-upload-ready"
                role="status"
              >
                <CircleCheck :size="16" aria-hidden="true" />
                <span>{{ $t("tunnels.drawer.uploadedReady") }}</span>
              </div>

              <div
                v-if="uploading"
                class="static-upload-meter"
                role="progressbar"
                :aria-label="$t('tunnels.drawer.uploadProgress')"
                aria-valuemin="0"
                aria-valuemax="100"
                :aria-valuenow="uploadProgress"
              >
                <div class="static-upload-meter__label">
                  <span>{{ $t("tunnels.drawer.writingStaticSite") }}</span>
                  <b>{{ uploadProgress }}%</b>
                </div>
                <div class="static-upload-meter__track">
                  <i :style="{ width: `${uploadProgress}%` }"></i>
                </div>
              </div>

              <p v-if="staticError" class="static-error" role="alert">{{ staticError }}</p>

              <div v-if="stagedFiles.length" class="static-upload-actions">
                <span>{{ $t("tunnels.drawer.unpublishedHint") }}</span>
                <UiButton
                  variant="secondary"
                  :disabled="uploading"
                  @click="uploadStagedFiles()"
                >
                  <LoaderCircle v-if="uploading" class="spin" :size="15" aria-hidden="true" />
                  <Upload v-else :size="15" aria-hidden="true" />
                  {{
                    staticError
                      ? $t("tunnels.drawer.retryUpload")
                      : activeSite
                        ? $t("tunnels.drawer.uploadReplacement")
                        : $t("tunnels.drawer.uploadCreateSite")
                  }}
                </UiButton>
              </div>

              <div v-if="visibleFiles.length" class="static-file-ledger">
                <div class="static-file-ledger__header">
                  <span>
                    {{
                      stagedFiles.length
                        ? $t("tunnels.drawer.pendingUpload")
                        : $t("tunnels.drawer.siteFiles")
                    }}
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
                    {{ $t("tunnels.drawer.clear") }}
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
                      :label="$t('tunnels.drawer.removeFile', { path: file.path })"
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
                {{ $t("tunnels.drawer.emptyStatic") }}
              </div>
            </section>

            <fieldset ref="providerSelection" class="provider-selection">
              <legend>{{ $t("tunnels.drawer.providerRoutes") }}</legend>
              <div class="provider-add-line">
                <UiSelect
                  v-model="pendingProviderId"
                  :options="providerOptions"
                  :disabled="!providerOptions.length"
                  :label="$t('tunnels.drawer.chooseProvider')"
                  :placeholder="
                    availableProviderIDs.length
                      ? $t('tunnels.drawer.chooseProvider')
                      : providers.length
                        ? $t('tunnels.drawer.allProvidersDisabled')
                        : $t('tunnels.drawer.noProviders')
                  "
                />
                <UiButton
                  variant="secondary"
                  :disabled="!pendingProviderId"
                  @click="addProvider"
                >
                  <Plus :size="15" aria-hidden="true" />
                  {{ $t("common.add") }}
                </UiButton>
              </div>

              <div v-if="selectedProviders.length" class="provider-added-list">
                <div
                  v-for="provider in selectedProviders"
                  :key="provider.id"
                  class="provider-added-row"
                  :class="{ 'provider-added-row--disabled': provider.isEnabled === false }"
                >
                  <span class="provider-added-row__mark" aria-hidden="true">
                    {{ providerMarks[provider.id] }}
                  </span>
                  <span class="provider-added-row__copy">
                    <strong>{{ providerNames[provider.id] }}</strong>
                    <small>
                      {{
                        provider.isEnabled === false
                          ? $t("tunnels.drawer.providerDisabled")
                          : provider.coreMode === "BUILTIN"
                            ? $t("providers.builtinCore")
                            : $t("providers.managedCore")
                      }}
                    </small>
                  </span>
                  <UiIconButton
                    :label="$t('tunnels.drawer.removeProvider', { provider: providerNames[provider.id] })"
                    size="compact"
                    @click="removeProvider(provider.id)"
                  >
                    <X :size="15" />
                  </UiIconButton>
                </div>
              </div>
              <div v-else class="provider-selection__empty">
                {{
                  providers.length && !availableProviderIDs.length
                    ? $t("tunnels.drawer.allProvidersDisabled")
                    : $t("tunnels.drawer.providerEmpty")
                }}
              </div>
              <small>
                {{
                  selectedProviderIDs.length
                    ? $t("tunnels.drawer.routesAdded", {
                        count: selectedProviderIDs.length,
                        target: routeTargetLabel,
                      })
                    : $t("tunnels.drawer.routeRequired")
                }}
              </small>
            </fieldset>

            <div class="switch-row">
              <span>
                <strong>{{ $t("tunnels.drawer.autoStart") }}</strong>
                <small>{{ $t("tunnels.drawer.autoStartHint") }}</small>
              </span>
              <UiSwitch
                v-model="form.autoStart"
                :label="$t('tunnels.drawer.autoStartLabel')"
              />
            </div>

            <div class="field-grid">
              <UiField :label="$t('tunnels.drawer.healthPath')">
                <UiInput v-model="form.healthPath" required :spellcheck="false" />
              </UiField>
              <UiField :label="$t('tunnels.drawer.healthInterval')">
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
              <span>{{ $t("tunnels.drawer.advancedHealth") }}</span>
            </UiButton>

            <Transition name="reveal">
              <div v-if="advancedOpen" class="advanced-panel">
                <div class="field-grid">
                  <UiField :label="$t('tunnels.drawer.minStatus')">
                    <UiInput
                      v-model.number="form.expectedStatusMin"
                      type="number"
                      min="100"
                      max="599"
                    />
                  </UiField>
                  <UiField :label="$t('tunnels.drawer.maxStatus')">
                    <UiInput
                      v-model.number="form.expectedStatusMax"
                      type="number"
                      min="100"
                      max="599"
                    />
                  </UiField>
                </div>
                <p>{{ $t("tunnels.drawer.advancedHint") }}</p>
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
              {{ $t("common.delete") }}
            </UiButton>
            <span v-else></span>
            <div class="drawer__footer-actions button-group">
              <UiButton variant="secondary" @click="close">{{ $t("common.cancel") }}</UiButton>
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
