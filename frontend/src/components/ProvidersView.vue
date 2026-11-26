<script setup lang="ts">
import { Check, RotateCcw, Settings2, ShieldCheck, UploadCloud } from "lucide-vue-next";
import { reactive, ref, watch } from "vue";
import { healthLabel, providerMarks, relativeTime } from "../lib/format";
import type { Provider } from "../types";
import StatusMark from "./StatusMark.vue";
import UiButton from "../ui/UiButton.vue";
import UiField from "../ui/UiField.vue";
import UiInput from "../ui/UiInput.vue";
import UiSelect from "../ui/UiSelect.vue";

const props = defineProps<{
  providers: Provider[];
  busy: Record<string, boolean>;
}>();

const emit = defineEmits<{
  check: [id: string];
  install: [id: string];
  rollback: [id: string];
  save: [id: string, input: Record<string, unknown>];
}>();

const expanded = ref("");
const coreModeOptions = [
  { value: "MANAGED", label: "托管" },
  { value: "EXTERNAL", label: "本地文件" },
];
const form = reactive({
  endpoint: "",
  coreMode: "BUILTIN",
  corePath: "",
  sshHost: "",
  sshPort: 22,
  sshUser: "",
});

watch(expanded, (id) => {
  const provider = props.providers.find((item) => item.id === id);
  if (!provider) return;
  Object.assign(form, {
    endpoint: provider.endpoint,
    coreMode: provider.coreMode,
    corePath: provider.corePath,
    sshHost: provider.sshHost ?? "",
    sshPort: provider.sshPort ?? 22,
    sshUser: provider.sshUser ?? "",
  });
});

function tone(provider: Provider) {
  if (provider.status === "HEALTHY") return "live";
  if (provider.status === "DEGRADED") return "error";
  if (provider.status === "USABLE") return "warn";
  return "idle";
}

function save(provider: Provider) {
  emit("save", provider.id, {
    endpoint: form.endpoint,
    coreMode: provider.id === "cloudflare" ? form.coreMode : "BUILTIN",
    corePath: form.corePath,
    sshHost: form.sshHost || undefined,
    sshPort: form.sshPort || undefined,
    sshUser: form.sshUser || undefined,
  });
}
</script>

<template>
  <section class="view">
    <header class="view-header">
      <div>
        <h1 id="active-view-title">服务商</h1>
        <p>按优先级管理临时隧道连接和 Cloudflare 核心文件。</p>
      </div>
    </header>

    <div class="provider-ledger">
      <article v-for="(provider, index) in providers" :key="provider.id" class="provider-row">
        <div class="provider-priority machine-value">{{ String(index + 1).padStart(2, "0") }}</div>
        <div class="provider-monogram" aria-hidden="true">{{ providerMarks[provider.id] }}</div>
        <div class="provider-summary">
          <div class="provider-summary__title">
            <h2>{{ provider.name }}</h2>
            <StatusMark :label="healthLabel(provider.status)" :tone="tone(provider)" compact />
          </div>
          <p>{{ provider.description }}</p>
          <div class="provider-facts">
            <span>{{ provider.coreMode === "BUILTIN" ? "内置核心" : "托管核心" }}</span>
            <span class="machine-value">{{ provider.coreVersion || "未安装" }}</span>
            <span>{{ relativeTime(provider.lastCheckedAt) }}</span>
          </div>
        </div>
        <div class="provider-actions button-group">
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="busy[`provider:${provider.id}`]"
            @click="emit('check', provider.id)"
          >
            <Check :size="15" aria-hidden="true" />
            检查
          </UiButton>
          <UiButton
            variant="secondary"
            size="compact"
            :aria-expanded="expanded === provider.id"
            @click="expanded = expanded === provider.id ? '' : provider.id"
          >
            <Settings2 :size="15" aria-hidden="true" />
            配置
          </UiButton>
          <UiButton
            v-if="provider.id === 'cloudflare'"
            variant="primary"
            size="compact"
            :disabled="busy[`provider:${provider.id}`]"
            @click="emit('install', provider.id)"
          >
            <UploadCloud :size="15" aria-hidden="true" />
            更新核心
          </UiButton>
        </div>

        <Transition name="reveal">
          <div v-if="expanded === provider.id" class="provider-config">
            <div class="provider-config__head">
              <h3>连接配置</h3>
              <span v-if="provider.lastError" class="field-error">{{ provider.lastError }}</span>
            </div>
            <UiField label="服务端点">
              <UiInput v-model="form.endpoint" type="url" :spellcheck="false" />
            </UiField>
            <template v-if="provider.id === 'cloudflare'">
              <div class="field-grid field-grid--provider-core">
                <UiField label="核心模式">
                  <UiSelect
                    v-model="form.coreMode"
                    :options="coreModeOptions"
                    label="核心模式"
                  />
                </UiField>
                <UiField label="核心路径">
                  <UiInput v-model="form.corePath" :spellcheck="false" placeholder="自动管理" />
                </UiField>
              </div>
              <div class="provider-security-note">
                <ShieldCheck :size="17" aria-hidden="true" />
                <span>更新只使用 Cloudflare 官方 Release，并在替换前校验 SHA-256。</span>
              </div>
            </template>
            <div v-else-if="provider.sshHost !== undefined" class="field-grid field-grid--ssh">
              <UiField label="SSH 主机">
                <UiInput v-model="form.sshHost" :spellcheck="false" />
              </UiField>
              <UiField label="端口">
                <UiInput v-model.number="form.sshPort" type="number" min="1" max="65535" />
              </UiField>
              <UiField label="用户">
                <UiInput v-model="form.sshUser" :spellcheck="false" />
              </UiField>
            </div>
            <div class="provider-config__actions button-group">
              <UiButton
                v-if="provider.id === 'cloudflare'"
                variant="text"
                :disabled="busy[`provider:${provider.id}`]"
                @click="emit('rollback', provider.id)"
              >
                <RotateCcw :size="15" aria-hidden="true" />
                回滚上一版本
              </UiButton>
              <span v-else></span>
              <UiButton variant="primary" size="compact" @click="save(provider)">
                保存配置
              </UiButton>
            </div>
          </div>
        </Transition>
      </article>
    </div>

    <div class="info-band">
      <ShieldCheck :size="18" aria-hidden="true" />
      <div>
        <strong>SSH 主机指纹固定在本地</strong>
        <span>主机密钥变化时会阻止连接，需在服务商配置中确认后重置。</span>
      </div>
    </div>
  </section>
</template>
