<script setup lang="ts">
import { Braces, Copy, ExternalLink, Eye, EyeOff, RefreshCw, Shield } from "lucide-vue-next";
import { computed, ref, watch } from "vue";
import { relativeTime } from "../lib/format";
import type { APISettings } from "../types";
import StatusMark from "./StatusMark.vue";
import UiButton from "../ui/UiButton.vue";
import UiField from "../ui/UiField.vue";
import UiIconButton from "../ui/UiIconButton.vue";
import UiInput from "../ui/UiInput.vue";
import UiSwitch from "../ui/UiSwitch.vue";

const props = defineProps<{
  api: APISettings;
  busy: boolean;
  token: string;
}>();

const emit = defineEmits<{
  update: [enabled: boolean, listen: string];
  rotate: [];
  reveal: [];
  copyToken: [];
  copy: [value: string, label?: string];
  open: [url: string];
}>();

const enabled = ref(props.api.enabled);
const listen = ref(props.api.listen);
const revealed = ref(false);

watch(
  () => props.api,
  (api) => {
    enabled.value = api.enabled;
    listen.value = api.listen;
  },
);

const baseURL = computed(() => `http://${listen.value}/api/v1`);
const stateTone = computed(() => {
  if (props.api.state === "RUNNING") return "live";
  if (props.api.state === "ERROR") return "error";
  return "idle";
});
const stateLabel = computed(() => {
  switch (props.api.state) {
    case "RUNNING":
      return "运行中";
    case "ERROR":
      return "启动失败";
    case "RESTART_REQUIRED":
      return "等待应用";
    default:
      return "已停用";
  }
});

async function showToken() {
  if (!revealed.value) emit("reveal");
  revealed.value = !revealed.value;
}

function setEnabled(value: boolean) {
  enabled.value = value;
  emit("update", value, listen.value);
}
</script>

<template>
  <section class="view">
    <header class="view-header">
      <div>
        <h1>REST API</h1>
        <p>给本机脚本和自动化工具提供版本化控制接口。</p>
      </div>
      <StatusMark :label="stateLabel" :tone="stateTone" />
    </header>

    <div class="api-control">
      <div class="api-control__summary">
        <div class="api-glyph" aria-hidden="true"><Braces :size="24" /></div>
        <div>
          <h2>本机 API 服务</h2>
          <p>仅监听回环地址，所有资源请求使用 Bearer Token。</p>
        </div>
        <div class="toggle-control">
          <UiSwitch
            :model-value="enabled"
            label="本机 API 服务"
            @update:model-value="setEnabled"
          />
          <b>{{ enabled ? "已启用" : "已停用" }}</b>
        </div>
      </div>

      <div class="api-fields">
        <UiField label="监听地址">
          <div class="input-action">
            <UiInput v-model="listen" class="machine-value" :spellcheck="false" />
            <UiButton
              variant="secondary"
              size="compact"
              :disabled="busy"
              @click="emit('update', enabled, listen)"
            >
              应用
            </UiButton>
          </div>
        </UiField>
        <div class="field">
          <span>Base URL</span>
          <div class="readonly-value machine-value">
            <span>{{ baseURL }}</span>
            <UiIconButton label="复制 Base URL" @click="emit('copy', baseURL)">
              <Copy :size="15" />
            </UiIconButton>
          </div>
        </div>
      </div>
      <p v-if="api.lastError" class="field-error api-error">{{ api.lastError }}</p>
    </div>

    <div class="api-section">
      <div class="section-heading">
        <div>
          <h2>访问令牌</h2>
          <p>轮换后旧令牌立即失效。</p>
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
        <UiButton variant="secondary" size="compact" :disabled="busy" @click="emit('rotate')">
          <RefreshCw :size="15" :class="{ spin: busy }" aria-hidden="true" />
          轮换
        </UiButton>
      </div>
    </div>

    <div class="api-section">
      <div class="section-heading">
        <div>
          <h2>接口契约</h2>
          <p>OpenAPI 3.1 描述资源、状态码、分页和幂等行为。</p>
        </div>
      </div>
      <div class="endpoint-row">
        <div>
          <span class="endpoint-row__label">OpenAPI 契约</span>
          <code>{{ baseURL }}/openapi.json</code>
        </div>
        <UiButton
          variant="secondary"
          size="compact"
          @click="emit('open', `${baseURL}/openapi.json`)"
        >
          <ExternalLink :size="15" aria-hidden="true" />
          打开
        </UiButton>
      </div>
      <div class="endpoint-row">
        <div>
          <span class="endpoint-row__label">API 概览</span>
          <code>{{ baseURL }}/docs</code>
        </div>
        <UiButton
          variant="secondary"
          size="compact"
          @click="emit('open', `${baseURL}/docs`)"
        >
          <ExternalLink :size="15" aria-hidden="true" />
          打开
        </UiButton>
      </div>
    </div>

    <div class="info-band">
      <Shield :size="18" aria-hidden="true" />
      <div>
        <strong>默认不开放公网访问</strong>
        <span>如经反向代理暴露，请在代理层终止 TLS，并限制可访问网络。</span>
      </div>
    </div>
  </section>
</template>
