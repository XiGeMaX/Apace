<script setup lang="ts">
import {
  Braces,
  ChevronDown,
  Clock3,
  Copy,
  KeyRound,
  LoaderCircle,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Send,
  ShieldCheck,
  Trash2,
  Webhook as WebhookIcon,
  X,
} from "lucide-vue-next";
import { computed, reactive, ref, watch } from "vue";
import { relativeTime } from "../lib/format";
import type {
  CreateWebhookInput,
  UpdateWebhookInput,
  VariableCatalogEntry,
  VariablePreviewInput,
  VariablePreviewResult,
  Webhook,
  WebhookDelivery,
  WebhookEventTypeEntry,
  WebhookSettings,
  WebhookState,
} from "../types";
import UiButton from "../ui/UiButton.vue";
import UiConfirmDialog from "../ui/UiConfirmDialog.vue";
import UiField from "../ui/UiField.vue";
import UiIconButton from "../ui/UiIconButton.vue";
import UiInput from "../ui/UiInput.vue";
import UiSelect from "../ui/UiSelect.vue";
import UiSwitch from "../ui/UiSwitch.vue";

const props = defineProps<{
  tunnelId: string;
  settings: WebhookSettings;
  events: WebhookEventTypeEntry[];
  variables: VariableCatalogEntry[];
  revision: number;
  load: (tunnelId: string) => Promise<Webhook[]>;
  create: (tunnelId: string, input: CreateWebhookInput) => Promise<Webhook>;
  update: (
    tunnelId: string,
    webhookId: string,
    input: UpdateWebhookInput,
  ) => Promise<Webhook>;
  remove: (tunnelId: string, webhookId: string) => Promise<void>;
  test: (tunnelId: string, webhookId: string, eventType: string) => Promise<WebhookDelivery>;
  loadDeliveries: (tunnelId: string, webhookId: string) => Promise<WebhookDelivery[]>;
  replay: (
    tunnelId: string,
    webhookId: string,
    deliveryId: string,
  ) => Promise<WebhookDelivery>;
  preview: (input: VariablePreviewInput) => Promise<VariablePreviewResult>;
}>();

const emit = defineEmits<{
  copy: [value: string, label?: string];
}>();

interface HeaderRow {
  name: string;
  value: string;
}

const webhooks = ref<Webhook[]>([]);
const loading = ref(false);
const error = ref("");
const editingId = ref("");
const editorOpen = ref(false);
const saving = ref(false);
const testingId = ref("");
const deliveriesFor = ref("");
const deliveries = ref<WebhookDelivery[]>([]);
const deliveryLoading = ref(false);
const replayingId = ref("");
const revealedSecret = ref<{ name: string; secret: string }>();
const pendingDelete = ref<Webhook>();
const deleting = ref(false);
const urlVariable = ref("");
const bodyVariable = ref("");
const testEvent = ref<Record<string, string>>({});
const draft = reactive({
  name: "",
  state: "ACTIVE" as WebhookState,
  urlTemplate: "",
  bodyTemplate: "",
  allowPrivateTargets: false,
  signingSecret: "",
  version: 0,
});
const selectedEvents = ref<string[]>([]);
const headerRows = ref<HeaderRow[]>([]);
let loadSession = 0;

const variableOptions = computed(() =>
  props.variables.map((variable) => ({
    value: variable.token,
    label: variable.token,
    detail: `${variable.category} · ${variable.description}`,
  })),
);
const allRuntimeEvents = computed(() =>
  props.events.filter((event) => event.type !== "webhook.test.requested"),
);
const editorTitle = computed(() =>
  editingId.value ? "编辑 Webhook" : "添加 Webhook",
);
const currentDeliveries = computed(() =>
  deliveries.value.filter((delivery) => delivery.webhookId === deliveriesFor.value),
);

watch(
  () => [props.tunnelId, props.revision] as const,
  async ([tunnelId]) => {
    if (!tunnelId) {
      webhooks.value = [];
      return;
    }
    await reload(tunnelId);
    if (deliveriesFor.value) {
      await reloadDeliveries(deliveriesFor.value);
    }
  },
  { immediate: true },
);

watch(
  () => props.tunnelId,
  () => {
    editorOpen.value = false;
    editingId.value = "";
    deliveriesFor.value = "";
    deliveries.value = [];
    revealedSecret.value = undefined;
    pendingDelete.value = undefined;
  },
);

async function reload(tunnelId = props.tunnelId) {
  if (!tunnelId) return;
  const session = ++loadSession;
  loading.value = true;
  error.value = "";
  try {
    const loaded = await props.load(tunnelId);
    if (session === loadSession) {
      webhooks.value = loaded;
      for (const webhook of loaded) {
        testEvent.value[webhook.id] ??= "webhook.test.requested";
      }
    }
  } catch (loadError) {
    if (session === loadSession) {
      error.value = loadError instanceof Error ? loadError.message : String(loadError);
    }
  } finally {
    if (session === loadSession) loading.value = false;
  }
}

function startCreate() {
  editingId.value = "";
  draft.name = "";
  draft.state = "ACTIVE";
  draft.urlTemplate = "https://hooks.example.com/apace?tunnel={tunnel.name}";
  draft.bodyTemplate =
    '{{\n  "event": "{event.type}",\n  "tunnel": "{tunnel.name}",\n  "url": "{tunnel.url}",\n  "status": "{tunnel.result.status}",\n  "health": "{health.state}",\n  "occurredAt": "{event.occurred_at}"\n}}';
  draft.allowPrivateTargets = false;
  draft.signingSecret = "";
  draft.version = 0;
  selectedEvents.value = allRuntimeEvents.value.map((event) => event.type);
  headerRows.value = [];
  urlVariable.value = "";
  bodyVariable.value = "";
  editorOpen.value = true;
}

function editWebhook(webhook: Webhook) {
  editingId.value = webhook.id;
  draft.name = webhook.name;
  draft.state = webhook.state === "DISABLED" ? "ACTIVE" : webhook.state;
  draft.urlTemplate = webhook.urlTemplate;
  draft.bodyTemplate = webhook.bodyTemplate ?? "";
  draft.allowPrivateTargets = webhook.allowPrivateTargets;
  draft.signingSecret = "";
  draft.version = webhook.version;
  selectedEvents.value = [...webhook.eventTypes];
  headerRows.value = Object.entries(webhook.headers ?? {}).map(([name, value]) => ({
    name,
    value,
  }));
  urlVariable.value = "";
  bodyVariable.value = "";
  editorOpen.value = true;
}

function closeEditor() {
  editorOpen.value = false;
  editingId.value = "";
  error.value = "";
}

function toggleEvent(eventType: string) {
  selectedEvents.value = selectedEvents.value.includes(eventType)
    ? selectedEvents.value.filter((candidate) => candidate !== eventType)
    : [...selectedEvents.value, eventType];
}

function addHeader() {
  headerRows.value = [...headerRows.value, { name: "", value: "" }];
}

function removeHeader(index: number) {
  headerRows.value = headerRows.value.filter((_, current) => current !== index);
}

function insertVariable(target: "url" | "body") {
  const token = target === "url" ? urlVariable.value : bodyVariable.value;
  if (!token) return;
  if (target === "url") {
    draft.urlTemplate += token;
    urlVariable.value = "";
    return;
  }
  draft.bodyTemplate += token;
  bodyVariable.value = "";
}

function rotateSecret() {
  const random = crypto.getRandomValues(new Uint8Array(32));
  draft.signingSecret = `whsec_${base64URL(random)}`;
}

function headersInput(): Record<string, string> | undefined {
  const headers: Record<string, string> = {};
  for (const row of headerRows.value) {
    const name = row.name.trim();
    if (!name && !row.value) continue;
    if (!name) throw new Error("HTTP Header 名称不能为空");
    if (headers[name]) throw new Error(`HTTP Header ${name} 重复`);
    headers[name] = row.value;
  }
  return Object.keys(headers).length ? headers : undefined;
}

async function save() {
  if (saving.value) return;
  error.value = "";
  if (!draft.name.trim()) {
    error.value = "请输入 Webhook 名称";
    return;
  }
  if (!draft.urlTemplate.trim()) {
    error.value = "请输入 URL 模板";
    return;
  }
  if (!selectedEvents.value.length) {
    error.value = "至少选择一个事件";
    return;
  }
  saving.value = true;
  try {
    let headers: Record<string, string> | undefined;
    try {
      headers = headersInput();
    } catch (headerError) {
      error.value =
        headerError instanceof Error ? headerError.message : String(headerError);
      return;
    }
    if (editingId.value) {
      const updated = await props.update(props.tunnelId, editingId.value, {
        name: draft.name.trim(),
        state: draft.state,
        urlTemplate: draft.urlTemplate.trim(),
        bodyTemplate: draft.bodyTemplate,
        headers,
        eventTypes: selectedEvents.value,
        allowPrivateTargets: draft.allowPrivateTargets,
        signingSecret: draft.signingSecret || undefined,
        version: draft.version,
      });
      if (updated.signingSecret) revealSecret(updated);
    } else {
      const created = await props.create(props.tunnelId, {
        name: draft.name.trim(),
        urlTemplate: draft.urlTemplate.trim(),
        bodyTemplate: draft.bodyTemplate,
        headers,
        eventTypes: selectedEvents.value,
        allowPrivateTargets: draft.allowPrivateTargets,
      });
      revealSecret(created);
    }
    closeEditor();
    await reload();
  } catch (saveError) {
    error.value = saveError instanceof Error ? saveError.message : String(saveError);
  } finally {
    saving.value = false;
  }
}

function revealSecret(webhook: Webhook) {
  if (!webhook.signingSecret) return;
  revealedSecret.value = { name: webhook.name, secret: webhook.signingSecret };
}

async function toggleState(webhook: Webhook) {
  const state: WebhookState = webhook.state === "ACTIVE" ? "PAUSED" : "ACTIVE";
  try {
    await props.update(props.tunnelId, webhook.id, { state, version: webhook.version });
    await reload();
  } catch (toggleError) {
    error.value = toggleError instanceof Error ? toggleError.message : String(toggleError);
  }
}

function deleteWebhook(webhook: Webhook) {
  pendingDelete.value = webhook;
}

function cancelDeleteWebhook() {
  if (deleting.value) return;
  pendingDelete.value = undefined;
}

async function confirmDeleteWebhook() {
  const webhook = pendingDelete.value;
  if (!webhook || deleting.value) return;
  deleting.value = true;
  try {
    await props.remove(props.tunnelId, webhook.id);
    if (deliveriesFor.value === webhook.id) deliveriesFor.value = "";
    if (editingId.value === webhook.id) closeEditor();
    await reload();
    pendingDelete.value = undefined;
  } catch (deleteError) {
    error.value = deleteError instanceof Error ? deleteError.message : String(deleteError);
  } finally {
    deleting.value = false;
  }
}

async function sendTest(webhook: Webhook) {
  if (testingId.value) return;
  testingId.value = webhook.id;
  try {
    await props.test(
      props.tunnelId,
      webhook.id,
      testEvent.value[webhook.id] || "webhook.test.requested",
    );
    if (deliveriesFor.value === webhook.id) {
      await reloadDeliveries(webhook.id);
    }
  } catch (testError) {
    error.value = testError instanceof Error ? testError.message : String(testError);
  } finally {
    testingId.value = "";
  }
}

async function toggleDeliveries(webhook: Webhook) {
  if (deliveriesFor.value === webhook.id) {
    deliveriesFor.value = "";
    return;
  }
  deliveriesFor.value = webhook.id;
  await reloadDeliveries(webhook.id);
}

async function reloadDeliveries(webhookId: string) {
  if (!webhookId) return;
  deliveryLoading.value = true;
  try {
    const loaded = await props.loadDeliveries(props.tunnelId, webhookId);
    deliveries.value = [
      ...loaded,
      ...deliveries.value.filter((delivery) => delivery.webhookId !== webhookId),
    ];
  } catch (deliveryError) {
    error.value =
      deliveryError instanceof Error ? deliveryError.message : String(deliveryError);
  } finally {
    deliveryLoading.value = false;
  }
}

async function replayDelivery(delivery: WebhookDelivery) {
  if (replayingId.value) return;
  replayingId.value = delivery.id;
  try {
    await props.replay(props.tunnelId, delivery.webhookId, delivery.id);
    await reloadDeliveries(delivery.webhookId);
  } catch (replayError) {
    error.value =
      replayError instanceof Error ? replayError.message : String(replayError);
  } finally {
    replayingId.value = "";
  }
}

function stateLabel(state: WebhookState) {
  if (state === "ACTIVE") return "运行中";
  if (state === "PAUSED") return "已暂停";
  return "已停用";
}

function deliveryLabel(delivery: WebhookDelivery) {
  switch (delivery.state) {
    case "SUCCEEDED":
      return "成功";
    case "RETRYING":
      return "等待重试";
    case "FAILED":
      return "失败";
    default:
      return "排队中";
  }
}

function deliveryTone(delivery: WebhookDelivery) {
  if (delivery.state === "SUCCEEDED") return "live";
  if (delivery.state === "FAILED") return "error";
  return "warn";
}

function base64URL(bytes: Uint8Array) {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
</script>

<template>
  <section class="tunnel-webhooks" aria-labelledby="tunnel-webhooks-title">
    <div class="tunnel-webhooks__heading">
      <div class="tunnel-webhooks__identity">
        <span class="tunnel-webhooks__glyph"><WebhookIcon :size="17" aria-hidden="true" /></span>
        <div>
          <h3 id="tunnel-webhooks-title">Webhook</h3>
          <p>状态、地址、健康、日志和运行结束时向外部端点投递事件。</p>
        </div>
      </div>
      <UiButton
        variant="secondary"
        size="compact"
        :disabled="!settings.enabled || loading"
        @click="startCreate"
      >
        <Plus :size="15" aria-hidden="true" />
        添加
      </UiButton>
    </div>

    <div v-if="!settings.enabled" class="tunnel-webhooks__notice">
      <Clock3 :size="16" aria-hidden="true" />
      <span>全局 Webhook 投递已关闭。可在设置页启用后继续配置订阅。</span>
    </div>

    <div v-if="loading" class="tunnel-webhooks__loading">
      <LoaderCircle class="spin" :size="16" aria-hidden="true" />
      正在读取订阅
    </div>

    <div v-else-if="webhooks.length" class="webhook-ledger">
      <article v-for="webhook in webhooks" :key="webhook.id" class="webhook-row">
        <div class="webhook-row__summary">
          <div class="webhook-row__identity">
            <span
              class="webhook-state-dot"
              :class="`webhook-state-dot--${webhook.state.toLowerCase()}`"
              aria-hidden="true"
            ></span>
            <div>
              <strong>{{ webhook.name }}</strong>
              <code>{{ webhook.urlTemplate }}</code>
            </div>
          </div>
          <div class="webhook-row__state">
            <span>{{ stateLabel(webhook.state) }}</span>
            <small>{{ relativeTime(webhook.lastDeliveryAt) }}</small>
          </div>
        </div>
        <div class="webhook-row__events">
          <span v-for="eventType in webhook.eventTypes" :key="eventType">{{ eventType }}</span>
        </div>
        <p v-if="webhook.lastError" class="webhook-row__error">{{ webhook.lastError }}</p>
        <div class="webhook-row__actions button-group">
          <UiSelect
            v-model="testEvent[webhook.id]"
            :options="events.map((event) => ({ value: event.type, label: event.type }))"
            label="测试事件类型"
            class="webhook-test-select"
          />
          <UiButton
            variant="inline"
            size="compact"
            :disabled="testingId === webhook.id"
            @click="sendTest(webhook)"
          >
            <LoaderCircle
              v-if="testingId === webhook.id"
              class="spin"
              :size="14"
              aria-hidden="true"
            />
            <Send v-else :size="14" aria-hidden="true" />
            测试
          </UiButton>
          <UiButton
            variant="inline"
            size="compact"
            @click="toggleState(webhook)"
          >
            {{ webhook.state === "ACTIVE" ? "暂停" : "启用" }}
          </UiButton>
          <UiButton
            variant="inline"
            size="compact"
            @click="toggleDeliveries(webhook)"
          >
            <RefreshCw :size="14" aria-hidden="true" />
            投递
            <ChevronDown
              :size="14"
              :class="{ 'rotate-180': deliveriesFor === webhook.id }"
              aria-hidden="true"
            />
          </UiButton>
          <UiIconButton label="编辑 Webhook" size="compact" @click="editWebhook(webhook)">
            <Pencil :size="14" />
          </UiIconButton>
          <UiIconButton
            label="删除 Webhook"
            size="compact"
            tone="danger"
            @click="deleteWebhook(webhook)"
          >
            <Trash2 :size="14" />
          </UiIconButton>
        </div>

        <div v-if="deliveriesFor === webhook.id" class="webhook-deliveries">
          <div class="webhook-deliveries__heading">
            <span>最近投递</span>
            <small>同一 webhook-id 重试保持不变；手动重放会生成新事件。</small>
          </div>
          <div v-if="deliveryLoading" class="tunnel-webhooks__loading">
            <LoaderCircle class="spin" :size="14" aria-hidden="true" />
            正在读取投递记录
          </div>
          <template v-else>
            <div
              v-for="delivery in currentDeliveries"
              :key="delivery.id"
              class="webhook-delivery-row"
            >
              <span class="webhook-delivery-state" :data-tone="deliveryTone(delivery)">
                {{ deliveryLabel(delivery) }}
              </span>
              <span>
                <code>{{ delivery.eventType }}</code>
                <small>
                  {{ delivery.attemptCount }} 次尝试
                  <template v-if="delivery.responseStatus">
                    · HTTP {{ delivery.responseStatus }}
                  </template>
                </small>
              </span>
              <span class="webhook-delivery-row__time">{{ relativeTime(delivery.createdAt) }}</span>
              <UiIconButton
                label="重放投递"
                size="compact"
                :disabled="replayingId === delivery.id"
                @click="replayDelivery(delivery)"
              >
                <LoaderCircle
                  v-if="replayingId === delivery.id"
                  class="spin"
                  :size="14"
                />
                <RefreshCw v-else :size="14" />
              </UiIconButton>
            </div>
          </template>
          <p
            v-if="!deliveryLoading && !currentDeliveries.length"
            class="webhook-deliveries__empty"
          >
            尚无投递记录。发送一次测试事件即可验证端点。
          </p>
        </div>
      </article>
    </div>
    <div v-else-if="!loading" class="tunnel-webhooks__empty">
      <WebhookIcon :size="18" aria-hidden="true" />
      <span>
        <strong>尚未配置 Webhook</strong>
        <small>添加订阅后，隧道事件会在满足筛选条件时异步投递。</small>
      </span>
    </div>

    <div v-if="revealedSecret" class="webhook-secret">
      <KeyRound :size="17" aria-hidden="true" />
      <div>
        <strong>{{ revealedSecret.name }} 的签名密钥</strong>
        <code>{{ revealedSecret.secret }}</code>
        <small>此密钥只显示一次。请在端点侧安全保存，用于验证 Standard Webhooks 签名。</small>
      </div>
      <UiIconButton
        label="复制签名密钥"
        size="compact"
        @click="emit('copy', revealedSecret.secret, '签名密钥已复制')"
      >
        <Copy :size="14" />
      </UiIconButton>
      <UiIconButton label="关闭密钥提示" size="compact" @click="revealedSecret = undefined">
        <X :size="14" />
      </UiIconButton>
    </div>

    <div v-if="editorOpen" class="webhook-editor">
      <div class="webhook-editor__heading">
        <div>
          <h4>{{ editorTitle }}</h4>
          <p>URL、正文与 Header 在入队时求值并冻结，重试不会重新读取变量。</p>
        </div>
        <UiIconButton label="关闭编辑器" size="compact" @click="closeEditor">
          <X :size="15" />
        </UiIconButton>
      </div>

      <div class="field-grid">
        <UiField label="名称">
          <UiInput v-model="draft.name" maxlength="80" placeholder="例如：发布通知" />
        </UiField>
        <UiField label="状态" hint="DISABLED 只能由系统在连续失败后设置。">
          <UiSelect
            v-model="draft.state"
            :options="[
              { value: 'ACTIVE', label: '运行中' },
              { value: 'PAUSED', label: '已暂停' },
            ]"
            label="Webhook 状态"
          />
        </UiField>
      </div>

      <UiField label="URL 模板" hint="支持 {tunnel.url}、{event.type}、{system.time.utc} 等已注册变量。">
        <UiInput v-model="draft.urlTemplate" :spellcheck="false" />
      </UiField>
      <div class="webhook-variable-insert">
        <UiSelect
          v-model="urlVariable"
          :options="variableOptions"
          label="插入 URL 变量"
          placeholder="选择 URL 变量"
        />
        <UiButton
          variant="secondary"
          size="compact"
          :disabled="!urlVariable"
          @click="insertVariable('url')"
        >
          <Braces :size="14" aria-hidden="true" />
          插入
        </UiButton>
      </div>

      <UiField
        label="JSON 正文模板"
        hint="留空时发送完整事件信封。JSON 结构花括号需使用双花括号转义，求值后必须是有效 JSON。"
      >
        <textarea
          v-model="draft.bodyTemplate"
          class="webhook-template"
          rows="8"
          spellcheck="false"
          aria-label="Webhook JSON 正文模板"
        ></textarea>
      </UiField>
      <div class="webhook-variable-insert">
        <UiSelect
          v-model="bodyVariable"
          :options="variableOptions"
          label="插入正文变量"
          placeholder="选择正文变量"
        />
        <UiButton
          variant="secondary"
          size="compact"
          :disabled="!bodyVariable"
          @click="insertVariable('body')"
        >
          <Braces :size="14" aria-hidden="true" />
          插入
        </UiButton>
      </div>

      <fieldset class="webhook-events">
        <legend>订阅事件</legend>
        <label v-for="event in events" :key="event.type">
          <input
            type="checkbox"
            :checked="selectedEvents.includes(event.type)"
            @change="toggleEvent(event.type)"
          />
          <span>
            <code>{{ event.type }}</code>
            <small>{{ event.description }}</small>
          </span>
        </label>
      </fieldset>

      <div class="webhook-headers">
        <div class="webhook-headers__heading">
          <span>
            <strong>HTTP Header</strong>
            <small>Authorization、Cookie、Token 等敏感值保存后会遮蔽显示。</small>
          </span>
          <UiButton variant="inline" size="compact" @click="addHeader">
            <Plus :size="14" aria-hidden="true" />
            添加
          </UiButton>
        </div>
        <div v-for="(header, index) in headerRows" :key="index" class="webhook-header-row">
          <UiInput v-model="header.name" placeholder="Header 名称" :spellcheck="false" />
          <UiInput v-model="header.value" placeholder="值，可包含 {变量}" :spellcheck="false" />
          <UiIconButton label="移除 Header" size="compact" @click="removeHeader(index)">
            <X :size="14" />
          </UiIconButton>
        </div>
      </div>

      <div class="switch-row webhook-private-switch">
        <span>
          <strong>允许私有网络目标</strong>
          <small>仅对可信内网端点启用。公网目标仍建议使用 HTTPS。</small>
        </span>
        <UiSwitch v-model="draft.allowPrivateTargets" label="允许私有网络 Webhook 目标" />
      </div>

      <div class="webhook-signing">
        <div>
          <ShieldCheck :size="16" aria-hidden="true" />
          <span>
            <strong>签名密钥 {{ editingId ? "轮换" : "生成" }}</strong>
            <small>{{ editingId ? "留空保留当前密钥。" : "创建后立即显示一次。" }}</small>
          </span>
        </div>
        <UiButton variant="inline" size="compact" @click="rotateSecret">
          <KeyRound :size="14" aria-hidden="true" />
          {{ draft.signingSecret ? "重新生成" : "生成新密钥" }}
        </UiButton>
      </div>
      <code v-if="draft.signingSecret" class="webhook-new-secret">{{ draft.signingSecret }}</code>

      <p v-if="error" class="field-error" role="alert">{{ error }}</p>
      <div class="webhook-editor__actions button-group">
        <UiButton variant="secondary" :disabled="saving" @click="closeEditor">取消</UiButton>
        <UiButton variant="primary" :disabled="saving" @click="save">
          <LoaderCircle v-if="saving" class="spin" :size="15" aria-hidden="true" />
          <WebhookIcon v-else :size="15" aria-hidden="true" />
          {{ saving ? "保存中" : "保存 Webhook" }}
        </UiButton>
      </div>
    </div>
  </section>

  <UiConfirmDialog
    :open="Boolean(pendingDelete)"
    :title="`删除 Webhook“${pendingDelete?.name ?? ''}”？`"
    description="Webhook 配置和投递记录将一并删除，且无法撤销。"
    confirm-label="删除 Webhook"
    :busy="deleting"
    @cancel="cancelDeleteWebhook"
    @confirm="confirmDeleteWebhook"
  />
</template>
