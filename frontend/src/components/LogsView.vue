<script setup lang="ts">
import { Activity, RefreshCw, Search } from "lucide-vue-next";
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  aggregateRunLabel,
  aggregateRunTone,
  configuredProviderIDs,
  providerNames,
} from "../lib/format";
import type { LogEntry, TunnelProfile } from "../types";
import StatusMark from "./StatusMark.vue";
import UiButton from "../ui/UiButton.vue";
import UiInput from "../ui/UiInput.vue";
import UiSegmented from "../ui/UiSegmented.vue";
import UiSelect from "../ui/UiSelect.vue";

const props = defineProps<{
  tunnels: TunnelProfile[];
  selectedId: string;
  logs: LogEntry[];
  loading?: boolean;
}>();

const emit = defineEmits<{
  select: [id: string];
  refresh: [id: string];
}>();
const { t, d } = useI18n();

const level = ref("ALL");
const query = ref("");
const levels = ["ALL", "INFO", "WARN", "ERROR"].map((value) => ({ value, label: value }));
const tunnelOptions = computed(() =>
  props.tunnels.map((tunnel) => ({
    value: tunnel.id,
    label: tunnel.name,
    detail: tunnel.localUrl,
  })),
);
const selectedTunnel = computed(() =>
  props.tunnels.find((tunnel) => tunnel.id === props.selectedId),
);
const providerSummary = computed(() =>
  selectedTunnel.value
    ? configuredProviderIDs(selectedTunnel.value)
        .map((providerId) => providerNames[providerId])
        .join(" / ")
    : t("logs.noSelection"),
);
const filtered = computed(() =>
  props.logs.filter((entry) => {
    const levelMatch = level.value === "ALL" || entry.level === level.value;
    const queryMatch = !query.value || entry.message.toLowerCase().includes(query.value.toLowerCase());
    return levelMatch && queryMatch;
  }),
);

function time(value: string) {
  return d(value, "log");
}
</script>

<template>
  <section class="view">
    <header class="view-header">
      <div>
        <h1 id="active-view-title">{{ $t("logs.title") }}</h1>
        <p>{{ $t("logs.subtitle") }}</p>
      </div>
      <UiButton
        variant="secondary"
        :disabled="!selectedId || loading"
        @click="emit('refresh', selectedId)"
      >
        <RefreshCw :size="16" :class="{ spin: loading }" aria-hidden="true" />
        {{ $t("logs.refresh") }}
      </UiButton>
    </header>

    <div v-if="selectedTunnel" class="log-context">
      <span class="log-context__glyph" aria-hidden="true"><Activity :size="18" /></span>
      <div class="log-context__identity">
        <strong>{{ selectedTunnel.name }}</strong>
        <code>{{ selectedTunnel.localUrl }}</code>
      </div>
      <span class="log-context__providers">{{ providerSummary }}</span>
      <StatusMark
        :label="aggregateRunLabel(selectedTunnel)"
        :tone="aggregateRunTone(selectedTunnel)"
        compact
      />
    </div>

    <div class="log-toolbar">
      <label class="compact-select">
        <span>{{ $t("logs.tunnel") }}</span>
        <UiSelect
          :model-value="selectedId"
          :options="tunnelOptions"
          :label="$t('logs.chooseTunnel')"
          :placeholder="$t('logs.chooseTunnel')"
          @update:model-value="emit('select', String($event))"
        />
      </label>
      <label class="search-field">
        <Search :size="15" aria-hidden="true" />
        <UiInput
          v-model="query"
          type="search"
          :placeholder="$t('logs.search')"
          :aria-label="$t('logs.search')"
        />
      </label>
      <UiSegmented v-model="level" :items="levels" :label="$t('logs.levelLabel')" />
    </div>

    <TransitionGroup
      v-if="filtered.length"
      tag="div"
      name="log-stream"
      class="log-table"
      role="log"
      aria-live="polite"
    >
      <div v-for="entry in filtered" :key="entry.id" class="log-line">
        <time class="machine-value" :datetime="entry.createdAt">{{ time(entry.createdAt) }}</time>
        <span class="log-level" :class="`log-level--${entry.level.toLowerCase()}`">{{ entry.level }}</span>
        <span class="log-provider machine-value">
          {{ entry.providerId ? providerNames[entry.providerId] : $t("logs.appProvider") }}
        </span>
        <p>{{ entry.message }}</p>
      </div>
    </TransitionGroup>
    <div v-else class="empty-state empty-state--compact">
      <h2>{{ $t("logs.emptyTitle") }}</h2>
      <p>{{ $t("logs.emptyBody") }}</p>
    </div>
  </section>
</template>
