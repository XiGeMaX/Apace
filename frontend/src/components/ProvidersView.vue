<script setup lang="ts">
import { Check, RotateCcw, Settings2, ShieldCheck, UploadCloud } from "lucide-vue-next";
import { computed, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { healthLabel, providerMarks, relativeTime } from "../lib/format";
import type { Provider } from "../types";
import StatusMark from "./StatusMark.vue";
import UiButton from "../ui/UiButton.vue";
import UiField from "../ui/UiField.vue";
import UiInput from "../ui/UiInput.vue";
import UiSelect from "../ui/UiSelect.vue";
import UiSwitch from "../ui/UiSwitch.vue";

const props = defineProps<{
  providers: Provider[];
  busy: Record<string, boolean>;
}>();

const emit = defineEmits<{
  check: [id: string];
  install: [id: string];
  rollback: [id: string];
  save: [id: string, input: Record<string, unknown>];
  toggle: [id: string, enabled: boolean];
}>();
const { t } = useI18n();

const expanded = ref("");
const coreModeOptions = computed(() => [
  { value: "MANAGED", label: t("providers.managed") },
  { value: "EXTERNAL", label: t("providers.localFile") },
]);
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

const providerDescriptionKeys: Record<Provider["id"], string> = {
  cloudflare: "providers.descriptions.cloudflare",
  localtunnel: "providers.descriptions.localtunnel",
  serveo: "providers.descriptions.serveo",
  "localhost.run": "providers.descriptions.localhostRun",
};

function providerDescription(provider: Provider) {
  return t(providerDescriptionKeys[provider.id]);
}
</script>

<template>
  <section class="view">
    <header class="view-header">
      <div>
        <h1 id="active-view-title">{{ $t("providers.title") }}</h1>
        <p>{{ $t("providers.subtitle") }}</p>
      </div>
    </header>

    <div class="provider-ledger">
      <article
        v-for="(provider, index) in providers"
        :key="provider.id"
        class="provider-row"
        :class="{ 'provider-row--disabled': !provider.isEnabled }"
      >
        <div class="provider-priority machine-value">{{ String(index + 1).padStart(2, "0") }}</div>
        <div class="provider-monogram" aria-hidden="true">{{ providerMarks[provider.id] }}</div>
        <div class="provider-summary">
          <div class="provider-summary__title">
            <h2>{{ provider.name }}</h2>
            <StatusMark
              v-if="provider.isEnabled"
              :label="healthLabel(provider.status)"
              :tone="tone(provider)"
              compact
            />
          </div>
          <p>{{ providerDescription(provider) }}</p>
          <div class="provider-facts">
            <span>
              {{ provider.coreMode === "BUILTIN" ? $t("providers.builtinCore") : $t("providers.managedCore") }}
            </span>
            <span class="machine-value">{{ provider.coreVersion || $t("common.notInstalled") }}</span>
            <span>{{ relativeTime(provider.lastCheckedAt) }}</span>
          </div>
        </div>
        <div class="provider-actions button-group">
          <UiSwitch
            class="provider-toggle"
            :model-value="provider.isEnabled"
            :label="
              provider.isEnabled
                ? $t('providers.disableProvider', { provider: provider.name })
                : $t('providers.enableProvider', { provider: provider.name })
            "
            :disabled="busy[`provider:${provider.id}`]"
            @update:model-value="(enabled) => emit('toggle', provider.id, enabled)"
          />
          <UiButton
            variant="secondary"
            size="compact"
            :disabled="!provider.isEnabled || busy[`provider:${provider.id}`]"
            @click="emit('check', provider.id)"
          >
            <Check :size="15" aria-hidden="true" />
            {{ $t("providers.check") }}
          </UiButton>
          <UiButton
            variant="secondary"
            size="compact"
            :aria-expanded="expanded === provider.id"
            @click="expanded = expanded === provider.id ? '' : provider.id"
          >
            <Settings2 :size="15" aria-hidden="true" />
            {{ $t("providers.configure") }}
          </UiButton>
          <UiButton
            v-if="provider.id === 'cloudflare'"
            variant="primary"
            size="compact"
            :disabled="!provider.isEnabled || busy[`provider:${provider.id}`]"
            @click="emit('install', provider.id)"
          >
            <UploadCloud :size="15" aria-hidden="true" />
            {{ $t("providers.updateCore") }}
          </UiButton>
        </div>

        <Transition name="reveal">
          <div v-if="expanded === provider.id" class="provider-config">
            <div class="provider-config__head">
              <h3>{{ $t("providers.connectionSettings") }}</h3>
              <span v-if="provider.lastError" class="field-error">
                {{ $t("errors.providerCheckFailed") }}
              </span>
            </div>
            <UiField :label="$t('providers.endpoint')">
              <UiInput v-model="form.endpoint" type="url" :spellcheck="false" />
            </UiField>
            <template v-if="provider.id === 'cloudflare'">
              <div class="field-grid field-grid--provider-core">
                <UiField :label="$t('providers.coreMode')">
                  <UiSelect
                    v-model="form.coreMode"
                    :options="coreModeOptions"
                    :label="$t('providers.coreMode')"
                  />
                </UiField>
                <UiField :label="$t('providers.corePath')">
                  <UiInput
                    v-model="form.corePath"
                    :spellcheck="false"
                    :placeholder="$t('providers.autoManaged')"
                  />
                </UiField>
              </div>
              <div class="provider-security-note">
                <ShieldCheck :size="17" aria-hidden="true" />
                <span>{{ $t("providers.coreSecurity") }}</span>
              </div>
            </template>
            <div v-else-if="provider.sshHost !== undefined" class="field-grid field-grid--ssh">
              <UiField :label="$t('providers.sshHost')">
                <UiInput v-model="form.sshHost" :spellcheck="false" />
              </UiField>
              <UiField :label="$t('providers.port')">
                <UiInput v-model.number="form.sshPort" type="number" min="1" max="65535" />
              </UiField>
              <UiField :label="$t('providers.user')">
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
                {{ $t("providers.rollback") }}
              </UiButton>
              <span v-else></span>
              <UiButton variant="primary" size="compact" @click="save(provider)">
                {{ $t("providers.saveConfig") }}
              </UiButton>
            </div>
          </div>
        </Transition>
      </article>
    </div>

    <div class="info-band">
      <ShieldCheck :size="18" aria-hidden="true" />
      <div>
        <strong>{{ $t("providers.fingerprintTitle") }}</strong>
        <span>{{ $t("providers.fingerprintBody") }}</span>
      </div>
    </div>
  </section>
</template>
