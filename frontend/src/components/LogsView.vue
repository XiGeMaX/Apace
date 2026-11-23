<script setup lang="ts">
import { RefreshCw, Search } from "lucide-vue-next";
import { computed, ref } from "vue";
import { providerNames } from "../lib/format";
import type { LogEntry, TunnelProfile } from "../types";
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
const filtered = computed(() =>
  props.logs.filter((entry) => {
    const levelMatch = level.value === "ALL" || entry.level === level.value;
    const queryMatch = !query.value || entry.message.toLowerCase().includes(query.value.toLowerCase());
    return levelMatch && queryMatch;
  }),
);

function time(value: string) {
  return new Intl.DateTimeFormat("zh-CN", {
    hour12: false,
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).format(new Date(value));
}
</script>

<template>
  <section class="view">
    <header class="view-header">
      <div>
        <h1>运行日志</h1>
        <p>连接、链接发现和健康状态变化保留在本地。</p>
      </div>
      <UiButton
        variant="secondary"
        :disabled="!selectedId || loading"
        @click="emit('refresh', selectedId)"
      >
        <RefreshCw :size="16" :class="{ spin: loading }" aria-hidden="true" />
        刷新日志
      </UiButton>
    </header>

    <div class="log-toolbar">
      <label class="compact-select">
        <span>隧道</span>
        <UiSelect
          :model-value="selectedId"
          :options="tunnelOptions"
          label="选择隧道"
          placeholder="选择隧道"
          @update:model-value="emit('select', String($event))"
        />
      </label>
      <label class="search-field">
        <Search :size="15" aria-hidden="true" />
        <UiInput v-model="query" type="search" placeholder="搜索日志" aria-label="搜索日志" />
      </label>
      <UiSegmented v-model="level" :items="levels" label="日志级别" />
    </div>

    <div v-if="filtered.length" class="log-table" role="log" aria-live="polite">
      <div v-for="entry in filtered" :key="entry.id" class="log-line">
        <time class="machine-value" :datetime="entry.createdAt">{{ time(entry.createdAt) }}</time>
        <span class="log-level" :class="`log-level--${entry.level.toLowerCase()}`">{{ entry.level }}</span>
        <span class="log-provider machine-value">{{ entry.providerId ? providerNames[entry.providerId] : "APP" }}</span>
        <p>{{ entry.message }}</p>
      </div>
    </div>
    <div v-else class="empty-state empty-state--compact">
      <h2>没有匹配的日志</h2>
      <p>调整筛选条件，或先启动一次隧道。</p>
    </div>
  </section>
</template>
