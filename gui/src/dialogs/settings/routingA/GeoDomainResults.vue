<script setup lang="ts">
import { useI18n } from "vue-i18n";
import type { GeoDomainsResponse, GeoOccurrence } from "@/api/types";

defineOptions({ name: "GeoDomainResults" });
defineProps<{
  result: GeoDomainsResponse | null;
  loading?: boolean;
}>();
const emit = defineEmits<{
  "select-tag": [payload: { file: string; tag: string }];
}>();
const { t } = useI18n();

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
function occurrenceKey(occurrence: GeoOccurrence) {
  return [
    occurrence.tag,
    occurrence.type ?? "",
    (occurrence.attrs ?? []).join(","),
  ].join("\u0000");
}
function occurrenceHint(occurrence: GeoOccurrence) {
  const parts = [];
  if (occurrence.type) parts.push(typeLabel(occurrence.type));
  if (occurrence.attrs?.length) parts.push(occurrence.attrs.join("@"));
  return parts.join(" · ");
}
</script>

<template>
  <div class="geo-domain-results">
    <v-progress-linear
      v-if="loading"
      indeterminate
      color="primary"
      class="mb-2"
      :aria-label="t('routingA.geoPicker.loading')"
    />
    <p
      v-if="!result && !loading"
      class="geo-domain-results__empty md3-body-small"
      data-testid="geo-domains-hint"
    >
      {{ t("routingA.geoPicker.domainMinQuery") }}
    </p>
    <p
      v-else-if="result && !result.matches.length && !loading"
      class="geo-domain-results__empty md3-body-small"
      data-testid="geo-domains-empty"
    >
      {{ t("routingA.geoPicker.noResults") }}
    </p>
    <v-list
      v-if="result?.matches.length"
      density="compact"
      bg-color="surface-container-lowest"
      rounded="lg"
      class="geo-domain-results__items"
      :aria-label="t('routingA.geoPicker.domains')"
    >
      <v-list-item
        v-for="match in result.matches"
        :key="match.domain"
        data-testid="geo-domain"
      >
        <div class="geo-domain-results__match">
          <span class="geo-domain-results__domain md3-body-medium" dir="ltr">{{
            match.domain
          }}</span>
          <div class="geo-domain-results__occurrences">
            <v-chip
              v-for="occurrence in match.occurrences"
              :key="occurrenceKey(occurrence)"
              size="small"
              label
              variant="tonal"
              tabindex="0"
              :title="occurrenceHint(occurrence)"
              data-testid="geo-domain-tag"
              @click="
                emit('select-tag', { file: result.file, tag: occurrence.tag })
              "
              @keydown.enter.prevent="
                emit('select-tag', { file: result.file, tag: occurrence.tag })
              "
              @keydown.space.prevent="
                emit('select-tag', { file: result.file, tag: occurrence.tag })
              "
            >
              <span dir="ltr">{{ occurrence.tag }}</span>
            </v-chip>
          </div>
        </div>
      </v-list-item>
    </v-list>
  </div>
</template>

<style scoped>
.geo-domain-results__items {
  max-height: 240px;
  overflow: auto;
}
.geo-domain-results__match {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-width: 0;
}
.geo-domain-results__domain {
  overflow-wrap: anywhere;
  font-family: ui-monospace, "Cascadia Mono", "Fira Mono", Menlo, monospace;
}
.geo-domain-results__occurrences {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.geo-domain-results__empty {
  color: rgb(var(--v-theme-outline));
  margin-block: 6px;
}
</style>
