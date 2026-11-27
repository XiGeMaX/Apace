<script setup lang="ts">
import {
  Activity,
  ArrowUpRight,
  ChevronDown,
  Copy,
  LoaderCircle,
  Pencil,
  Power,
  QrCode,
  RefreshCw,
  Trash2,
} from "lucide-vue-next";
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import {
  aggregateRunLabel,
  aggregateRunTone,
  configuredProviderIDs,
  displayUrl,
  healthRouteKey,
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
import type { Provider, ProviderId, TunnelProfile, TunnelRun } from "../types";
import StatusMark from "./StatusMark.vue";
import UiButton from "../ui/UiButton.vue";
import UiIconButton from "../ui/UiIconButton.vue";

const props = withDefaults(
  defineProps<{
    tunnel: TunnelProfile;
    providers: Provider[];
    busy: Record<string, boolean>;
    healthPending: Record<string, number>;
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
  copy: [url: string];
  open: [url: string];
  toggleEnabled: [id: string, enabled: boolean];
  refresh: [id: string];
  refreshProvider: [id: string, providerId: ProviderId];
  health: [id: string, runId?: string];
  remove: [id: string];
  removeProvider: [id: string, providerId: ProviderId];
}>();
const { t } = useI18n();

const expanded = ref(false);
let known = false;
const providerEnabled = computed(
  () => new Map(props.providers.map((provider) => [provider.id, provider.isEnabled !== false])),
);
const tunnelActionBusy = computed(
  () =>
    Boolean(
      props.busy[props.tunnel.id] ||
        props.busy[toggleBusyKey(props.tunnel.id)] ||
        props.busy[refreshBusyKey(props.tunnel.id)],
    ),
);
const tunnelToggleBusy = computed(() => Boolean(props.busy[toggleBusyKey(props.tunnel.id)]));
const tunnelRefreshBusy = computed(() => Boolean(props.busy[refreshBusyKey(props.tunnel.id)]));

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
  return port === undefined ? t("tunnels.entry.defaultPort") : `:${port}`;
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

function routeStateLabel(tunnel: TunnelProfile, providerId: ProviderId, run?: TunnelRun) {
  if (!isProviderEnabled(providerId)) {
    return t("tunnels.entry.providerDisabled");
  }
  return routeRunLabel(run, tunnel.isEnabled);
}

function routeTone(tunnel: TunnelProfile, providerId: ProviderId, run?: TunnelRun) {
  if (!isProviderEnabled(providerId)) return "idle";
  if (isRunActive(run)) return runTone(run?.state, tunnel.isEnabled);
  if (run?.state === "ERROR") return "error";
  return "idle";
}

function isProviderEnabled(providerId: ProviderId) {
  return providerEnabled.value.get(providerId) !== false;
}

function providerRefreshKey(tunnel: TunnelProfile, providerId: ProviderId) {
  return `refresh-provider:${tunnel.id}:${providerId}`;
}

function toggleBusyKey(tunnelId: string) {
  return `toggle:${tunnelId}`;
}

function refreshBusyKey(tunnelId: string) {
  return `refresh:${tunnelId}`;
}

function refreshProvider(tunnel: TunnelProfile, providerId: ProviderId) {
  emit("refreshProvider", tunnel.id, providerId);
}

function copyURL(url?: string) {
  if (url) emit("copy", url);
}

function openURL(url?: string) {
  if (url) emit("open", url);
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

function isHealthPending(providerId: ProviderId) {
  return Boolean(props.healthPending[healthRouteKey(props.tunnel.id, providerId)]);
}

function isStatic(tunnel: TunnelProfile) {
  return tunnel.sourceType === "STATIC";
}

function originLabel(tunnel: TunnelProfile) {
  return isStatic(tunnel)
    ? t("tunnels.entry.originStatic")
    : t("tunnels.entry.originLocal");
}

function originValue(tunnel: TunnelProfile) {
  return isStatic(tunnel)
    ? tunnel.staticSite?.entryPath || t("tunnels.entry.waitingSite")
    : displayUrl(tunnel.localUrl, 42);
}

function sourceMeta(tunnel: TunnelProfile) {
  const site = tunnel.staticSite;
  if (!site) return t("tunnels.entry.staticWebService");
  return t("tunnels.entry.fileCountMeta", {
    count: site.fileCount,
    size: formatFileSize(site.totalSize),
  });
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
          <span v-if="isStatic(tunnel)" class="tunnel-source-badge">
            {{ $t("tunnels.entry.staticBadge") }}
          </span>
          <StatusMark
            :label="aggregateRunLabel(tunnel)"
            :tone="aggregateRunTone(tunnel)"
            compact
          />
        </div>
        <p v-if="isStatic(tunnel)" class="tunnel-static-origin">
          <span>{{ $t("tunnels.entry.entry") }}</span>
          <code>{{ tunnel.staticSite?.entryPath || $t("tunnels.entry.waitingSite") }}</code>
          <span>·</span>
          <span>{{ sourceMeta(tunnel) }}</span>
        </p>
        <p v-else class="machine-value">{{ tunnel.localUrl }}</p>
        <p class="tunnel-route-count">
          {{ $t("tunnels.entry.routeCount", { count: configuredProviderIDs(tunnel).length }) }}
          <span aria-hidden="true">/</span>
          {{ tunnel.healthPath }}
        </p>
      </div>

      <div class="tunnel-entry__summary">
        <div class="tunnel-provider-marks" aria-hidden="true">
          <span
            v-for="route in routesFor(tunnel)"
            :key="route.providerId"
            :class="`tunnel-provider-mark--${routeTone(tunnel, route.providerId, route.run)}`"
            :title="providerNames[route.providerId]"
          >
            {{ providerMarks[route.providerId] }}
          </span>
        </div>
        <span class="tunnel-entry__route-status">
          {{
            $t("tunnels.entry.activeRoutes", {
              active: activeRouteCount(tunnel),
              total: routesFor(tunnel).length,
            })
          }}
        </span>
      </div>

      <div class="tunnel-entry__header-actions">
        <UiIconButton
          :label="$t('tunnels.entry.editTunnel')"
          size="compact"
          :disabled="tunnelActionBusy"
          @click="emit('edit', tunnel)"
        >
          <Pencil :size="15" />
        </UiIconButton>

        <Transition name="tunnel-action">
          <UiIconButton
            v-if="tunnel.isEnabled"
            :label="$t('tunnels.entry.refreshAllLinks')"
            size="compact"
            :disabled="tunnelActionBusy"
            :aria-busy="tunnelRefreshBusy"
            @click="emit('refresh', tunnel.id)"
          >
            <RefreshCw :class="{ spin: tunnelRefreshBusy }" :size="15" />
          </UiIconButton>
        </Transition>

        <UiIconButton
          v-if="removable"
          :label="$t('tunnels.entry.deleteTunnel')"
          tone="danger"
          size="compact"
          :disabled="tunnelActionBusy"
          @click="emit('remove', tunnel.id)"
        >
          <Trash2 :size="15" />
        </UiIconButton>

        <span class="tunnel-entry__action-divider" aria-hidden="true"></span>

        <UiIconButton
          class="tunnel-power"
          :class="{ 'tunnel-power--on': tunnel.isEnabled }"
          :label="
            tunnel.isEnabled
              ? $t('tunnels.entry.disableTunnel')
              : $t('tunnels.entry.enableTunnel')
          "
          :tone="tunnel.isEnabled ? 'default' : 'start'"
          size="compact"
          :aria-pressed="tunnel.isEnabled"
          :aria-busy="tunnelToggleBusy"
          :disabled="tunnelActionBusy"
          @click="emit('toggleEnabled', tunnel.id, !tunnel.isEnabled)"
        >
          <LoaderCircle v-if="tunnelToggleBusy" class="spin" :size="16" />
          <Power v-else :size="16" />
        </UiIconButton>

        <UiIconButton
          class="tunnel-disclosure"
          :label="
            expanded
              ? $t('tunnels.entry.collapse', { name: tunnel.name })
              : $t('tunnels.entry.expand', { name: tunnel.name })
          "
          size="compact"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          <ChevronDown
            class="tunnel-disclosure__icon"
            :class="{ 'tunnel-disclosure__icon--open': expanded }"
            :size="17"
          />
        </UiIconButton>
      </div>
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
                  `provider-route--${routeTone(tunnel, route.providerId, route.run)}`,
                  {
                    'provider-route--selected': isRunActive(route.run),
                    'provider-route--disabled': !isProviderEnabled(route.providerId),
                  },
                ]"
              >
                <div class="provider-route__identity">
                  <b>{{ providerMarks[route.providerId] }}</b>
                  <span>
                    <strong>{{ providerNames[route.providerId] }}</strong>
                    <small>{{ routeStateLabel(tunnel, route.providerId, route.run) }}</small>
                  </span>
                </div>

                <div class="provider-route__endpoint">
                  <UiButton
                    v-if="
                      tunnel.isEnabled &&
                      isProviderEnabled(route.providerId) &&
                      isRunActive(route.run) &&
                      route.run?.publicUrl
                    "
                    variant="inline"
                    class="public-link machine-value"
                    :title="route.run.publicUrl"
                    :aria-label="
                      $t('tunnels.entry.openProviderLink', {
                        provider: providerNames[route.providerId],
                      })
                    "
                    @click="openURL(route.run.publicUrl)"
                  >
                    <span class="public-link__text">{{ displayUrl(route.run.publicUrl, 52) }}</span>
                    <ArrowUpRight :size="13" aria-hidden="true" />
                  </UiButton>
                  <span
                    v-else-if="isStarting(route.providerId, tunnel)"
                    class="public-link public-link--pending"
                  >
                    <LoaderCircle class="spin" :size="13" aria-hidden="true" />
                    {{ $t("tunnels.entry.waitingProvider") }}
                  </span>
                  <span v-else-if="route.run?.lastError" class="provider-route__fault">
                    {{ $t("errors.tunnelRunFailed") }}
                  </span>
                  <span v-else class="public-link public-link--pending">
                    {{
                      tunnel.isEnabled
                        ? $t("tunnels.entry.noEntry")
                        : $t("tunnels.entry.tunnelDisabled")
                    }}
                  </span>
                </div>

                <div
                  class="provider-route__health"
                  :aria-hidden="!isProviderEnabled(route.providerId)"
                >
                  <template v-if="isProviderEnabled(route.providerId)">
                    <template v-if="isHealthPending(route.providerId)">
                      <strong
                        class="health-score health-score--pending"
                        :aria-label="$t('healthState.checking')"
                      >
                        <LoaderCircle class="spin" :size="15" aria-hidden="true" />
                      </strong>
                      <span>{{ $t("healthState.checking") }}</span>
                    </template>
                    <template v-else>
                      <strong :class="healthClass(route.run)">
                        {{ route.run?.healthScore ?? "—" }}
                      </strong>
                      <span>
                        {{ healthLabel(route.run?.healthState) }}
                        <template v-if="route.run?.lastHealthAt">
                          · {{ relativeTime(route.run.lastHealthAt) }}
                        </template>
                      </span>
                    </template>
                  </template>
                </div>

                <div class="provider-route__actions">
                  <UiIconButton
                    v-if="
                      tunnel.isEnabled &&
                      isProviderEnabled(route.providerId) &&
                      isRunActive(route.run) &&
                      route.run?.publicUrl
                    "
                    :label="$t('tunnels.entry.copyProviderLink')"
                    size="compact"
                    @click="copyURL(route.run.publicUrl)"
                  >
                    <Copy :size="15" />
                  </UiIconButton>
                  <UiIconButton
                    v-if="
                      tunnel.isEnabled &&
                      isProviderEnabled(route.providerId) &&
                      isRunActive(route.run) &&
                      route.run?.publicUrl
                    "
                    :label="$t('tunnels.entry.showProviderQr')"
                    size="compact"
                    @click="openQR(tunnel, route.run)"
                  >
                    <QrCode :size="15" />
                  </UiIconButton>
                  <UiIconButton
                    v-if="
                      isProviderEnabled(route.providerId) &&
                      route.run?.publicUrl &&
                      isRunActive(route.run)
                    "
                    :label="$t('tunnels.entry.checkProviderHealth')"
                    size="compact"
                    :class="{ spin: busy[`health:${route.run.id}`] }"
                    :disabled="
                      busy[`health:${route.run.id}`] ||
                      isHealthPending(route.providerId)
                    "
                    @click="checkRoute(tunnel, route.run)"
                  >
                    <Activity :size="15" />
                  </UiIconButton>
                  <UiIconButton
                    v-if="
                      tunnel.isEnabled &&
                      isProviderEnabled(route.providerId) &&
                      configuredProviderIDs(tunnel).length > 1
                    "
                    :label="
                      $t('tunnels.entry.refreshProviderLink', {
                        provider: providerNames[route.providerId],
                      })
                    "
                    size="compact"
                    :aria-busy="Boolean(busy[providerRefreshKey(tunnel, route.providerId)])"
                    :disabled="
                      tunnelActionBusy ||
                      busy[providerRefreshKey(tunnel, route.providerId)]
                    "
                    @click="refreshProvider(tunnel, route.providerId)"
                  >
                    <RefreshCw
                      :class="{ spin: busy[providerRefreshKey(tunnel, route.providerId)] }"
                      :size="15"
                    />
                  </UiIconButton>
                  <UiIconButton
                    v-if="configuredProviderIDs(tunnel).length > 1"
                    :label="
                      $t('tunnels.entry.removeProvider', {
                        provider: providerNames[route.providerId],
                      })
                    "
                    tone="danger"
                    size="compact"
                    :disabled="
                      tunnelActionBusy ||
                      busy[providerRefreshKey(tunnel, route.providerId)]
                    "
                    @click="emit('removeProvider', tunnel.id, route.providerId)"
                  >
                    <Trash2 :size="15" />
                  </UiIconButton>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </article>
</template>
