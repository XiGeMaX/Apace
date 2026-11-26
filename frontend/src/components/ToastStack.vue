<script setup lang="ts">
import { CircleCheck, CircleX, Info, X } from "lucide-vue-next";
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { latestToasts } from "../lib/toast";
import type { ToastMessage } from "../types";
import UiIconButton from "../ui/UiIconButton.vue";

const props = defineProps<{ messages: ToastMessage[] }>();
const emit = defineEmits<{ dismiss: [id: number] }>();
const { t } = useI18n();
const visibleMessages = computed(() => latestToasts(props.messages));
</script>

<template>
  <div class="toast-stack" aria-live="polite" aria-atomic="false">
    <TransitionGroup tag="div" name="toast" class="toast-stack__list">
      <article
        v-for="message in visibleMessages"
        :key="message.id"
        class="toast"
        :class="`toast--${message.tone}`"
        :role="message.tone === 'error' ? 'alert' : 'status'"
      >
        <span class="toast__icon" aria-hidden="true">
          <CircleCheck v-if="message.tone === 'success'" :size="17" />
          <CircleX v-else-if="message.tone === 'error'" :size="17" />
          <Info v-else :size="17" />
        </span>
        <div class="toast__copy">
          <strong :title="message.title">{{ message.title }}</strong>
          <span v-if="message.detail" :title="message.detail">{{ message.detail }}</span>
        </div>
        <UiIconButton
          :label="$t('toasts.dismiss')"
          size="compact"
          @click="emit('dismiss', message.id)"
        >
          <X :size="15" />
        </UiIconButton>
      </article>
    </TransitionGroup>
  </div>
</template>
