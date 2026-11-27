<script setup lang="ts">
import { ChevronDown, LoaderCircle, Plus, Server } from "lucide-vue-next";
import { computed, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { localizedErrorMessage } from "../lib/errors";
import {
  activeTunnelRuns,
  configuredProviderIDs,
  isRunActive,
  latestRunMap,
  providerNames,
  routeRunLabel,
  runTone,
} from "../lib/format";
import {
  defaultHostTunnelName,
  hostTargetFromUrl,
  localUrlForHost,
  localUrlPort,
  parsePortList,
  type HostTarget,
} from "../lib/tunnel-host";
import type {
  CreateTunnelInput,
  Provider,
  TunnelProfile,
  TunnelRun,
} from "../types";
import StatusMark from "./StatusMark.vue";
import TunnelEntry from "./TunnelEntry.vue";
import UiButton from "../ui/UiButton.vue";
import UiIconButton from "../ui/UiIconButton.vue";
import UiInput from "../ui/UiInput.vue";

const props = defineProps<{
  tunnels: TunnelProfile[];
  providers: Provider[];
  busy: Record<string, boolean>;
  healthPending: Record<string, number>;
  activeCount: number;
  routeOnlineCount: number;
  attentionCount: number;
  createTunnels: (inputs: CreateTunnelInput[]) => Promise<void>;
}>();

const emit = defineEmits<{
  create: [];
  edit: [tunnel: TunnelProfile];
  qr: [tunnel: TunnelProfile, run: TunnelRun];
  copy: [url: string];
  open: [url: string];
  toggleEnabled: [id: string, enabled: boolean];
  refresh: [id: string];
  refreshProvider: [id: string, providerId: TunnelProfile["providerId"]];
  health: [id: string, runId?: string];
  remove: [id: string];
  removeProvider: [id: string, providerId: TunnelProfile["providerId"]];
}>();
const { t } = useI18n();

interface GroupMetrics {
  routeCount: number;
  activeRoutes: number;
  onlineRoutes: number;
  activePorts: number;
  enabledPorts: number;
  hasError: boolean;
}

interface HostGroup {
  kind: "host";
  key: string;
  target: HostTarget;
  tunnels: TunnelProfile[];
  representative: TunnelProfile;
  metrics: GroupMetrics;
  tone: "live" | "warn" | "error" | "idle";
  statusLabel: string;
}

interface StandaloneGroup {
  kind: "single";
  key: string;
  tunnel: TunnelProfile;
}

interface RouteSignal {
  key: string;
  tone: "live" | "warn" | "error" | "idle";
  label: string;
}

type TunnelGroup = HostGroup | StandaloneGroup;

const ordered = computed(() =>
  [...props.tunnels].sort((left, right) => {
    const leftActive = activeTunnelRuns(left).length ? 0 : 1;
    const rightActive = activeTunnelRuns(right).length ? 0 : 1;
    return leftActive - rightActive;
  }),
);

const groups = computed<TunnelGroup[]>(() => {
  const hostGroups = new Map<
    string,
    { target: HostTarget; tunnels: TunnelProfile[] }
  >();
  const standalone: StandaloneGroup[] = [];

  for (const tunnel of ordered.value) {
    const target =
      tunnel.sourceType === "LOCAL" ? hostTargetFromUrl(tunnel.localUrl) : undefined;
    if (target) {
      const existing = hostGroups.get(target.key);
      if (existing) {
        existing.tunnels.push(tunnel);
      } else {
        hostGroups.set(target.key, { target, tunnels: [tunnel] });
      }
    } else {
      standalone.push({ kind: "single", key: `tunnel:${tunnel.id}`, tunnel });
    }
  }

  const hosts = [...hostGroups.values()].map((group): HostGroup => {
    const tunnels = [...group.tunnels].sort((left, right) => {
      return (localUrlPort(left.localUrl) ?? 0) - (localUrlPort(right.localUrl) ?? 0);
    });
    const metrics = groupMetrics(tunnels);
    return {
      kind: "host",
      key: group.target.key,
      target: group.target,
      tunnels,
      representative: representativeTunnel(tunnels),
      metrics,
      tone: groupTone(metrics),
      statusLabel: groupStatusLabel(metrics),
    };
  });

  return [...hosts, ...standalone].sort((left, right) => groupRank(left) - groupRank(right));
});

const routeSignals = computed<RouteSignal[]>(() =>
  ordered.value.flatMap((tunnel) => {
    const runs = latestRunMap(tunnel);
    return configuredProviderIDs(tunnel).map((providerId) => {
      const run = runs.get(providerId);
      const label = routeRunLabel(run, tunnel.isEnabled);
      return {
        key: `${tunnel.id}:${providerId}`,
        tone: runTone(run?.state, tunnel.isEnabled),
        label: `${tunnel.name} · ${providerNames[providerId]} · ${label}`,
      };
    });
  }),
);

const routeSignalSummary = computed(() => {
  const degraded = routeSignals.value.filter(
    (signal) => signal.tone === "warn" || signal.tone === "error",
  ).length;
  return t("tunnels.routesSummary", {
    total: routeSignals.value.length,
    online: props.routeOnlineCount,
    attention: degraded,
  });
});

const expandedHostKeys = ref<string[]>([]);
const knownHostKeys = new Set<string>();
let groupsHydrated = false;

watch(
  () =>
    groups.value
      .filter((group): group is HostGroup => group.kind === "host")
      .map(
        (group) =>
          `${group.key}:${group.metrics.activeRoutes > 0 ? "active" : "resting"}`,
      )
      .join("|"),
  () => {
    const hosts = groups.value.filter(
      (group): group is HostGroup => group.kind === "host",
    );
    const inventory = new Set(hosts.map((group) => group.key));
    const next = expandedHostKeys.value.filter((key) => inventory.has(key));

    for (const group of hosts) {
      const isNew = !knownHostKeys.has(group.key);
      knownHostKeys.add(group.key);
      if (
        isNew &&
        (!groupsHydrated || group.metrics.activeRoutes > 0) &&
        !next.includes(group.key)
      ) {
        next.push(group.key);
      }
    }
    for (const key of knownHostKeys) {
      if (!inventory.has(key)) knownHostKeys.delete(key);
    }
    expandedHostKeys.value = next;
    groupsHydrated = true;
  },
  { immediate: true },
);

const portDrafts = reactive<Record<string, string>>({});
const portErrors = reactive<Record<string, string>>({});
const addingHostKey = ref("");

function groupMetrics(tunnels: TunnelProfile[]): GroupMetrics {
  const metrics: GroupMetrics = {
    routeCount: 0,
    activeRoutes: 0,
    onlineRoutes: 0,
    activePorts: 0,
    enabledPorts: 0,
    hasError: false,
  };

  for (const tunnel of tunnels) {
    const runs = latestRunMap(tunnel);
    let portActive = false;
    if (tunnel.isEnabled) metrics.enabledPorts += 1;

    for (const providerId of configuredProviderIDs(tunnel)) {
      const run = runs.get(providerId);
      metrics.routeCount += 1;
      if (isRunActive(run)) {
        metrics.activeRoutes += 1;
        portActive = true;
      }
      if (run?.state === "ONLINE") metrics.onlineRoutes += 1;
      if (run?.state === "ERROR") metrics.hasError = true;
    }
    if (portActive) metrics.activePorts += 1;
  }
  return metrics;
}

function representativeTunnel(tunnels: TunnelProfile[]): TunnelProfile {
  return [...tunnels].sort((left, right) => {
    const leftActive = activeTunnelRuns(left).length > 0 ? 0 : 1;
    const rightActive = activeTunnelRuns(right).length > 0 ? 0 : 1;
    if (leftActive !== rightActive) return leftActive - rightActive;
    if (left.isEnabled !== right.isEnabled) return left.isEnabled ? -1 : 1;
    return (localUrlPort(left.localUrl) ?? 0) - (localUrlPort(right.localUrl) ?? 0);
  })[0]!;
}

function groupTone(metrics: GroupMetrics): HostGroup["tone"] {
  if (metrics.activeRoutes === 0) return metrics.hasError ? "error" : "idle";
  if (
    metrics.activeRoutes === metrics.routeCount &&
    metrics.onlineRoutes === metrics.routeCount
  ) {
    return "live";
  }
  return "warn";
}

function groupStatusLabel(metrics: GroupMetrics): string {
  if (metrics.routeCount === 0) return t("tunnels.noRoutes");
  if (metrics.activeRoutes === 0) {
    return t("runState.routesWaiting", { count: metrics.routeCount });
  }
  return t("tunnels.routesReady", {
    active: metrics.activeRoutes,
    total: metrics.routeCount,
  });
}

function groupRank(group: TunnelGroup): number {
  if (group.kind === "single") return activeTunnelRuns(group.tunnel).length ? 0 : 2;
  if (group.metrics.activeRoutes > 0) return 0;
  if (group.metrics.enabledPorts > 0) return 1;
  return 2;
}

function isHostExpanded(group: HostGroup) {
  return expandedHostKeys.value.includes(group.key);
}

function toggleHost(group: HostGroup) {
  expandedHostKeys.value = isHostExpanded(group)
    ? expandedHostKeys.value.filter((key) => key !== group.key)
    : [...expandedHostKeys.value, group.key];
}

function hostPath(group: HostGroup): string {
  const path = new URL(group.target.baseUrl).pathname;
  return path === "/" ? "" : path;
}

function setPortDraft(key: string, value: string | number) {
  portDrafts[key] = String(value);
  if (portErrors[key]) portErrors[key] = "";
}

async function addHostPorts(group: HostGroup) {
  if (addingHostKey.value || props.busy.create) return;
  const parsed = parsePortList(portDrafts[group.key] ?? "");
  if (parsed.invalid.length) {
    portErrors[group.key] = t("tunnels.invalidPorts", {
      ports: parsed.invalid.join(", "),
    });
    return;
  }
  if (!parsed.ports.length) {
    portErrors[group.key] = t("tunnels.portInputRequired");
    return;
  }

  const existingPorts = new Set(
    group.tunnels
      .map((tunnel) => localUrlPort(tunnel.localUrl))
      .filter((port): port is number => port !== undefined),
  );
  const duplicates = parsed.ports.filter((port) => existingPorts.has(port));
  if (duplicates.length) {
    portErrors[group.key] = t("tunnels.duplicatePorts", {
      ports: duplicates.join(", "),
    });
    return;
  }

  const source = group.representative;
  const providerIds = configuredProviderIDs(source);
  if (!providerIds.length) {
    portErrors[group.key] = t("tunnels.noProviderRoutes");
    return;
  }

  const inputs = parsed.ports.map(
    (port): CreateTunnelInput => ({
      name: defaultHostTunnelName(group.target, port),
      sourceType: "LOCAL",
      localUrl: localUrlForHost(group.target, port),
      providerId: providerIds[0]!,
      providerIds,
      autoStart: source.autoStart,
      healthPath: source.healthPath,
      healthIntervalSeconds: source.healthIntervalSeconds,
      expectedStatusMin: source.expectedStatusMin,
      expectedStatusMax: source.expectedStatusMax,
    }),
  );

  addingHostKey.value = group.key;
  portErrors[group.key] = "";
  try {
    await props.createTunnels(inputs);
    portDrafts[group.key] = "";
  } catch (error) {
    portErrors[group.key] = localizedErrorMessage(error);
  } finally {
    if (addingHostKey.value === group.key) addingHostKey.value = "";
  }
}
</script>

<template>
  <section class="view view--tunnels">
    <header class="view-header">
      <div class="view-header__copy">
        <h1 id="active-view-title">{{ $t("tunnels.title") }}</h1>
        <p v-if="tunnels.length">
          {{ $t("tunnels.onlineGroups", { count: activeCount }) }}
          <template v-if="routeOnlineCount">
            · {{ $t("tunnels.routeCount", { count: routeOnlineCount }) }}
          </template>
          <template v-if="attentionCount">
            · {{ $t("tunnels.attentionGroups", { count: attentionCount }) }}
          </template>
        </p>
        <p v-else>{{ $t("tunnels.emptyIntro") }}</p>
      </div>
      <div class="view-header__actions">
        <StatusMark
          v-if="tunnels.length"
          :label="
            attentionCount
              ? $t('tunnels.attentionLabel', { count: attentionCount })
              : $t('tunnels.stableLabel')
          "
          :tone="attentionCount ? 'warn' : 'live'"
          compact
        />
        <UiButton variant="primary" @click="emit('create')">
          <Plus class="button-plus" :size="16" aria-hidden="true" />
          {{ $t("tunnels.create") }}
        </UiButton>
      </div>
    </header>

    <div v-if="groups.length" class="tunnel-ledger">
      <div class="signal-deck" role="img" :aria-label="routeSignalSummary">
        <div class="signal-deck__heading">
          <strong>{{ $t("tunnels.signalTitle") }}</strong>
          <span class="machine-value">
            {{
              $t("tunnels.onlineCount", {
                online: routeOnlineCount,
                total: routeSignals.length,
              })
            }}
          </span>
        </div>
        <div class="signal-deck__track" aria-hidden="true">
          <span
            v-for="signal in routeSignals"
            :key="signal.key"
            :class="`signal-deck__tick signal-deck__tick--${signal.tone}`"
            :title="signal.label"
          ></span>
        </div>
        <div class="signal-deck__legend" aria-hidden="true">
          <span>
            <i class="signal-deck__key signal-deck__key--live"></i>
            {{ $t("tunnels.legendOnline") }}
          </span>
          <span>
            <i class="signal-deck__key signal-deck__key--warn"></i>
            {{ $t("tunnels.legendAttention") }}
          </span>
          <span>
            <i class="signal-deck__key signal-deck__key--idle"></i>
            {{ $t("tunnels.legendIdle") }}
          </span>
        </div>
      </div>

      <template v-for="group in groups" :key="group.key">
        <article
          v-if="group.kind === 'host'"
          class="host-group"
          :class="{
            'host-group--active': group.metrics.activeRoutes > 0,
            'host-group--expanded': isHostExpanded(group),
          }"
        >
          <header class="host-group__header">
            <div class="host-group__identity">
              <span class="host-group__glyph" aria-hidden="true">
                <Server :size="17" />
              </span>
              <div class="host-group__copy">
                <div class="host-group__name-line">
                  <h2 :title="group.target.hostname">{{ group.target.hostname }}</h2>
                  <span class="host-group__protocol">
                    {{ group.target.protocol.replace(":", "") }}
                  </span>
                </div>
                <p>
                  <span>{{ $t("tunnels.portCount", { count: group.tunnels.length }) }}</span>
                  <span aria-hidden="true">·</span>
                  <span>{{ $t("tunnels.onlinePorts", { count: group.metrics.activePorts }) }}</span>
                  <template v-if="hostPath(group)">
                    <span aria-hidden="true">·</span>
                    <code>{{ hostPath(group) }}</code>
                  </template>
                </p>
              </div>
            </div>

            <div class="host-group__summary">
              <StatusMark
                :label="group.statusLabel"
                :tone="group.tone"
                compact
              />
              <span>
                {{
                  $t("tunnels.enabledCount", {
                    enabled: group.metrics.enabledPorts,
                    total: group.tunnels.length,
                  })
                }}
              </span>
            </div>

            <UiIconButton
              class="host-group__disclosure"
              :label="
                isHostExpanded(group)
                  ? $t('tunnels.collapseHost', { host: group.target.hostname })
                  : $t('tunnels.expandHost', { host: group.target.hostname })
              "
              :aria-expanded="isHostExpanded(group)"
              @click="toggleHost(group)"
            >
              <ChevronDown
                class="host-group__disclosure-icon"
                :class="{ 'host-group__disclosure-icon--open': isHostExpanded(group) }"
                :size="18"
              />
            </UiIconButton>
          </header>

          <div
            class="host-group__details"
            :class="{ 'host-group__details--collapsed': !isHostExpanded(group) }"
            :aria-hidden="!isHostExpanded(group)"
            :inert="!isHostExpanded(group)"
          >
            <div class="host-group__details-inner">
              <div class="host-group__content">
                <div class="host-port-add">
                  <div class="host-port-add__copy">
                    <strong>{{ $t("tunnels.quickPorts") }}</strong>
                    <small>
                      {{
                        $t("tunnels.quickPortsHint", {
                          name: group.representative.name,
                        })
                      }}
                    </small>
                    <p v-if="portErrors[group.key]" role="alert">
                      {{ portErrors[group.key] }}
                    </p>
                  </div>
                  <div class="host-port-add__control">
                    <span aria-hidden="true">:</span>
                    <UiInput
                      :model-value="portDrafts[group.key] ?? ''"
                      input-mode="numeric"
                      placeholder="3000"
                      :aria-label="$t('tunnels.addPortForHost', { host: group.target.hostname })"
                      :disabled="Boolean(addingHostKey) || busy.create"
                      @update:model-value="(value) => setPortDraft(group.key, value)"
                      @keydown.enter.prevent="addHostPorts(group)"
                    />
                    <UiButton
                      variant="secondary"
                      :disabled="Boolean(addingHostKey) || busy.create"
                      @click="addHostPorts(group)"
                    >
                      <LoaderCircle
                        v-if="addingHostKey === group.key"
                        class="spin"
                        :size="15"
                        aria-hidden="true"
                      />
                      <Plus v-else :size="15" aria-hidden="true" />
                      {{ $t("tunnels.addPort") }}
                    </UiButton>
                  </div>
                </div>

                <div class="host-group__ports">
                  <TunnelEntry
                    v-for="tunnel in group.tunnels"
                    :key="tunnel.id"
                    :tunnel="tunnel"
                    :providers="providers"
                    :busy="busy"
                    :health-pending="healthPending"
                    nested
                    removable
                    @edit="(item) => emit('edit', item)"
                    @qr="(item, run) => emit('qr', item, run)"
                    @copy="(url) => emit('copy', url)"
                    @open="(url) => emit('open', url)"
                    @toggle-enabled="(id, enabled) => emit('toggleEnabled', id, enabled)"
                    @refresh="(id) => emit('refresh', id)"
                    @refresh-provider="(id, providerId) => emit('refreshProvider', id, providerId)"
                    @health="(id, runId) => emit('health', id, runId)"
                    @remove="(id) => emit('remove', id)"
                    @remove-provider="(id, providerId) => emit('removeProvider', id, providerId)"
                  />
                </div>
              </div>
            </div>
          </div>
        </article>

        <TunnelEntry
          v-else
          :tunnel="group.tunnel"
          :providers="providers"
          :busy="busy"
          :health-pending="healthPending"
          removable
          @edit="(item) => emit('edit', item)"
          @qr="(item, run) => emit('qr', item, run)"
          @copy="(url) => emit('copy', url)"
          @open="(url) => emit('open', url)"
          @toggle-enabled="(id, enabled) => emit('toggleEnabled', id, enabled)"
          @refresh="(id) => emit('refresh', id)"
          @refresh-provider="(id, providerId) => emit('refreshProvider', id, providerId)"
          @health="(id, runId) => emit('health', id, runId)"
          @remove="(id) => emit('remove', id)"
          @remove-provider="(id, providerId) => emit('removeProvider', id, providerId)"
        />
      </template>
    </div>

    <div v-else class="empty-state">
      <div class="empty-state__diagram" aria-hidden="true"><i></i><span></span><i></i></div>
      <h2>{{ $t("tunnels.noTunnelsTitle") }}</h2>
      <p>{{ $t("tunnels.noTunnelsBody") }}</p>
      <UiButton variant="primary" @click="emit('create')">
        {{ $t("tunnels.create") }}
      </UiButton>
    </div>
  </section>
</template>
