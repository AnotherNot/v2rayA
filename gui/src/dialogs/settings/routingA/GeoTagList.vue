<script setup lang="ts">
import { useI18n } from "vue-i18n";
import type { GeoTag } from "@/api/types";

defineOptions({ name: "GeoTagList" });
const props = withDefaults(
  defineProps<{
    file: string;
    tags: GeoTag[];
    total: number;
    offset: number;
    limit: number;
    loading?: boolean;
    selected?: string[];
    allowAttrs?: boolean;
  }>(),
  { selected: undefined, allowAttrs: true },
);
const emit = defineEmits<{
  select: [tag: GeoTag];
  toggle: [tag: GeoTag];
  more: [];
}>();
const { t } = useI18n();
function isSelected(tag: GeoTag) {
  return props.selected?.includes(tag.name.toLowerCase()) ?? false;
}
</script>

<template>
  <div class="geo-tag-list">
    <v-progress-linear
      v-if="loading"
      indeterminate
      color="primary"
      class="mb-2"
      :aria-label="t('routingA.geoPicker.loading')"
    />
    <p
      v-if="!tags.length && !loading"
      class="geo-tag-list__empty md3-body-small"
      data-testid="geo-tags-empty"
    >
      {{ t("routingA.geoPicker.empty") }}
    </p>
    <v-list
      v-if="tags.length"
      density="compact"
      bg-color="surface-container-lowest"
      rounded="lg"
      class="geo-tag-list__items"
      :aria-label="t('routingA.geoPicker.categories')"
    >
      <v-list-item
        v-for="tag in tags"
        :key="tag.name"
        link
        :active="isSelected(tag)"
        :aria-current="isSelected(tag) ? 'true' : undefined"
        data-testid="geo-tag"
        @click="emit('select', tag)"
      >
        <template #prepend>
          <v-checkbox-btn
            :model-value="isSelected(tag)"
            :aria-label="t('routingA.geoPicker.selectTag', { tag: tag.name })"
            :title="t('routingA.geoPicker.selectTag', { tag: tag.name })"
            data-testid="geo-tag-check"
            @click.stop="emit('toggle', tag)"
          />
        </template>
        <div class="geo-tag-list__row">
          <div class="geo-tag-list__main">
            <span class="geo-tag-list__name md3-body-medium" dir="ltr">{{
              tag.name
            }}</span>
            <div
              v-if="allowAttrs && tag.attrs?.length"
              class="geo-tag-list__attrs"
            >
              <v-chip
                v-for="attr in tag.attrs"
                :key="attr"
                size="x-small"
                label
                variant="tonal"
                >{{ attr }}</v-chip
              >
            </div>
          </div>
          <span class="geo-tag-list__count md3-label-medium">{{
            t("routingA.geoPicker.count", { n: tag.count })
          }}</span>
        </div>
      </v-list-item>
    </v-list>
    <p
      v-if="offset && total"
      class="geo-tag-list__shown md3-label-medium"
      data-testid="geo-tags-shown"
    >
      {{ t("routingA.geoPicker.loaded", { shown: offset, total }) }}
    </p>
    <v-btn
      v-if="tags.length < total"
      variant="text"
      block
      :loading="loading"
      :disabled="loading"
      data-testid="geo-tags-more"
      @click="emit('more')"
      >{{ t("routingA.geoPicker.loadMore") }}</v-btn
    >
  </div>
</template>

<style scoped>
.geo-tag-list__items {
  max-height: 240px;
  overflow: auto;
}
.geo-tag-list__row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  min-width: 0;
}
.geo-tag-list__main {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-width: 0;
}
.geo-tag-list__name {
  overflow-wrap: anywhere;
}
.geo-tag-list__attrs {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.geo-tag-list__count {
  flex: none;
  color: rgb(var(--v-theme-outline));
}
.geo-tag-list__shown,
.geo-tag-list__empty {
  color: rgb(var(--v-theme-outline));
  margin-block: 6px;
}
</style>
