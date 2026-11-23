<script setup lang="ts">
import { Braces, RadioTower, Route, ScrollText, Settings2 } from "lucide-vue-next";
import type { ViewID } from "../types";
import UiButton from "../ui/UiButton.vue";

defineProps<{
  active: ViewID;
  version: string;
  demoMode: boolean;
}>();

const emit = defineEmits<{
  navigate: [view: ViewID];
}>();

const navItems = [
  { id: "tunnels" as const, label: "隧道", icon: Route },
  { id: "providers" as const, label: "服务商", icon: RadioTower },
  { id: "logs" as const, label: "运行日志", icon: ScrollText },
  { id: "api" as const, label: "API", icon: Braces },
  { id: "settings" as const, label: "设置", icon: Settings2 },
];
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
        <span>{{ item.label }}</span>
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
