<script setup lang="ts">
import {
  Moon,
  RadioTower,
  Route,
  ScrollText,
  Settings2,
  Sun,
  SunMoon,
} from "lucide-vue-next";
import { computed, useTemplateRef } from "vue";
import type { Component } from "vue";
import { useI18n } from "vue-i18n";
import { useSlidingIndicator } from "../composables/useSlidingIndicator";
import {
  nextThemePreference,
  systemTheme,
  themePreference,
  toggleTheme,
} from "../lib/theme";
import type { ViewID } from "../types";
import UiButton from "../ui/UiButton.vue";
import UiIconButton from "../ui/UiIconButton.vue";

interface NavItem {
  id: ViewID;
  label: string;
  icon: Component;
}

const props = defineProps<{
  active: ViewID;
}>();

const emit = defineEmits<{
  navigate: [view: ViewID];
}>();
const { t } = useI18n();
const nextPreference = computed(() =>
  nextThemePreference(themePreference.value, systemTheme.value),
);
const themeLabel = computed(() => {
  const mode =
    themePreference.value === "system"
      ? t("app.themeFollowSystem")
      : themePreference.value === "light"
        ? t("app.themeFixedLight")
        : t("app.themeFixedDark");
  const action =
    nextPreference.value === "system"
      ? t("app.useSystemTheme")
      : nextPreference.value === "light"
        ? t("app.useLightTheme")
        : t("app.useDarkTheme");
  return `${mode} · ${action}`;
});
const primaryNav = useTemplateRef<HTMLElement>("primaryNav");
const navIndicator = useTemplateRef<HTMLElement>("navIndicator");
const { indicatorReady } = useSlidingIndicator({
  container: primaryNav,
  indicator: navIndicator,
  itemSelector: ".nav-item",
  activeSelector: '[aria-current="page"]',
  activeKey: () => props.active,
});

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

      <nav
        ref="primaryNav"
        class="primary-nav"
        :aria-label="$t('app.mainNavigation')"
      >
        <span
          ref="navIndicator"
          class="nav-indicator"
          :class="{ 'nav-indicator--ready': indicatorReady }"
          aria-hidden="true"
        ></span>
        <UiButton
          v-for="item in navItems"
          :key="item.id"
          variant="nav"
          class="nav-item"
          :class="{ 'nav-item--active': active === item.id }"
          :data-view="item.id"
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
          <SunMoon
            v-if="themePreference === 'system'"
            :size="16"
            aria-hidden="true"
          />
          <Sun
            v-else-if="themePreference === 'light'"
            :size="16"
            aria-hidden="true"
          />
          <Moon v-else :size="16" aria-hidden="true" />
        </UiIconButton>
      </div>
    </div>
  </header>
</template>
