<script setup lang="ts">
import { RadioTower, Route, ScrollText, Settings2 } from "lucide-vue-next";
import { computed } from "vue";
import type { Component } from "vue";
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

const navItems = computed<NavItem[]>(() => [
  {
    id: "tunnels" as const,
    label: "隧道",
    icon: Route,
    badge: props.tunnelCount,
    badgeTone: "live",
  },
  { id: "providers" as const, label: "服务商", icon: RadioTower },
  { id: "logs" as const, label: "运行日志", icon: ScrollText },
  {
    id: "settings" as const,
    label: "设置",
    icon: Settings2,
    badge: props.attentionCount,
    badgeTone: "warn",
  },
]);
</script>

<template>
  <aside class="app-sidebar">
    <div class="brand-lockup">
      <div class="brand-mark" aria-hidden="true">
        <span></span>
        <span></span>
        <span></span>
      </div>
      <div>
        <strong>Apace</strong>
        <small>快速隧道</small>
      </div>
    </div>

    <div class="sidebar-context">
      <span class="sidebar-context__label">公网中继</span>
      <span class="sidebar-context__value">本机控制</span>
    </div>

    <nav class="primary-nav" aria-label="主导航">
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
        <span>{{ demoMode ? "演示数据" : "本地后端" }}</span>
      </div>
      <span class="machine-value">v{{ version }}</span>
    </div>
  </aside>
</template>
