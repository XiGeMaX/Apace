<script setup lang="ts">
import { Braces, Copy, LoaderCircle, Play, Search } from "lucide-vue-next";
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { localizedErrorMessage } from "../lib/errors";
import {
  variableCategoryLabel,
  variableDescription,
} from "../lib/variable-catalog";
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
const { t } = useI18n();

const query = ref("");
const template = ref(
  "https://example.com/hook?version={system.app.version}&api={service.api.state}",
);
const destination = ref("url");
const result = ref<VariablePreviewResult>();
const error = ref("");
const previewing = ref(false);
const destinationOptions = computed(() => [
  { value: "text", label: t("variables.destination.text") },
  { value: "url", label: t("variables.destination.url") },
  { value: "url_component", label: t("variables.destination.urlComponent") },
  { value: "json", label: t("variables.destination.json") },
  { value: "header", label: t("variables.destination.header") },
  { value: "script_argument", label: t("variables.destination.scriptArgument") },
]);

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
function cacheLabel(state: string) {
  if (state === "none") return t("variables.cache.live");
  if (state === "snapshot") return t("variables.cache.snapshot");
  return state.toUpperCase();
}

function sensitivityLabel(value: string) {
  const key = `variables.sensitivity.${value}`;
  return t(key) === key ? value : t(key);
}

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
    error.value = localizedErrorMessage(previewError);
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
          :label="$t('variables.encodingTarget')"
        />
        <UiButton
          variant="secondary"
          size="compact"
          :disabled="previewing || !template.trim()"
          @click="runPreview"
        >
          <LoaderCircle v-if="previewing" class="spin" :size="15" aria-hidden="true" />
          <Play v-else :size="15" aria-hidden="true" />
          {{ $t("variables.evaluate") }}
        </UiButton>
      </div>
      <textarea
        v-model="template"
        class="variable-preview__input"
        rows="3"
        spellcheck="false"
        :aria-label="$t('variables.template')"
        :placeholder="$t('variables.templatePlaceholder')"
      ></textarea>
      <div v-if="result" class="variable-preview__result">
        <div class="variable-preview__result-heading">
          <span>{{ $t("variables.result") }}</span>
          <UiIconButton
            :label="$t('variables.copyResult')"
            size="compact"
            @click="emit('copy', result.output)"
          >
            <Copy :size="14" />
          </UiIconButton>
        </div>
        <pre>{{ result.output }}</pre>
        <div v-if="result.traces.length" class="variable-preview__traces">
          <span v-for="trace in result.traces" :key="`${trace.key}-${trace.start}`">
            {{ trace.key }}
            <small>{{ trace.type }} · {{ cacheLabel(trace.cacheState) }}</small>
          </span>
        </div>
      </div>
      <p v-if="error" class="field-error" role="alert">{{ error }}</p>
    </div>

    <div class="variable-catalog">
      <div class="variable-catalog__heading">
        <span>
          <Braces :size="15" aria-hidden="true" />
          <strong>{{ $t("variables.catalog") }}</strong>
          <small>{{ $t("variables.catalogCount", { count: filtered.length }) }}</small>
        </span>
        <label class="variable-search">
          <Search :size="14" aria-hidden="true" />
          <UiInput
            v-model="query"
            :placeholder="$t('variables.filter')"
            :aria-label="$t('variables.filter')"
          />
        </label>
      </div>

      <div class="variable-catalog__groups">
        <section v-for="[category, entries] in groups" :key="category">
          <h4>{{ variableCategoryLabel(entries[0]!) }}</h4>
          <button
            v-for="variable in entries"
            :key="variable.key"
            type="button"
            class="variable-row"
            :aria-label="$t('variables.copyVariable', { token: variable.token })"
            @click="
              emit(
                'copy',
                variable.token,
                $t('variables.copiedVariable', { token: variable.token }),
              )
            "
          >
            <code>{{ variable.token }}</code>
            <span>{{ variableDescription(variable) }}</span>
            <small>
              {{ variable.type }}
              <b>{{ cacheLabel(variable.cachePolicy) }}</b>
              <b>{{ sensitivityLabel(variable.sensitivity) }}</b>
            </small>
            <Copy :size="13" aria-hidden="true" />
          </button>
        </section>
      </div>
      <p v-if="!filtered.length" class="variable-catalog__empty">
        {{ $t("variables.noMatches") }}
      </p>
    </div>
  </div>
</template>
