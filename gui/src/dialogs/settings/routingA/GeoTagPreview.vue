<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import type { GeoTagResponse } from "@/api/types";

defineOptions({ name: "GeoTagPreview" });
const props = withDefaults(
  defineProps<{
    page: GeoTagResponse | null;
    selectedAttrs: string[];
    loading?: boolean;
    allowAttrs?: boolean;
  }>(),
  { allowAttrs: true },
);
const emit = defineEmits<{ "toggle-attr": [attr: string]; more: [] }>();
const { t } = useI18n();
const attrs = computed(() => Object.keys(props.page?.attrs ?? {}).sort());

function typeLabel(type: string) {
  switch (type) {
    case "plain":
      return t("routingA.geoPicker.types.plain");
    case "regex":
      return t("routingA.geoPicker.types.regex");
    case "domain":
      return t("routingA.geoPicker.types.domain");
    case "full":
      return t("routingA.geoPicker.types.full");
    case "cidr":
      return t("routingA.geoPicker.types.cidr");
    default:
      return type;
  }
}
</script>

<template>
  <div class="geo-tag-preview">
    <v-progress-linear
      v-if="loading"
      indeterminate
      color="primary"
      class="mb-2"
      :aria-label="t('routingA.geoPicker.loading')"
    />
    <p v-if="!page && !loading" class="geo-tag-preview__empty md3-body-small">
      {{ t("routingA.geoPicker.noResults") }}
    </p>
    <template v-if="page">
      <header class="geo-tag-preview__header">
        <h3 class="geo-tag-preview__tag md3-title-small" dir="ltr">
          {{ page.tag }}
        </h3>
        <span class="geo-tag-preview__counts md3-label-medium">
          {{
            t("routingA.geoPicker.filteredCount", {
              filtered: page.filteredCount,
              total: page.count,
            })
          }}
        </span>
      </header>
      <div v-if="allowAttrs && attrs.length" class="geo-tag-preview__attrs">
        <span class="geo-tag-preview__label md3-label-medium">{{
          t("routingA.geoPicker.attrs")
        }}</span>
        <v-chip
          v-for="attr in attrs"
          :key="attr"
          size="small"
          label
          tabindex="0"
          :variant="selectedAttrs.includes(attr) ? 'flat' : 'outlined'"
          :color="selectedAttrs.includes(attr) ? 'primary' : undefined"
          :aria-pressed="selectedAttrs.includes(attr)"
          :title="
            t('routingA.geoPicker.attrCount', {
              attr,
              n: page.attrs?.[attr] ?? 0,
            })
          "
          data-testid="geo-attr-chip"
          @click="emit('toggle-attr', attr)"
          @keydown.enter.prevent="emit('toggle-attr', attr)"
          @keydown.space.prevent="emit('toggle-attr', attr)"
        >
          {{
            t("routingA.geoPicker.attrCount", {
              attr,
              n: page.attrs?.[attr] ?? 0,
            })
          }}
        </v-chip>
        <p class="geo-tag-preview__hint md3-body-small">
          {{ t("routingA.geoPicker.attrsHint") }}
        </p>
      </div>
      <p
        v-if="!page.entries.length && !loading"
        class="geo-tag-preview__empty md3-body-small"
        data-testid="geo-preview-empty"
      >
        {{ t("routingA.geoPicker.noResults") }}
      </p>
      <v-list
        v-else-if="page.entries.length"
        density="compact"
        bg-color="surface-container-lowest"
        rounded="lg"
        class="geo-tag-preview__items"
        :aria-label="t('routingA.geoPicker.entries')"
      >
        <v-list-item
          v-for="(entry, index) in page.entries"
          :key="`${entry.value}-${index}`"
          data-testid="geo-entry"
        >
          <div class="geo-tag-preview__row">
            <span class="geo-tag-preview__value md3-body-small" dir="ltr">{{
              entry.value
            }}</span>
            <span class="geo-tag-preview__badges">
              <v-chip v-if="entry.type" size="x-small" label variant="tonal">{{
                typeLabel(entry.type)
              }}</v-chip>
              <template v-if="allowAttrs">
                <v-chip
                  v-for="attr in entry.attrs ?? []"
                  :key="attr"
                  size="x-small"
                  label
                  variant="outlined"
                  >{{ attr }}</v-chip
                >
              </template>
            </span>
          </div>
        </v-list-item>
      </v-list>
      <v-btn
        v-if="page.entries.length < page.filteredCount"
        variant="text"
        block
        :loading="loading"
        :disabled="loading"
        data-testid="geo-preview-more"
        @click="emit('more')"
        >{{ t("routingA.geoPicker.loadMore") }}</v-btn
      >
    </template>
  </div>
</template>

<style scoped>
.geo-tag-preview__header {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 8px;
}
.geo-tag-preview__tag {
  margin: 0;
  overflow-wrap: anywhere;
}
.geo-tag-preview__counts {
  color: rgb(var(--v-theme-outline));
}
.geo-tag-preview__attrs {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-bottom: 10px;
}
.geo-tag-preview__label {
  color: rgb(var(--v-theme-outline));
}
.geo-tag-preview__hint {
  flex-basis: 100%;
  margin: 0;
  color: rgb(var(--v-theme-outline));
}
.geo-tag-preview__items {
  max-height: 240px;
  overflow: auto;
}
.geo-tag-preview__row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}
.geo-tag-preview__value {
  min-width: 0;
  overflow-wrap: anywhere;
  font-family: ui-monospace, "Cascadia Mono", "Fira Mono", Menlo, monospace;
}
.geo-tag-preview__badges {
  display: flex;
  flex: none;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 4px;
}
.geo-tag-preview__empty {
  color: rgb(var(--v-theme-outline));
  margin-block: 6px;
}
</style>
