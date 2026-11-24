<script setup lang="ts">
import { Braces, Copy, LoaderCircle, Play, Search } from "lucide-vue-next";
import { computed, ref } from "vue";
import type {
  VariableCatalogEntry,
  VariablePreviewInput,
  VariablePreviewResult,
} from "../types";
import UiButton from "../ui/UiButton.vue";
import UiIconButton from "../ui/UiIconButton.vue";
import UiInput from "../ui/UiInput.vue";
import UiSelect from "../ui/UiSelect.vue";

const props = defineProps<{
  variables: VariableCatalogEntry[];
  tunnelId?: string;
  preview: (input: VariablePreviewInput) => Promise<VariablePreviewResult>;
}>();

const emit = defineEmits<{
  copy: [value: string, label?: string];
}>();

const query = ref("");
const template = ref(
  "https://example.com/hook?version={system.app.version}&api={service.api.state}",
);
const destination = ref("url");
const result = ref<VariablePreviewResult>();
const error = ref("");
const previewing = ref(false);
const destinationOptions = [
  { value: "text", label: "纯文本" },
  { value: "url", label: "完整 URL" },
  { value: "url_component", label: "URL 参数" },
  { value: "json", label: "JSON 值" },
  { value: "header", label: "HTTP Header" },
  { value: "script_argument", label: "脚本参数" },
];

const filtered = computed(() => {
  const needle = query.value.trim().toLocaleLowerCase();
  if (!needle) return props.variables;
  return props.variables.filter(
    (variable) =>
      variable.key.toLocaleLowerCase().includes(needle) ||
      variable.description.toLocaleLowerCase().includes(needle) ||
      variable.category.toLocaleLowerCase().includes(needle),
  );
});
const groups = computed(() => {
  const grouped = new Map<string, VariableCatalogEntry[]>();
  for (const variable of filtered.value) {
    const list = grouped.get(variable.category) ?? [];
    list.push(variable);
    grouped.set(variable.category, list);
  }
  return [...grouped.entries()];
});
const cacheLabel: Record<string, string> = {
  none: "实时",
  ttl: "TTL",
  snapshot: "快照",
};
const sensitivityLabel: Record<string, string> = {
  public: "公开",
  internal: "内部",
  secret: "敏感",
};

async function runPreview() {
  if (!template.value.trim() || previewing.value) return;
  previewing.value = true;
  error.value = "";
  try {
    result.value = await props.preview({
      tunnelId: props.tunnelId,
      template: template.value,
      destination: destination.value,
    });
  } catch (previewError) {
    result.value = undefined;
    error.value =
      previewError instanceof Error ? previewError.message : String(previewError);
  } finally {
    previewing.value = false;
  }
}
</script>

<template>
  <div class="variable-inspector">
    <div class="variable-preview">
      <div class="variable-preview__controls">
        <UiSelect
          v-model="destination"
          :options="destinationOptions"
          label="变量编码目标"
        />
        <UiButton
          variant="secondary"
          size="compact"
          :disabled="previewing || !template.trim()"
          @click="runPreview"
        >
          <LoaderCircle v-if="previewing" class="spin" :size="15" aria-hidden="true" />
          <Play v-else :size="15" aria-hidden="true" />
          求值
        </UiButton>
      </div>
      <textarea
        v-model="template"
        class="variable-preview__input"
        rows="3"
        spellcheck="false"
        aria-label="变量模板"
        placeholder="输入包含 {variable} 的模板"
      ></textarea>
      <div v-if="result" class="variable-preview__result">
        <div class="variable-preview__result-heading">
          <span>求值结果</span>
          <UiIconButton label="复制求值结果" size="compact" @click="emit('copy', result.output)">
            <Copy :size="14" />
          </UiIconButton>
        </div>
        <pre>{{ result.output }}</pre>
        <div v-if="result.traces.length" class="variable-preview__traces">
          <span v-for="trace in result.traces" :key="`${trace.key}-${trace.start}`">
            {{ trace.key }}
            <small>{{ trace.type }} · {{ cacheLabel[trace.cacheState] ?? trace.cacheState }}</small>
          </span>
        </div>
      </div>
      <p v-if="error" class="field-error" role="alert">{{ error }}</p>
    </div>

    <div class="variable-catalog">
      <div class="variable-catalog__heading">
        <span>
          <Braces :size="15" aria-hidden="true" />
          <strong>变量目录</strong>
          <small>{{ filtered.length }} 个可注册变量</small>
        </span>
        <label class="variable-search">
          <Search :size="14" aria-hidden="true" />
          <UiInput v-model="query" placeholder="筛选变量" aria-label="筛选变量" />
        </label>
      </div>

      <div class="variable-catalog__groups">
        <section v-for="[category, entries] in groups" :key="category">
          <h4>{{ category }}</h4>
          <button
            v-for="variable in entries"
            :key="variable.key"
            type="button"
            class="variable-row"
            :aria-label="`复制变量 ${variable.token}`"
            @click="emit('copy', variable.token, `已复制 ${variable.token}`)"
          >
            <code>{{ variable.token }}</code>
            <span>{{ variable.description }}</span>
            <small>
              {{ variable.type }}
              <b>{{ cacheLabel[variable.cachePolicy] ?? variable.cachePolicy }}</b>
              <b>{{ sensitivityLabel[variable.sensitivity] ?? variable.sensitivity }}</b>
            </small>
            <Copy :size="13" aria-hidden="true" />
          </button>
        </section>
      </div>
      <p v-if="!filtered.length" class="variable-catalog__empty">没有匹配的变量。</p>
    </div>
  </div>
</template>
