<script setup lang="ts">
// Overview of the three geo files the category picker and rules read:
// availability, size, modification time, category/entry counts and the
// versions the service reports, with the blocklist update/delete flow and
// the category picker in one place.
import { computed, onBeforeUnmount, onMounted, ref, useId } from "vue";
import { useI18n } from "vue-i18n";
import {
  mdiContentCopy,
  mdiRefresh,
  mdiTagSearchOutline,
  mdiTrashCanOutline,
} from "@mdi/js";
import {
  deleteGfwList,
  getGeoAssets,
  getRemoteGFWListVersion,
  getSetting,
  putGfwList,
} from "@/api";
import type { GeoAsset, GeoKind, GeoSelection } from "@/api/types";
import { errorText } from "@/api/errors";
import { copyText } from "@/lib/clipboard";
import { useConfirm, useDialog, useLoading, useNotify } from "@/composables";
import GfwListDialog from "./GfwList.vue";
import GeoPicker from "./routingA/GeoPicker.vue";

defineOptions({ name: "GeoAssetsDialog" });
const emit = defineEmits<{ close: [changed?: boolean] }>();
const { t, te } = useI18n();
const { open } = useDialog();
const confirm = useConfirm();
const loading = useLoading();
const notify = useNotify();
const titleId = useId();

const BLOCKLIST_ASSET = "LoyalsoldierSite.dat";
const KNOWN_ASSETS: { name: string; kind: GeoKind }[] = [
  { name: "geosite.dat", kind: "site" },
  { name: BLOCKLIST_ASSET, kind: "site" },
  { name: "geoip.dat", kind: "ip" },
];

const assets = ref<GeoAsset[]>([]);
const assetsLoading = ref(false);
const assetsError = ref("");
const localGeositeVersion = ref("");
const localBlocklistVersion = ref("");
const versionsLoading = ref(false);
const versionsError = ref("");
const remoteBlocklistVersion = ref("");
const remoteLoading = ref(false);
const remoteError = ref("");
const updating = ref(false);
const deleting = ref(false);
const picked = ref("");
const changed = ref(false);

let assetsSeq = 0;
let versionsSeq = 0;
let remoteSeq = 0;

const busy = computed(() => updating.value || deleting.value);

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
function assetErrorText(asset: GeoAsset): string {
  const code = asset.errorCode || "GEO_ASSET_MISSING";
  const key = `backend.${code}`;
  if (te(key)) return t(key, { file: asset.name });
  return code === "GEO_ASSET_UNREADABLE"
    ? t("routingA.geoPicker.assetUnreadable", { file: asset.name })
    : t("routingA.geoPicker.assetMissing", { file: asset.name });
}
function localVersionFor(name: string): string {
  if (name === "geosite.dat") return localGeositeVersion.value;
  if (name === BLOCKLIST_ASSET) return localBlocklistVersion.value;
  return "";
}
function statusFor(asset: GeoAsset): "available" | "missing" | "unreadable" {
  if (asset.available) return "available";
  return asset.errorCode === "GEO_ASSET_UNREADABLE" ? "unreadable" : "missing";
}

const rows = computed(() =>
  KNOWN_ASSETS.map((spec) => {
    const found = assets.value.find((asset) => asset.name === spec.name);
    const asset: GeoAsset = found ?? {
      name: spec.name,
      kind: spec.kind,
      available: false,
      errorCode: "GEO_ASSET_MISSING",
    };
    const status = statusFor(asset);
    return {
      name: asset.name,
      kind: asset.kind ?? spec.kind,
      available: asset.available,
      status,
      statusKey: `geoAssets.state.${status}`,
      statusColor:
        status === "available"
          ? "success"
          : status === "missing"
            ? "warning"
            : "error",
      errorCode:
        asset.errorCode || (asset.available ? "" : "GEO_ASSET_MISSING"),
      errorMessage: asset.available ? "" : assetErrorText(asset),
      sizeText: formatBytes(asset.size),
      timeText: formatTime(asset.mtime),
      tags: asset.tags,
      entries: asset.entries,
      hasVersion: asset.name !== "geoip.dat",
      localVersion: localVersionFor(asset.name),
      updatable: asset.name === BLOCKLIST_ASSET,
      noUpdateHint:
        asset.name === "geosite.dat"
          ? t("geoAssets.noUpdateGeosite")
          : asset.name === "geoip.dat"
            ? t("geoAssets.noUpdateGeoip")
            : "",
    };
  }),
);
const remoteVersionDisplay = computed(() => {
  if (remoteLoading.value) return t("geoAssets.loadingVersion");
  if (remoteBlocklistVersion.value) return remoteBlocklistVersion.value;
  return t("geoAssets.notAvailable");
});

async function loadAssets() {
  const seq = ++assetsSeq;
  assetsLoading.value = true;
  assetsError.value = "";
  try {
    const res = await getGeoAssets();
    if (seq !== assetsSeq) return;
    assets.value = res.assets ?? [];
  } catch (err) {
    if (seq !== assetsSeq) return;
    assets.value = [];
    assetsError.value = errorText(err);
  } finally {
    if (seq === assetsSeq) assetsLoading.value = false;
  }
}

async function loadVersions() {
  const seq = ++versionsSeq;
  versionsLoading.value = true;
  versionsError.value = "";
  try {
    const res = await getSetting();
    if (seq !== versionsSeq) return;
    localBlocklistVersion.value = res.localBlocklistVersion ?? "";
    localGeositeVersion.value = res.localGeositeVersion ?? "";
  } catch (err) {
    if (seq !== versionsSeq) return;
    localBlocklistVersion.value = "";
    localGeositeVersion.value = "";
    versionsError.value = errorText(err);
  } finally {
    if (seq === versionsSeq) versionsLoading.value = false;
  }
}

async function loadRemoteVersion() {
  const seq = ++remoteSeq;
  remoteLoading.value = true;
  remoteError.value = "";
  try {
    const res = await getRemoteGFWListVersion();
    if (seq !== remoteSeq) return;
    remoteBlocklistVersion.value = res.remoteBlocklistVersion ?? "";
  } catch (err) {
    if (seq !== remoteSeq) return;
    remoteBlocklistVersion.value = "";
    remoteError.value = errorText(err);
  } finally {
    if (seq === remoteSeq) remoteLoading.value = false;
  }
}

function refresh() {
  void loadAssets();
  void loadVersions();
  void loadRemoteVersion();
}

async function updateBlocklist() {
  if (busy.value) return;
  updating.value = true;
  const overlay = loading.open();
  try {
    const res = await putGfwList({ downloadLink: "" });
    // "already the latest" is a result, not a failure
    if (res.alreadyUpToDate)
      notify.info(
        t("gfwList.alreadyUpToDate", { version: res.localBlocklistVersion }),
      );
    else notify.success(t("gfwList.updated"));
    changed.value = true;
    refresh();
  } catch (err) {
    notify.warning(t("gfwList.saveFailed", { message: errorText(err) }));
  } finally {
    overlay.close();
    updating.value = false;
  }
}

async function deleteBlocklist() {
  if (busy.value) return;
  const ok = await confirm({
    title: t("geoAssets.deleteTitle"),
    message: t("geoAssets.deleteConfirm"),
    confirmText: t("operations.delete"),
    cancelText: t("operations.cancel"),
    destructive: true,
  });
  if (!ok) return;
  deleting.value = true;
  try {
    await deleteGfwList();
    notify.success(t("geoAssets.deleted"));
    changed.value = true;
    refresh();
  } catch (err) {
    notify.warning(t("delete.failed", { message: errorText(err) }));
  } finally {
    deleting.value = false;
  }
}

async function openBlocklistDialog() {
  if (busy.value) return;
  const result = await open<boolean>(
    GfwListDialog,
    { localVersion: localBlocklistVersion.value },
    { width: 520 },
  ).result;
  if (result) {
    changed.value = true;
    refresh();
  }
}

async function openPicker() {
  if (busy.value) return;
  const selection = await open<GeoSelection>(
    GeoPicker,
    { kind: "any" },
    { width: 760 },
  ).result;
  if (selection?.expression) picked.value = selection.expression;
}

async function copyPicked() {
  if (!picked.value) return;
  try {
    await copyText(picked.value);
    notify.success(t("geoAssets.copied"));
  } catch (err) {
    notify.warning(errorText(err));
  }
}

onMounted(() => {
  refresh();
});
onBeforeUnmount(() => {
  assetsSeq++;
  versionsSeq++;
  remoteSeq++;
});
</script>

<template>
  <v-card class="geo-assets" :aria-labelledby="titleId">
    <v-card-item class="px-6 pt-6 pb-2">
      <v-card-title :id="titleId" class="md3-headline-small pa-0">{{
        t("geoAssets.title")
      }}</v-card-title>
      <template #append>
        <v-btn
          variant="text"
          :icon="mdiRefresh"
          :aria-label="t('operations.refresh')"
          :loading="assetsLoading || versionsLoading || remoteLoading"
          data-testid="geo-assets-refresh"
          @click="refresh"
        />
      </template>
    </v-card-item>
    <v-card-text class="px-6">
      <p class="geo-assets__hint md3-body-medium mb-3">
        {{ t("geoAssets.hint") }}
      </p>
      <v-progress-linear
        v-if="assetsLoading && !assets.length"
        indeterminate
        color="primary"
        :aria-label="t('geoAssets.loading')"
      />
      <v-alert
        v-else-if="assetsError"
        type="error"
        variant="tonal"
        density="compact"
        class="mb-3"
        data-testid="geo-assets-error"
      >
        <div>
          {{ t("geoAssets.assetsFailed", { message: assetsError }) }}
        </div>
        <v-btn
          variant="text"
          size="small"
          data-testid="geo-assets-retry"
          @click="refresh"
          >{{ t("routingA.geoPicker.retry") }}</v-btn
        >
      </v-alert>
      <template v-else>
        <v-alert
          v-if="versionsError"
          type="warning"
          variant="tonal"
          density="compact"
          class="mb-3 md3-body-small"
          data-testid="geo-assets-versions-error"
        >
          {{ t("geoAssets.versionsFailed", { message: versionsError }) }}
        </v-alert>
        <div
          v-for="row in rows"
          :key="row.name"
          class="geo-assets__item"
          :data-asset="row.name"
          data-testid="geo-asset"
        >
          <div class="geo-assets__head">
            <code class="geo-assets__name" dir="ltr">{{ row.name }}</code>
            <v-chip size="x-small" variant="tonal">
              {{ t(`geoAssets.kinds.${row.kind}`) }}
            </v-chip>
            <v-chip
              size="x-small"
              variant="tonal"
              :color="row.statusColor"
              data-testid="geo-asset-state"
            >
              {{ t(row.statusKey) }}
            </v-chip>
          </div>
          <p
            v-if="!row.available"
            class="geo-assets__error md3-body-small"
            data-testid="geo-asset-error"
          >
            <span>{{ row.errorMessage }}</span>
            <code dir="ltr">{{ row.errorCode }}</code>
          </p>
          <dl class="geo-assets__meta md3-body-small">
            <div v-if="row.sizeText" class="geo-assets__field">
              <dt>{{ t("geoAssets.size") }}</dt>
              <dd>{{ row.sizeText }}</dd>
            </div>
            <div v-if="row.timeText" class="geo-assets__field">
              <dt>{{ t("geoAssets.modified") }}</dt>
              <dd>{{ row.timeText }}</dd>
            </div>
            <div
              v-if="row.tags !== undefined || row.entries !== undefined"
              class="geo-assets__field"
            >
              <dt>{{ t("geoAssets.countsLabel") }}</dt>
              <dd>
                {{
                  t("geoAssets.counts", {
                    tags: row.tags ?? 0,
                    entries: row.entries ?? 0,
                  })
                }}
              </dd>
            </div>
            <div v-if="row.hasVersion" class="geo-assets__field">
              <dt>{{ t("geoAssets.localVersion") }}</dt>
              <dd>
                {{
                  versionsLoading
                    ? t("geoAssets.loadingVersion")
                    : row.localVersion || t("geoAssets.notAvailable")
                }}
              </dd>
            </div>
            <div v-if="row.name === BLOCKLIST_ASSET" class="geo-assets__field">
              <dt>{{ t("geoAssets.remoteVersion") }}</dt>
              <dd>{{ remoteVersionDisplay }}</dd>
            </div>
          </dl>
          <p
            v-if="row.name === BLOCKLIST_ASSET && remoteError"
            class="geo-assets__error md3-body-small"
            data-testid="geo-assets-remote-error"
          >
            {{ t("geoAssets.remoteFailed", { message: remoteError }) }}
          </p>
          <div
            v-if="row.updatable"
            class="geo-assets__actions"
            data-testid="geo-asset-actions"
          >
            <v-btn
              variant="tonal"
              color="primary"
              size="small"
              :loading="updating"
              :disabled="busy"
              data-testid="geo-update"
              @click="updateBlocklist"
            >
              {{ t("geoAssets.update") }}
            </v-btn>
            <v-btn
              variant="text"
              color="error"
              size="small"
              :prepend-icon="mdiTrashCanOutline"
              :loading="deleting"
              :disabled="busy || row.status === 'missing'"
              data-testid="geo-delete"
              @click="deleteBlocklist"
            >
              {{ t("operations.delete") }}
            </v-btn>
            <v-btn
              variant="text"
              size="small"
              :disabled="busy"
              data-testid="geo-custom-link"
              @click="openBlocklistDialog"
            >
              {{ t("geoAssets.customLink") }}
            </v-btn>
          </div>
          <p
            v-else-if="row.noUpdateHint"
            class="geo-assets__note md3-body-small"
            data-testid="geo-asset-note"
          >
            {{ row.noUpdateHint }}
          </p>
        </div>
        <p class="geo-assets__note md3-body-small">
          {{ t("geoAssets.coreSkew") }}
        </p>
        <div
          v-if="picked"
          class="geo-assets__picked"
          data-testid="geo-assets-picked"
        >
          <span class="md3-body-small">{{ t("geoAssets.picked") }}</span>
          <div class="geo-assets__picked-row">
            <code class="geo-assets__expression" dir="ltr">{{ picked }}</code>
            <v-btn
              variant="text"
              size="small"
              :prepend-icon="mdiContentCopy"
              data-testid="geo-assets-copy"
              @click="copyPicked"
              >{{ t("geoAssets.copy") }}</v-btn
            >
          </div>
        </div>
      </template>
    </v-card-text>
    <v-card-actions class="px-6 pb-4 flex-wrap ga-2">
      <v-btn
        variant="text"
        :prepend-icon="mdiTagSearchOutline"
        data-testid="geo-assets-picker"
        @click="openPicker"
      >
        {{ t("geoAssets.openPicker") }}
      </v-btn>
      <v-spacer />
      <v-btn
        variant="text"
        data-testid="geo-assets-close"
        @click="emit('close', changed)"
        >{{ t("operations.close") }}</v-btn
      >
    </v-card-actions>
  </v-card>
</template>

<style scoped>
.geo-assets {
  min-width: 0;
}
.geo-assets__hint,
.geo-assets__note {
  color: rgb(var(--v-theme-outline));
}
.geo-assets__item {
  padding: 12px;
  margin-bottom: 12px;
  border-radius: 12px;
  background: rgb(var(--v-theme-surface-container-low));
  min-width: 0;
}
.geo-assets__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.geo-assets__name {
  overflow-wrap: anywhere;
  color: rgb(var(--v-theme-on-surface));
  font-family: ui-monospace, "Cascadia Mono", "Fira Mono", Menlo, monospace;
}
.geo-assets__error {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  color: rgb(var(--v-theme-error));
  margin: 0 0 8px;
  overflow-wrap: anywhere;
}
.geo-assets__meta {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 8px 16px;
  margin: 0 0 8px;
}
.geo-assets__field {
  min-width: 0;
  overflow-wrap: anywhere;
}
.geo-assets__field dt {
  color: rgb(var(--v-theme-outline));
}
.geo-assets__field dd {
  margin: 0;
}
.geo-assets__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.geo-assets__note {
  margin: 0 0 8px;
}
.geo-assets__picked {
  margin-top: 12px;
}
.geo-assets__picked-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.geo-assets__expression {
  flex: 1 1 200px;
  min-width: 0;
  overflow-wrap: anywhere;
  padding: 4px 8px;
  border-radius: 6px;
  background: rgb(var(--v-theme-surface-container));
  color: rgb(var(--v-theme-on-surface));
  font-family: ui-monospace, "Cascadia Mono", "Fira Mono", Menlo, monospace;
}
@media (max-width: 599px) {
  .geo-assets__meta {
    grid-template-columns: 1fr;
  }
}
</style>
