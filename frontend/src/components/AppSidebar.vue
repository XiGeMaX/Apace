<script setup lang="ts">
import { RadioTower, Route, ScrollText, Settings2 } from "lucide-vue-next";
import { computed } from "vue";
import type { Component } from "vue";
import { useI18n } from "vue-i18n";
import type { ViewID } from "../types";
import UiButton from "../ui/UiButton.vue";

interface NavItem {
  id: ViewID;
  label: string;
  icon: Component;
  badge?: number;
  badgeTone?: "live" | "warn";
}

const props = defineProps<{
  active: ViewID;
  version: string;
  demoMode: boolean;
  tunnelCount: number;
  attentionCount: number;
}>();

const emit = defineEmits<{
  navigate: [view: ViewID];
}>();
const { t } = useI18n();

const navItems = computed<NavItem[]>(() => [
  {
    id: "tunnels" as const,
    label: t("nav.tunnels"),
    icon: Route,
    badge: props.tunnelCount,
    badgeTone: "live",
  },
  { id: "providers" as const, label: t("nav.providers"), icon: RadioTower },
  { id: "logs" as const, label: t("nav.logs"), icon: ScrollText },
  {
    id: "settings" as const,
    label: t("nav.settings"),
    icon: Settings2,
    badge: props.attentionCount,
    badgeTone: "warn",
  },
]);
</script>

<template>
  <aside class="app-sidebar">
    <div class="brand-lockup">
      <img class="brand-mark" src="/apace-logo.svg" alt="" aria-hidden="true" />
      <div>
        <strong>Apace</strong>
        <small>{{ $t("app.brandTagline") }}</small>
      </div>
    </div>

    <div class="sidebar-context">
      <span class="sidebar-context__label">{{ $t("app.publicRelay") }}</span>
      <span class="sidebar-context__value">{{ $t("app.localControl") }}</span>
    </div>

    <nav class="primary-nav" :aria-label="$t('app.mainNavigation')">
      <UiButton
        v-for="item in navItems"
        :key="item.id"
        variant="nav"
        class="nav-item"
        :aria-label="item.label"
        :title="item.label"
        :active="active === item.id"
        :class="{ 'nav-item--active': active === item.id }"
        :aria-current="active === item.id ? 'page' : undefined"
        @click="emit('navigate', item.id)"
      >
        <component :is="item.icon" :size="17" :stroke-width="1.8" aria-hidden="true" />
        <span class="nav-item__label">{{ item.label }}</span>
        <span
          v-if="item.badge"
          class="nav-item__badge"
          :class="`nav-item__badge--${item.badgeTone}`"
          aria-hidden="true"
        >
          {{ item.badge }}
        </span>
      </UiButton>
    </nav>

    <div class="sidebar-footer">
      <div class="sidebar-status">
        <span class="sidebar-status__dot" :class="{ 'sidebar-status__dot--demo': demoMode }"></span>
        <span>{{ demoMode ? $t("app.demoData") : $t("app.localBackend") }}</span>
      </div>
      <span class="machine-value">v{{ version }}</span>
    </div>
  </aside>
</template>
