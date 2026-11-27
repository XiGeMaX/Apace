<script setup lang="ts">
import {
  Moon,
  RadioTower,
  Route,
  ScrollText,
  Settings2,
  Sun,
} from "lucide-vue-next";
import { computed } from "vue";
import type { Component } from "vue";
import { useI18n } from "vue-i18n";
import { resolvedTheme, toggleTheme } from "../lib/theme";
import type { ViewID } from "../types";
import UiButton from "../ui/UiButton.vue";
import UiIconButton from "../ui/UiIconButton.vue";

interface NavItem {
  id: ViewID;
  label: string;
  icon: Component;
}

defineProps<{
  active: ViewID;
  version: string;
  demoMode: boolean;
}>();

const emit = defineEmits<{
  navigate: [view: ViewID];
}>();
const { t } = useI18n();
const darkMode = computed(() => resolvedTheme.value === "dark");
const themeLabel = computed(() =>
  darkMode.value ? t("app.useLightTheme") : t("app.useDarkTheme"),
);

const navItems = computed<NavItem[]>(() => [
  { id: "tunnels", label: t("nav.tunnels"), icon: Route },
  { id: "providers", label: t("nav.providers"), icon: RadioTower },
  { id: "logs", label: t("nav.logs"), icon: ScrollText },
  { id: "settings", label: t("nav.settings"), icon: Settings2 },
]);
</script>

<template>
  <header class="app-header">
    <div class="app-header__inner">
      <div class="brand-lockup">
        <img class="brand-mark" src="/apace-logo.svg" alt="" aria-hidden="true" />
        <div class="brand-lockup__copy">
          <strong>Apace</strong>
          <small>{{ $t("app.brandTagline") }}</small>
        </div>
      </div>

      <nav class="primary-nav" :aria-label="$t('app.mainNavigation')">
        <UiButton
          v-for="item in navItems"
          :key="item.id"
          variant="nav"
          class="nav-item"
          :class="{ 'nav-item--active': active === item.id }"
          :active="active === item.id"
          :aria-label="item.label"
          :aria-current="active === item.id ? 'page' : undefined"
          @click="emit('navigate', item.id)"
        >
          <component :is="item.icon" :size="16" :stroke-width="1.9" aria-hidden="true" />
          <span class="nav-item__label">{{ item.label }}</span>
        </UiButton>
      </nav>

      <div class="app-header__meta">
        <UiIconButton
          class="theme-toggle"
          :label="themeLabel"
          @click="toggleTheme"
        >
          <Sun v-if="darkMode" :size="16" aria-hidden="true" />
          <Moon v-else :size="16" aria-hidden="true" />
        </UiIconButton>
        <span
          class="runtime-chip"
          :class="{ 'runtime-chip--demo': demoMode }"
          :title="demoMode ? $t('app.demoData') : $t('app.localBackend')"
        >
          <span class="runtime-chip__dot" aria-hidden="true"></span>
          {{ demoMode ? $t("app.demoData") : $t("app.localBackend") }}
        </span>
        <span class="version-label machine-value">v{{ version }}</span>
      </div>
    </div>
  </header>
</template>
