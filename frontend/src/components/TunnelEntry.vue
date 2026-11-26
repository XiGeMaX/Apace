<script setup lang="ts">
import {
  Activity,
  ArrowUpRight,
  ChevronDown,
  Copy,
  LoaderCircle,
  Pencil,
  Play,
  Power,
  QrCode,
  RefreshCw,
  ScrollText,
  Square,
  Trash2,
} from "lucide-vue-next";
import { computed, ref, watch } from "vue";
import {
  aggregateRunLabel,
  aggregateRunTone,
  configuredProviderIDs,
  displayUrl,
  healthLabel,
  isRunActive,
  latestRunMap,
  providerMarks,
  providerNames,
  relativeTime,
  routeRunLabel,
  runTone,
} from "../lib/format";
import { formatFileSize } from "../lib/static-files";
import { localUrlPort } from "../lib/tunnel-host";
import type { ProviderId, TunnelProfile, TunnelRun } from "../types";
import StatusMark from "./StatusMark.vue";
import UiButton from "../ui/UiButton.vue";
import UiIconButton from "../ui/UiIconButton.vue";

const props = withDefaults(
  defineProps<{
    tunnel: TunnelProfile;
    busy: Record<string, boolean>;
    nested?: boolean;
    removable?: boolean;
  }>(),
  {
    nested: false,
    removable: false,
  },
);

const emit = defineEmits<{
  edit: [tunnel: TunnelProfile];
  qr: [tunnel: TunnelProfile, run: TunnelRun];
  logs: [tunnel: TunnelProfile];
  copy: [url: string];
  start: [id: string];
  stop: [id: string];
  toggleEnabled: [id: string, enabled: boolean];
  refresh: [id: string];
  health: [id: string, runId?: string];
  remove: [id: string];
}>();

const expanded = ref(false);
let known = false;

watch(
  () =>
    `${props.tunnel.id}:${activeRouteCount(props.tunnel) > 0 ? "active" : "resting"}`,
  () => {
    if (!known) {
      known = true;
      if (activeRouteCount(props.tunnel) > 0) expanded.value = true;
    }
  },
  { immediate: true },
);

const portLabel = computed(() => {
  const port = localUrlPort(props.tunnel.localUrl);
  return port === undefined ? "默认端口" : `:${port}`;
});

function routesFor(tunnel: TunnelProfile) {
  const runs = latestRunMap(tunnel);
  return configuredProviderIDs(tunnel).map((providerId) => ({
    providerId,
    run: runs.get(providerId),
  }));
}

function activeRouteCount(tunnel: TunnelProfile) {
  return routesFor(tunnel).filter((route) => isRunActive(route.run)).length;
}

function routeStateLabel(tunnel: TunnelProfile, run?: TunnelRun) {
  return routeRunLabel(run, tunnel.isEnabled);
}

function routeTone(tunnel: TunnelProfile, run?: TunnelRun) {
  if (isRunActive(run)) return runTone(run?.state, tunnel.isEnabled);
  if (run?.state === "ERROR") return "error";
  return "idle";
}

function copyURL(url?: string) {
  if (url) emit("copy", url);
}

function openQR(tunnel: TunnelProfile, run?: TunnelRun) {
  if (run?.publicUrl) emit("qr", tunnel, run);
}

function checkRoute(tunnel: TunnelProfile, run?: TunnelRun) {
  if (run) emit("health", tunnel.id, run.id);
}

function isStarting(providerId: ProviderId, tunnel: TunnelProfile) {
  return latestRunMap(tunnel).get(providerId)?.state === "STARTING";
}

function healthClass(run?: TunnelRun) {
  return `health-score health-score--${(run?.healthState ?? "UNKNOWN").toLowerCase()}`;
}

function isStatic(tunnel: TunnelProfile) {
  return tunnel.sourceType === "STATIC";
}

function originLabel(tunnel: TunnelProfile) {
  return isStatic(tunnel) ? "STATIC" : "LOCAL";
}

function originValue(tunnel: TunnelProfile) {
  return isStatic(tunnel) ? tunnel.staticSite?.entryPath || "等待站点信息" : displayUrl(tunnel.localUrl, 42);
}

function sourceMeta(tunnel: TunnelProfile) {
  const site = tunnel.staticSite;
  if (!site) return "内置静态 Web 服务";
  return `${site.fileCount} 个文件 · ${formatFileSize(site.totalSize)}`;
}
</script>

<template>
  <article
    class="tunnel-entry tunnel-entry--multi"
    :class="{
      'tunnel-entry--nested': nested,
      'tunnel-entry--active': activeRouteCount(tunnel) > 0,
      'tunnel-entry--expanded': expanded,
    }"
  >
    <header class="tunnel-entry__header">
      <div class="tunnel-entry__identity">
        <div class="tunnel-name-line">
          <span v-if="nested" class="tunnel-port-chip">{{ portLabel }}</span>
          <h2>{{ tunnel.name }}</h2>
          <span v-if="isStatic(tunnel)" class="tunnel-source-badge">静态站点</span>
          <StatusMark
            :label="aggregateRunLabel(tunnel)"
            :tone="aggregateRunTone(tunnel)"
            compact
          />
        </div>
        <p v-if="isStatic(tunnel)" class="tunnel-static-origin">
          <span>入口</span>
          <code>{{ tunnel.staticSite?.entryPath || "等待站点信息" }}</code>
          <span>·</span>
          <span>{{ sourceMeta(tunnel) }}</span>
        </p>
        <p v-else class="machine-value">{{ tunnel.localUrl }}</p>
        <p class="tunnel-route-count">
          {{ configuredProviderIDs(tunnel).length }} 条路由
          <span aria-hidden="true">/</span>
          {{ tunnel.healthPath }}
        </p>
      </div>

      <div class="tunnel-entry__summary">
        <div class="tunnel-provider-marks" aria-hidden="true">
          <span
            v-for="route in routesFor(tunnel)"
            :key="route.providerId"
            :class="`tunnel-provider-mark--${routeTone(tunnel, route.run)}`"
            :title="providerNames[route.providerId]"
          >
            {{ providerMarks[route.providerId] }}
          </span>
        </div>
        <span class="tunnel-entry__route-status">
          {{ activeRouteCount(tunnel) }} / {{ routesFor(tunnel).length }} 活跃
        </span>
      </div>

      <UiIconButton
        class="tunnel-disclosure"
        :label="expanded ? `收起 ${tunnel.name}` : `展开 ${tunnel.name}`"
        :aria-expanded="expanded"
        @click="expanded = !expanded"
      >
        <ChevronDown
          class="tunnel-disclosure__icon"
          :class="{ 'tunnel-disclosure__icon--open': expanded }"
          :size="17"
        />
      </UiIconButton>
    </header>

    <div
      class="tunnel-entry__details"
      :class="{ 'tunnel-entry__details--collapsed': !expanded }"
      :aria-hidden="!expanded"
      :inert="!expanded"
    >
      <div class="tunnel-entry__details-inner">
        <div class="tunnel-entry__body">
          <div class="route-rail">
            <div class="route-rail__origin">
              <span>{{ originLabel(tunnel) }}</span>
              <strong class="machine-value">{{ originValue(tunnel) }}</strong>
              <small v-if="isStatic(tunnel)">{{ sourceMeta(tunnel) }}</small>
            </div>

            <div class="provider-route-list">
              <div
                v-for="route in routesFor(tunnel)"
                :key="route.providerId"
                class="provider-route"
                :class="[
                  `provider-route--${routeTone(tunnel, route.run)}`,
                  { 'provider-route--selected': isRunActive(route.run) },
                ]"
              >
                <div class="provider-route__identity">
                  <b>{{ providerMarks[route.providerId] }}</b>
                  <span>
                    <strong>{{ providerNames[route.providerId] }}</strong>
                    <small>{{ routeStateLabel(tunnel, route.run) }}</small>
                  </span>
                </div>

                <div class="provider-route__endpoint">
                  <UiButton
                    v-if="route.run?.publicUrl"
                    variant="inline"
                    class="public-link machine-value"
                    :title="route.run.publicUrl"
                    @click="copyURL(route.run.publicUrl)"
                  >
                    <span class="public-link__text">{{ displayUrl(route.run.publicUrl, 52) }}</span>
                    <ArrowUpRight :size="13" aria-hidden="true" />
                  </UiButton>
                  <span
                    v-else-if="isStarting(route.providerId, tunnel)"
                    class="public-link public-link--pending"
                  >
                    <LoaderCircle class="spin" :size="13" aria-hidden="true" />
                    等待服务商分配链接
                  </span>
                  <span v-else-if="route.run?.lastError" class="provider-route__fault">
                    {{ route.run.lastError }}
                  </span>
                  <span v-else class="public-link public-link--pending">
                    {{ tunnel.isEnabled ? "尚未创建入口" : "隧道已停用" }}
                  </span>
                </div>

                <div class="provider-route__health">
                  <strong :class="healthClass(route.run)">
                    {{ route.run?.healthScore ?? "—" }}
                  </strong>
                  <span>
                    {{ healthLabel(route.run?.healthState) }}
                    <template v-if="route.run?.lastHealthAt">
                      · {{ relativeTime(route.run.lastHealthAt) }}
                    </template>
                  </span>
                </div>

                <div class="provider-route__actions">
                  <UiIconButton
                    v-if="route.run?.publicUrl"
                    label="复制此服务商链接"
                    size="compact"
                    @click="copyURL(route.run.publicUrl)"
                  >
                    <Copy :size="15" />
                  </UiIconButton>
                  <UiIconButton
                    v-if="route.run?.publicUrl"
                    label="显示此服务商二维码"
                    size="compact"
                    @click="openQR(tunnel, route.run)"
                  >
                    <QrCode :size="15" />
                  </UiIconButton>
                  <UiIconButton
                    v-if="route.run?.publicUrl && isRunActive(route.run)"
                    label="检查此服务商健康度"
                    size="compact"
                    :class="{ spin: busy[`health:${route.run.id}`] }"
                    :disabled="busy[`health:${route.run.id}`]"
                    @click="checkRoute(tunnel, route.run)"
                  >
                    <Activity :size="15" />
                  </UiIconButton>
                </div>
              </div>
            </div>
          </div>

          <div class="tunnel-actions">
            <UiIconButton
              v-if="
                activeRouteCount(tunnel) > 0 &&
                activeRouteCount(tunnel) < configuredProviderIDs(tunnel).length
              "
              label="启动缺失路由"
              tone="start"
              :disabled="busy[tunnel.id] || !tunnel.isEnabled"
              @click="emit('start', tunnel.id)"
            >
              <Play :size="16" />
            </UiIconButton>
            <UiIconButton
              v-if="activeRouteCount(tunnel) > 0"
              label="更新全部公网链接"
              :disabled="busy[tunnel.id]"
              @click="emit('refresh', tunnel.id)"
            >
              <RefreshCw :size="16" />
            </UiIconButton>
            <UiIconButton
              v-if="activeRouteCount(tunnel) > 0"
              label="停止全部路由"
              :disabled="busy[tunnel.id]"
              @click="emit('stop', tunnel.id)"
            >
              <Square :size="15" />
            </UiIconButton>
            <UiIconButton
              v-else
              label="启动全部路由"
              tone="start"
              :disabled="busy[tunnel.id] || !tunnel.isEnabled"
              @click="emit('start', tunnel.id)"
            >
              <Play :size="16" />
            </UiIconButton>
            <UiIconButton
              :label="tunnel.isEnabled ? '停用隧道' : '启用隧道'"
              :tone="tunnel.isEnabled ? 'default' : 'start'"
              :class="{ 'icon-button--start': !tunnel.isEnabled }"
              :disabled="busy[tunnel.id]"
              @click="emit('toggleEnabled', tunnel.id, !tunnel.isEnabled)"
            >
              <Power :size="16" />
            </UiIconButton>
            <UiIconButton label="编辑隧道" @click="emit('edit', tunnel)">
              <Pencil :size="16" />
            </UiIconButton>
            <UiIconButton label="查看运行日志" @click="emit('logs', tunnel)">
              <ScrollText :size="16" />
            </UiIconButton>
            <UiIconButton
              v-if="nested && removable"
              label="删除此端口隧道"
              tone="danger"
              :disabled="busy[tunnel.id]"
              @click="emit('remove', tunnel.id)"
            >
              <Trash2 :size="16" />
            </UiIconButton>
          </div>
        </div>
      </div>
    </div>
  </article>
</template>
