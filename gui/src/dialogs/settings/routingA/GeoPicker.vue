<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useId } from "vue";
import { useI18n } from "vue-i18n";
import { mdiClose, mdiContentCopy, mdiMagnify } from "@mdi/js";
import { getGeoAssets, getGeoDomains, getGeoTags, getGeoTag } from "@/api";
import type {
  GeoAsset,
  GeoDomainsResponse,
  GeoKind,
  GeoSelection,
  GeoSelectionItem,
  GeoTag,
  GeoTagResponse,
} from "@/api/types";
import { errorText } from "@/api/errors";
import { copyText } from "@/lib/clipboard";
import { useNotify } from "@/composables";
import GeoDomainResults from "./GeoDomainResults.vue";
import GeoTagList from "./GeoTagList.vue";
import GeoTagPreview from "./GeoTagPreview.vue";
import { geoExpression, normalizeAttrs } from "./geo";

defineOptions({ name: "GeoPicker" });
type PickerKind = "any" | GeoKind;
interface PickedGeo extends GeoSelectionItem {
  key: string;
}
const props = withDefaults(
  defineProps<{
    kind?: PickerKind;
    allowedFiles?: string[];
    allowAttrs?: boolean;
  }>(),
  {
    kind: "any",
    allowedFiles: undefined,
    allowAttrs: true,
  },
);
const emit = defineEmits<{ close: [selection?: GeoSelection] }>();
const { t, te } = useI18n();
const notify = useNotify();
const titleId = useId();

const SITE_FILES = ["geosite.dat", "LoyalsoldierSite.dat"];
const IP_FILES = ["geoip.dat"];
const TAG_LIMIT = 50;
const ENTRY_LIMIT = 50;
const DOMAIN_LIMIT = 50;
const SEARCH_DEBOUNCE = 200;
const COPIED_TIMEOUT = 1500;

function filesFor(kind: GeoKind): string[] {
  const names = kind === "site" ? SITE_FILES : IP_FILES;
  return props.allowedFiles
    ? names.filter((name) => props.allowedFiles!.includes(name))
    : names;
}
function kindForFile(file: string): GeoKind {
  const found = assets.value.find((asset) => asset.name === file);
  if (found) return found.kind;
  return file === "geoip.dat" ? "ip" : "site";
}

const assets = ref<GeoAsset[]>([]);
const assetsLoading = ref(false);
const assetsError = ref("");
const activeKind = ref<GeoKind>("site");
const activeFile = ref("");
const mode = ref<"tags" | "domains">("tags");
const q = ref("");
const selectedTag = ref<string | null>(null);
const selectedAttrs = ref<string[]>([]);
const selectedItems = ref<PickedGeo[]>([]);
const tags = ref<GeoTag[]>([]);
const tagTotal = ref(0);
const tagLoading = ref(false);
const listError = ref("");
const tagPage = ref<GeoTagResponse | null>(null);
const previewLoading = ref(false);
const previewError = ref("");
const domainResult = ref<GeoDomainsResponse | null>(null);
const domainLoading = ref(false);
const domainError = ref("");
const copied = ref(false);

const assetsByName = computed(
  () => new Map(assets.value.map((asset) => [asset.name, asset])),
);
function assetFor(file: string, kind: GeoKind): GeoAsset {
  return (
    assetsByName.value.get(file) ?? {
      name: file,
      kind,
      available: false,
      errorCode: "GEO_ASSET_MISSING",
    }
  );
}
const selectedAsset = computed(() => {
  const file = activeFile.value;
  if (!file) return undefined;
  return assetFor(file, kindForFile(file));
});
const available = computed(() => !!selectedAsset.value?.available);
const kindOfActive = computed<GeoKind>(() => kindForFile(activeFile.value));
const isSite = computed(() => kindOfActive.value === "site");
const hasSiteFiles = computed(() => filesFor("site").length > 0);
const hasIpFiles = computed(() => filesFor("ip").length > 0);
const fileItems = computed(() =>
  filesFor(activeKind.value).map((name) => {
    const item = assetFor(name, activeKind.value);
    return {
      title: name,
      value: name,
      props: item.available
        ? undefined
        : { subtitle: t("routingA.geoPicker.unavailable") },
    };
  }),
);
const assetError = computed(() => {
  const asset = selectedAsset.value;
  if (!asset || asset.available) return "";
  const code = asset.errorCode || "GEO_ASSET_MISSING";
  const key = `backend.${code}`;
  if (te(key)) return t(key, { file: asset.name });
  return code === "GEO_ASSET_UNREADABLE"
    ? t("routingA.geoPicker.assetUnreadable", { file: asset.name })
    : t("routingA.geoPicker.assetMissing", { file: asset.name });
});
const assetHint = computed(() =>
  selectedAsset.value?.errorCode === "GEO_ASSET_UNREADABLE"
    ? t("routingA.geoPicker.assetUnreadableHint")
    : t("routingA.geoPicker.assetMissingHint"),
);
function formatBytes(size: number | undefined): string {
  if (size === undefined) return "";
  if (size >= 1024 * 1024) return `${(size / (1024 * 1024)).toFixed(1)} MB`;
  if (size >= 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${size} B`;
}
function formatTime(mtime: string | undefined): string {
  if (!mtime) return "";
  const date = new Date(mtime);
  return Number.isNaN(date.getTime()) ? mtime : date.toLocaleString();
}
const assetInfo = computed(() => {
  const asset = selectedAsset.value;
  if (!asset?.available || !asset.size || !asset.mtime) return "";
  return t("routingA.geoPicker.assetInfo", {
    size: formatBytes(asset.size),
    time: formatTime(asset.mtime),
  });
});
const searchPlaceholder = computed(() =>
  mode.value === "tags"
    ? t("routingA.geoPicker.searchTags")
    : t("routingA.geoPicker.searchDomains"),
);
const currentError = computed(() =>
  mode.value === "tags" ? listError.value : domainError.value,
);
const selectedNames = computed(() =>
  selectedItems.value
    .filter((item) => item.file === activeFile.value)
    .map((item) => item.tag.toLowerCase()),
);
const expression = computed(() =>
  selectedItems.value.map((item) => item.expression).join(", "),
);
const canInsert = computed(
  () =>
    available.value &&
    selectedItems.value.length > 0 &&
    selectedItems.value.every(
      (item) => assetFor(item.file, item.kind).available,
    ),
);
const canMoreDomains = computed(
  () =>
    mode.value === "domains" &&
    !!domainResult.value &&
    domainResult.value.matches.length < domainResult.value.total,
);

let assetsSeq = 0;
let tagSeq = 0;
let previewSeq = 0;
let domainSeq = 0;
let searchTimer: ReturnType<typeof setTimeout> | undefined;
let copyTimer: ReturnType<typeof setTimeout> | undefined;

function clearSearchTimer() {
  if (searchTimer !== undefined) {
    clearTimeout(searchTimer);
    searchTimer = undefined;
  }
}
function clearCopyTimer() {
  if (copyTimer !== undefined) {
    clearTimeout(copyTimer);
    copyTimer = undefined;
  }
}
function itemKey(file: string, tag: string) {
  return `${file}\u0000${tag.toLowerCase()}`;
}
function findItem(file: string, tag: string) {
  const key = itemKey(file, tag);
  return selectedItems.value.find((item) => item.key === key);
}
function buildItem(
  kind: GeoKind,
  file: string,
  tag: string,
  attrs: string[],
): GeoSelectionItem {
  const list = props.allowAttrs ? normalizeAttrs(attrs) : [];
  return {
    kind,
    file,
    tag,
    attrs: list,
    expression: geoExpression(file, kind, tag, list),
  };
}
function addSelected(tag: string, attrs: string[]) {
  const file = activeFile.value;
  if (!file || !available.value) return;
  const existing = findItem(file, tag);
  const next = buildItem(kindOfActive.value, file, tag, attrs);
  if (existing) {
    selectedItems.value = selectedItems.value.map((item) =>
      item.key === existing.key
        ? { ...item, attrs: next.attrs, expression: next.expression }
        : item,
    );
    return;
  }
  selectedItems.value = [
    ...selectedItems.value,
    { key: itemKey(file, tag), ...next },
  ];
}
function updateSelectedAttrs(attrs: string[]) {
  if (!props.allowAttrs || !selectedTag.value || !activeFile.value) return;
  const item = findItem(activeFile.value, selectedTag.value);
  if (!item) return;
  const next = buildItem(item.kind, item.file, item.tag, attrs);
  selectedItems.value = selectedItems.value.map((entry) =>
    entry.key === item.key
      ? { ...entry, attrs: next.attrs, expression: next.expression }
      : entry,
  );
}
function removeSelected(key: string) {
  selectedItems.value = selectedItems.value.filter((item) => item.key !== key);
}
function clearSelected() {
  selectedItems.value = [];
}
function pickFile(kind: GeoKind): string {
  const names = filesFor(kind);
  return names.find((name) => assetFor(name, kind).available) ?? names[0] ?? "";
}
function cancelTags() {
  tagSeq++;
  tagLoading.value = false;
}
function cancelPreview() {
  previewSeq++;
  previewLoading.value = false;
  tagPage.value = null;
  previewError.value = "";
}
function cancelDomains() {
  domainSeq++;
  domainLoading.value = false;
}
function resetFileState() {
  clearSearchTimer();
  clearCopyTimer();
  q.value = "";
  selectedTag.value = null;
  selectedAttrs.value = [];
  tags.value = [];
  tagTotal.value = 0;
  tagPage.value = null;
  domainResult.value = null;
  listError.value = "";
  domainError.value = "";
  previewError.value = "";
  tagLoading.value = false;
  domainLoading.value = false;
  previewLoading.value = false;
  copied.value = false;
  tagSeq++;
  previewSeq++;
  domainSeq++;
}
function initializeSelection() {
  let kind: GeoKind = "site";
  if (props.kind === "site" || props.kind === "ip") kind = props.kind;
  else {
    const siteAvailable = filesFor("site").some(
      (name) => assetFor(name, "site").available,
    );
    const ipAvailable = filesFor("ip").some(
      (name) => assetFor(name, "ip").available,
    );
    kind = siteAvailable || !ipAvailable ? "site" : "ip";
  }
  activeKind.value = kind;
  activeFile.value = pickFile(kind);
  mode.value = "tags";
  resetFileState();
  loadCurrentList();
}
async function loadAssets() {
  const seq = ++assetsSeq;
  assetsLoading.value = true;
  assetsError.value = "";
  try {
    const res = await getGeoAssets();
    if (seq !== assetsSeq) return;
    assets.value = res.assets ?? [];
    initializeSelection();
  } catch (err) {
    if (seq !== assetsSeq) return;
    assetsError.value = errorText(err);
  } finally {
    if (seq === assetsSeq) assetsLoading.value = false;
  }
}
async function loadTags(append = false) {
  if (!available.value) return;
  const file = activeFile.value;
  const seq = ++tagSeq;
  const offset = append ? tags.value.length : 0;
  if (!append) {
    tags.value = [];
    tagTotal.value = 0;
    listError.value = "";
  }
  tagLoading.value = true;
  const trimmed = q.value.trim();
  try {
    const res = await getGeoTags({
      file,
      q: trimmed || undefined,
      limit: TAG_LIMIT,
      offset,
    });
    if (seq !== tagSeq) return;
    tags.value = append ? [...tags.value, ...res.tags] : res.tags;
    tagTotal.value = res.total;
  } catch (err) {
    if (seq !== tagSeq) return;
    listError.value = errorText(err);
    if (!append) {
      tags.value = [];
      tagTotal.value = 0;
    }
  } finally {
    if (seq === tagSeq) tagLoading.value = false;
  }
}
async function loadPreview(append = false) {
  const tag = selectedTag.value;
  if (!tag || !available.value) {
    cancelPreview();
    return;
  }
  const file = activeFile.value;
  const kind = kindOfActive.value;
  const seq = ++previewSeq;
  const offset = append ? (tagPage.value?.entries.length ?? 0) : 0;
  if (!append) {
    tagPage.value = null;
    previewError.value = "";
  }
  previewLoading.value = true;
  const trimmed = q.value.trim();
  try {
    const res = await getGeoTag({
      file,
      name: tag,
      attr:
        kind === "site" && selectedAttrs.value.length
          ? selectedAttrs.value.join("@")
          : undefined,
      q: kind === "site" && trimmed ? trimmed : undefined,
      limit: ENTRY_LIMIT,
      offset,
    });
    if (seq !== previewSeq) return;
    if (append && tagPage.value) {
      tagPage.value = {
        ...res,
        entries: [...tagPage.value.entries, ...res.entries],
      };
    } else tagPage.value = res;
  } catch (err) {
    if (seq !== previewSeq) return;
    previewError.value = errorText(err);
  } finally {
    if (seq === previewSeq) previewLoading.value = false;
  }
}
async function loadDomains(append = false) {
  if (!available.value || mode.value !== "domains") return;
  const trimmed = q.value.trim();
  if (kindOfActive.value !== "site" || trimmed.length < 2) {
    domainSeq++;
    domainResult.value = null;
    domainLoading.value = false;
    domainError.value = "";
    return;
  }
  const file = activeFile.value;
  const seq = ++domainSeq;
  const offset = append ? (domainResult.value?.matches.length ?? 0) : 0;
  if (!append) {
    domainResult.value = null;
    domainError.value = "";
  }
  domainLoading.value = true;
  try {
    const res = await getGeoDomains({
      file,
      q: trimmed,
      limit: DOMAIN_LIMIT,
      offset,
    });
    if (seq !== domainSeq) return;
    if (append && domainResult.value) {
      domainResult.value = {
        ...res,
        matches: [...domainResult.value.matches, ...res.matches],
      };
    } else domainResult.value = res;
  } catch (err) {
    if (seq !== domainSeq) return;
    domainError.value = errorText(err);
  } finally {
    if (seq === domainSeq) domainLoading.value = false;
  }
}
function loadCurrentList() {
  if (!available.value) return;
  if (mode.value === "tags") {
    cancelDomains();
    loadTags(false);
  } else if (q.value.trim().length >= 2) {
    cancelTags();
    loadDomains(false);
  } else {
    cancelTags();
    loadDomains(false);
  }
}
function selectKind(value: unknown) {
  if (value !== "site" && value !== "ip") return;
  const kind: GeoKind = value;
  if (props.kind !== "any" || kind === activeKind.value) return;
  if (!filesFor(kind).length) return;
  activeKind.value = kind;
  activeFile.value = pickFile(kind);
  if (kind === "ip") mode.value = "tags";
  resetFileState();
  loadCurrentList();
}
function selectFile(value: unknown) {
  if (typeof value !== "string" || !value || value === activeFile.value) return;
  const file = value;
  if (!filesFor(kindForFile(file)).includes(file)) return;
  activeFile.value = file;
  if (kindForFile(file) === "ip") mode.value = "tags";
  resetFileState();
  loadCurrentList();
}
function setMode(value: unknown) {
  if (value !== "tags" && value !== "domains") return;
  const next = value;
  if (next === mode.value) return;
  if (next === "domains" && !isSite.value) return;
  mode.value = next;
  selectedTag.value = null;
  selectedAttrs.value = [];
  tagPage.value = null;
  previewError.value = "";
  previewSeq++;
  previewLoading.value = false;
  tags.value = [];
  tagTotal.value = 0;
  listError.value = "";
  domainResult.value = null;
  domainError.value = "";
  tagLoading.value = false;
  domainLoading.value = false;
  tagSeq++;
  domainSeq++;
  if (next === "tags") loadTags(false);
  else loadDomains(false);
}
function setQuery(value: unknown) {
  q.value = typeof value === "string" ? value : "";
  clearSearchTimer();
  searchTimer = setTimeout(() => {
    searchTimer = undefined;
    applyQuery();
  }, SEARCH_DEBOUNCE);
}
function applyQuery() {
  if (!available.value) return;
  if (selectedTag.value) {
    const item = findItem(activeFile.value, selectedTag.value);
    selectedAttrs.value = props.allowAttrs && item ? [...item.attrs] : [];
  } else {
    selectedAttrs.value = [];
  }
  if (mode.value === "tags") {
    cancelDomains();
    loadTags(false);
  } else {
    cancelTags();
    loadDomains(false);
  }
  if (selectedTag.value) loadPreview(false);
  else cancelPreview();
}
function selectTag(tag: GeoTag) {
  if (!available.value) return;
  const existing = findItem(activeFile.value, tag.name);
  if (selectedTag.value === tag.name && tagPage.value) {
    if (!existing) addSelected(tag.name, selectedAttrs.value);
    return;
  }
  if (existing) {
    selectedAttrs.value = props.allowAttrs ? [...existing.attrs] : [];
  } else {
    selectedAttrs.value = [];
    addSelected(tag.name, []);
  }
  selectedTag.value = tag.name;
  tagPage.value = null;
  previewError.value = "";
  loadPreview(false);
}
function toggleTag(tag: GeoTag) {
  if (!available.value) return;
  const existing = findItem(activeFile.value, tag.name);
  if (existing) {
    removeSelected(existing.key);
    return;
  }
  const attrs =
    props.allowAttrs && selectedTag.value === tag.name
      ? selectedAttrs.value
      : [];
  addSelected(tag.name, attrs);
  if (selectedTag.value !== tag.name) {
    selectedTag.value = tag.name;
    selectedAttrs.value = [];
    tagPage.value = null;
    previewError.value = "";
    loadPreview(false);
  }
}
function toggleAttr(attr: string) {
  if (!selectedTag.value || !props.allowAttrs) return;
  selectedAttrs.value = selectedAttrs.value.includes(attr)
    ? selectedAttrs.value.filter((item) => item !== attr)
    : [...selectedAttrs.value, attr];
  updateSelectedAttrs(selectedAttrs.value);
  tagPage.value = null;
  previewError.value = "";
  loadPreview(false);
}
function previewTagFromDomain(payload: { file: string; tag: string }) {
  if (payload.file !== activeFile.value) return;
  if (!available.value) return;
  const existing = findItem(activeFile.value, payload.tag);
  if (existing) {
    selectedAttrs.value = props.allowAttrs ? [...existing.attrs] : [];
  } else {
    selectedAttrs.value = [];
    addSelected(payload.tag, []);
  }
  selectedTag.value = payload.tag;
  tagPage.value = null;
  previewError.value = "";
  loadPreview(false);
}
function insert() {
  if (!canInsert.value || !selectedItems.value.length) return;
  const items = selectedItems.value.map((item) => ({
    kind: item.kind,
    file: item.file,
    tag: item.tag,
    attrs: [...item.attrs],
    expression: item.expression,
  }));
  const first = items[0];
  emit("close", items.length === 1 ? first : { ...first, selections: items });
}
async function copy() {
  if (!expression.value) return;
  try {
    await copyText(expression.value);
    copied.value = true;
    clearCopyTimer();
    copyTimer = setTimeout(() => {
      copied.value = false;
      copyTimer = undefined;
    }, COPIED_TIMEOUT);
  } catch (err) {
    notify.warning(errorText(err));
  }
}

onMounted(loadAssets);
onBeforeUnmount(() => {
  clearSearchTimer();
  clearCopyTimer();
  assetsSeq++;
  tagSeq++;
  previewSeq++;
  domainSeq++;
});
</script>

<template>
  <v-card class="geo-picker" :aria-labelledby="titleId">
    <v-card-title :id="titleId" class="md3-headline-small px-6 pt-6">
      {{ t("routingA.geoPicker.title") }}
    </v-card-title>
    <v-card-text class="px-6">
      <v-progress-linear
        v-if="assetsLoading"
        indeterminate
        color="primary"
        :aria-label="t('routingA.geoPicker.loading')"
      />
      <v-alert
        v-else-if="assetsError"
        type="error"
        variant="tonal"
        density="compact"
        class="mb-3"
        data-testid="geo-assets-error"
      >
        <div>{{ assetsError }}</div>
        <v-btn
          variant="text"
          size="small"
          data-testid="geo-assets-retry"
          @click="loadAssets"
          >{{ t("routingA.geoPicker.retry") }}</v-btn
        >
      </v-alert>
      <template v-else>
        <div class="geo-picker__controls">
          <v-btn-toggle
            v-if="props.kind === 'any'"
            :model-value="activeKind"
            mandatory
            variant="tonal"
            divided
            :aria-label="t('routingA.geoPicker.kind')"
            @update:model-value="selectKind"
          >
            <v-btn value="site" :disabled="!hasSiteFiles">{{
              t("routingA.geoPicker.site")
            }}</v-btn>
            <v-btn value="ip" :disabled="!hasIpFiles">{{
              t("routingA.geoPicker.ip")
            }}</v-btn>
          </v-btn-toggle>
          <v-select
            :model-value="activeFile"
            :items="fileItems"
            :label="t('routingA.geoPicker.file')"
            density="compact"
            hide-details
            class="geo-picker__file"
            data-testid="geo-file"
            @update:model-value="selectFile"
          />
        </div>
        <p
          v-if="assetInfo"
          class="geo-picker__meta md3-body-small"
          data-testid="geo-asset-info"
        >
          {{ assetInfo }}. {{ t("routingA.geoPicker.coreSkew") }}
        </p>
        <v-alert
          v-if="!available"
          type="warning"
          variant="tonal"
          density="compact"
          class="mb-3"
          data-testid="geo-asset-error"
        >
          <div>{{ assetError }}</div>
          <div class="md3-body-small">{{ assetHint }}</div>
        </v-alert>
        <section
          v-if="selectedItems.length"
          class="geo-picker__selected"
          :aria-label="t('routingA.geoPicker.selected')"
          data-testid="geo-selected"
        >
          <div class="geo-picker__selected-head">
            <span
              class="geo-picker__selected-count md3-label-large"
              data-testid="geo-selected-count"
            >
              {{ t("common.selectedCount", selectedItems.length) }}
            </span>
            <v-btn
              variant="text"
              size="small"
              data-testid="geo-selected-clear"
              @click="clearSelected"
              >{{ t("routingA.geoPicker.clear") }}</v-btn
            >
          </div>
          <div class="geo-picker__selected-chips">
            <v-chip
              v-for="item in selectedItems"
              :key="item.key"
              size="small"
              label
              variant="tonal"
              data-testid="geo-selected-chip"
            >
              <span dir="ltr">{{ item.expression }}</span>
              <v-btn
                :icon="mdiClose"
                size="20"
                variant="text"
                :aria-label="
                  t('routingA.geoPicker.removeTag', { tag: item.tag })
                "
                :title="t('routingA.geoPicker.removeTag', { tag: item.tag })"
                data-testid="geo-selected-remove"
                @click="removeSelected(item.key)"
              />
            </v-chip>
          </div>
        </section>
        <div class="geo-picker__search">
          <v-text-field
            :model-value="q"
            :label="t('routingA.geoPicker.search')"
            :placeholder="searchPlaceholder"
            :prepend-inner-icon="mdiMagnify"
            density="compact"
            hide-details
            clearable
            dir="ltr"
            class="geo-picker__search-field"
            :disabled="!available"
            data-testid="geo-search"
            @update:model-value="setQuery"
          />
          <v-btn-toggle
            v-if="isSite"
            :model-value="mode"
            mandatory
            variant="tonal"
            divided
            :aria-label="t('routingA.geoPicker.mode')"
            :disabled="!available"
            @update:model-value="setMode"
          >
            <v-btn value="tags" size="small">{{
              t("routingA.geoPicker.modeTags")
            }}</v-btn>
            <v-btn value="domains" size="small">{{
              t("routingA.geoPicker.modeDomains")
            }}</v-btn>
          </v-btn-toggle>
        </div>
        <template v-if="available">
          <v-alert
            v-if="currentError"
            type="error"
            variant="tonal"
            density="compact"
            class="md3-body-small mb-3"
            data-testid="geo-error"
          >
            {{ currentError }}
          </v-alert>
          <GeoTagList
            v-if="mode === 'tags'"
            :file="activeFile"
            :tags="tags"
            :total="tagTotal"
            :offset="tags.length"
            :limit="TAG_LIMIT"
            :loading="tagLoading"
            :selected="selectedNames"
            :allow-attrs="props.allowAttrs"
            @select="selectTag"
            @toggle="toggleTag"
            @more="loadTags(true)"
          />
          <div v-else class="geo-picker__domains">
            <GeoDomainResults
              :result="domainResult"
              :loading="domainLoading"
              @select-tag="previewTagFromDomain"
            />
            <v-btn
              v-if="canMoreDomains"
              variant="text"
              block
              :loading="domainLoading"
              :disabled="domainLoading"
              data-testid="geo-domains-more"
              @click="loadDomains(true)"
              >{{ t("routingA.geoPicker.loadMore") }}</v-btn
            >
          </div>
          <v-divider class="my-3" />
          <section
            v-if="selectedTag"
            class="geo-picker__preview"
            :aria-label="t('routingA.geoPicker.entries')"
          >
            <GeoTagPreview
              :page="tagPage"
              :selected-attrs="selectedAttrs"
              :loading="previewLoading"
              :allow-attrs="props.allowAttrs"
              @toggle-attr="toggleAttr"
              @more="loadPreview(true)"
            />
            <v-alert
              v-if="previewError"
              type="error"
              variant="tonal"
              density="compact"
              class="md3-body-small mt-2"
              data-testid="geo-preview-error"
            >
              {{ previewError }}
            </v-alert>
          </section>
          <p v-else class="geo-picker__hint md3-body-small">
            {{ t("routingA.geoPicker.selectTagHint") }}
          </p>
        </template>
      </template>
    </v-card-text>
    <v-card-actions class="px-6 pb-4 flex-wrap ga-2">
      <code
        v-if="expression"
        class="geo-picker__expression md3-body-small"
        dir="ltr"
        data-testid="geo-expression"
        >{{ expression }}</code
      >
      <v-spacer />
      <v-btn
        v-if="expression"
        variant="text"
        :prepend-icon="mdiContentCopy"
        data-testid="geo-copy"
        @click="copy"
        >{{
          copied ? t("routingA.geoPicker.copied") : t("routingA.geoPicker.copy")
        }}</v-btn
      >
      <v-btn variant="text" data-testid="geo-cancel" @click="emit('close')">{{
        t("routingA.geoPicker.cancel")
      }}</v-btn>
      <v-btn
        color="primary"
        variant="flat"
        :disabled="!canInsert"
        data-testid="geo-insert"
        @click="insert"
        >{{ t("routingA.geoPicker.insert") }}</v-btn
      >
    </v-card-actions>
  </v-card>
</template>

<style scoped>
.geo-picker {
  min-width: 0;
}
.geo-picker__controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  margin-bottom: 8px;
}
.geo-picker__file {
  flex: 1 1 220px;
  min-width: 0;
}
.geo-picker__meta {
  color: rgb(var(--v-theme-outline));
  margin-bottom: 12px;
}
.geo-picker__selected {
  margin-bottom: 12px;
  padding: 8px 12px;
  border-radius: 8px;
  background: rgb(var(--v-theme-surface-container));
}
.geo-picker__selected-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 6px;
}
.geo-picker__selected-count {
  color: rgb(var(--v-theme-on-surface));
}
.geo-picker__selected-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.geo-picker__search {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}
.geo-picker__search-field {
  flex: 1 1 240px;
  min-width: 0;
}
.geo-picker__hint {
  color: rgb(var(--v-theme-outline));
  margin: 0;
}
.geo-picker__expression {
  flex: 1 1 200px;
  min-width: 0;
  overflow-wrap: anywhere;
  padding: 4px 8px;
  border-radius: 6px;
  background: rgb(var(--v-theme-surface-container));
  color: rgb(var(--v-theme-on-surface));
  font-family: ui-monospace, "Cascadia Mono", "Fira Mono", Menlo, monospace;
  text-align: left;
}
</style>
