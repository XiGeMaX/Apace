<script setup lang="ts">
import { Database, HardDrive, Info, LockKeyhole, MonitorSmartphone } from "lucide-vue-next";
import type { APISettings } from "../types";
import StatusMark from "./StatusMark.vue";

defineProps<{
  version: string;
  lastLocalURL: string;
  api: APISettings;
  demoMode: boolean;
}>();
</script>

<template>
  <section class="view">
    <header class="view-header">
      <div>
        <h1>设置</h1>
        <p>本地存储、平台说明和运行边界。</p>
      </div>
    </header>

    <div class="settings-section">
      <div class="section-heading">
        <div>
          <h2>本地目标</h2>
          <p>新建隧道时默认填入最近一次保存的穿透地址。</p>
        </div>
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><HardDrive :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>最近使用的地址</strong>
          <span>保存到 SQLite，并随隧道配置一起恢复。</span>
        </div>
        <code class="machine-value">{{ lastLocalURL }}</code>
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><Database :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>运行与日志数据</strong>
          <span>数据库、核心文件和 Token 都保存在当前用户的数据目录。</span>
        </div>
        <span class="setting-value">SQLite · WAL</span>
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><LockKeyhole :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>REST API</strong>
          <span>桌面模式默认关闭，无头模式默认开启并只监听回环地址。</span>
        </div>
        <StatusMark
          :label="api.enabled ? '已启用' : '已停用'"
          :tone="api.state === 'RUNNING' ? 'live' : 'idle'"
          compact
        />
      </div>
    </div>

    <div class="settings-section">
      <div class="section-heading">
        <div>
          <h2>应用</h2>
          <p>同一套 Go 服务同时驱动桌面界面和无头 API。</p>
        </div>
        <StatusMark :label="demoMode ? '演示数据' : '本地运行'" :tone="demoMode ? 'warn' : 'live'" compact />
      </div>
      <div class="setting-row">
        <div class="setting-row__icon"><MonitorSmartphone :size="18" aria-hidden="true" /></div>
        <div class="setting-row__copy">
          <strong>跨平台构建</strong>
          <span>支持 macOS、Windows 和 Linux；使用系统 WebView。</span>
        </div>
        <span class="setting-value machine-value">v{{ version }}</span>
      </div>
    </div>

    <div class="release-note">
      <div class="release-note__icon"><Info :size="20" aria-hidden="true" /></div>
      <div>
        <h3>未签名发布版本</h3>
        <p>
          macOS 版本未经公证，Windows 版本未经代码签名。系统可能显示 Gatekeeper 或
          SmartScreen 提示；下载后可使用发布页提供的 SHA-256 文件核验产物。
        </p>
      </div>
    </div>
  </section>
</template>
