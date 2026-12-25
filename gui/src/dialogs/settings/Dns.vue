<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import {
  mdiDeleteOutline,
  mdiInformationOutline,
  mdiPlus,
  mdiTagSearchOutline,
} from "@mdi/js";
import { getDnsRules, getOutbounds, getSetting } from "@/api";
import { deleteDnsSource, getDnsSource, putDnsSource } from "@/api";
import type {
  DnsFallbackMode,
  DnsMode,
  DnsRule,
  RuleSourceResult,
  RoutingSource,
} from "@/api/types";
import { errorText } from "@/api/errors";
import DocsLink from "@/components/DocsLink.vue";
import { useDialog, useNotify } from "@/composables";
import GeoPicker from "./routingA/GeoPicker.vue";
import type { GeoSelection } from "./routingA/geo";
import RuleSource from "./RuleSource.vue";
import {
  cloneDnsRules,
  defaultDnsRules,
  dnsFallbackModeHelp,
  dnsFallbackModeItems,
  dnsFallbackModeRisks,
  dnsModeHelp,
  dnsModeItems,
  dnsRulesPayload,
  normalizeDnsRules,
  resolveDnsFallbackMode,
  resolveDnsMode,
  saveDnsSettings,
} from "./dnsModel";

defineOptions({ name: "DnsDialog" });
const emit = defineEmits<{ close: [] }>();
const { t } = useI18n();
const { open } = useDialog();
const notify = useNotify();
const mode = ref<DnsMode>("hijack");
/** what the service holds; the mode control returns to it after a refusal */
const storedMode = ref<DnsMode>("hijack");
const fallbackMode = ref<DnsFallbackMode>("system+public");
/** what the service holds; the fallback control returns to it after a refusal */
const storedFallbackMode = ref<DnsFallbackMode>("system+public");
const rules = ref<DnsRule[]>(cloneDnsRules(defaultDnsRules));
/** what the service holds, as the dialog folds it into the form */
const storedRules = ref<DnsRule[]>(cloneDnsRules(defaultDnsRules));
const outbounds = ref(["proxy"]);
const choices = computed(() => [...new Set(["direct", ...outbounds.value])]);
const modeItems = computed(() => dnsModeItems(t));
const modeTexts = computed(() => dnsModeHelp(t));
const fallbackItems = computed(() => dnsFallbackModeItems(t));
const fallbackTexts = computed(() => dnsFallbackModeHelp(t));
const fallbackRisks = computed(() => dnsFallbackModeRisks(t));
const loading = ref(true);
const loaded = ref(false);
const saving = ref(false);
const loadError = ref("");
const dnsSource = ref<RoutingSource | null>(null);

const modeOff = computed(() => mode.value === "off");
const rulesChanged = computed(
  () => JSON.stringify(rules.value) !== JSON.stringify(storedRules.value),
);
// An off mode keeps the rules rather than writing them, so what it hides is
// never part of what this dialog owes the service.
const dirty = computed(
  () =>
    mode.value !== storedMode.value ||
    fallbackMode.value !== storedFallbackMode.value ||
    (!modeOff.value && rulesChanged.value),
);

onMounted(async () => {
  try {
    const [dns, groups, setting] = await Promise.all([
      getDnsRules(),
      getOutbounds(),
      getSetting(),
    ]);
    storedRules.value = normalizeDnsRules(dns.rules);
    rules.value = cloneDnsRules(storedRules.value);
    mode.value = storedMode.value = resolveDnsMode(setting.setting);
    fallbackMode.value = storedFallbackMode.value = resolveDnsFallbackMode(
      setting.setting,
    );
    outbounds.value = groups.outbounds;
    loaded.value = true;
    // A source that cannot be read must not keep the rules from being edited.
    try {
      dnsSource.value = await getDnsSource();
    } catch {
      dnsSource.value = null;
    }
  } catch (err) {
    loadError.value = errorText(err);
    notify.warning(loadError.value);
  } finally {
    loading.value = false;
  }
});

function resetDefault() {
  rules.value = cloneDnsRules(defaultDnsRules);
}

// The DNS module expands only bare geosite tags from geosite.dat; ext and
// @attributes reach it as literal domain strings. Keep the picker restricted
// and validate its result before appending it to the rule.
const dnsGeosite = /^geosite:[a-z0-9_.!-]+$/i;
function appendDnsDomain(rule: DnsRule, selection: GeoSelection): boolean {
  if (
    selection.kind !== "site" ||
    selection.file !== "geosite.dat" ||
    selection.attrs?.length
  )
    return false;
  const expression = selection.expression.trim();
  if (!dnsGeosite.test(expression)) return false;
  const current = rule.domains;
  rule.domains = !current.trim()
    ? expression
    : current.endsWith("\n")
      ? current + expression
      : `${current}\n${expression}`;
  return true;
}
async function chooseDomains(rule: DnsRule) {
  if (loading.value || saving.value) return;
  const selection = await open<GeoSelection>(
    GeoPicker,
    { kind: "site", allowedFiles: ["geosite.dat"], allowAttrs: false },
    { width: 760 },
  ).result;
  if (!selection || loading.value || saving.value) return;
  if (!appendDnsDomain(rule, selection)) {
    notify.warning(t("dns.geoUnsupported"));
  }
}

/** the settings the service ends up holding, read back after it refused one */
async function readStoredSettings(): Promise<void> {
  try {
    const setting = (await getSetting()).setting;
    storedMode.value = resolveDnsMode(setting);
    mode.value = storedMode.value;
    storedFallbackMode.value = resolveDnsFallbackMode(setting);
    fallbackMode.value = storedFallbackMode.value;
  } catch {
    // the refusal is what the notice reports; leaving the choice as the user
    // left it is better than closing the dialog over a failed read
  }
}

async function importFromSource(url: string) {
  try {
    const res: RuleSourceResult = await putDnsSource({ url });
    const dns = await getDnsRules();
    storedRules.value = normalizeDnsRules(dns.rules);
    rules.value = cloneDnsRules(storedRules.value);
    dnsSource.value = await getDnsSource();
    notify.success(
      res.alreadyUpToDate
        ? t("ruleSource.alreadyUpToDate")
        : t("ruleSource.imported"),
    );
  } catch (err) {
    notify.warning(errorText(err));
    throw err;
  }
}

async function clearSource() {
  try {
    await deleteDnsSource();
    dnsSource.value = { url: "", version: "", remarks: "", domainStrategy: "" };
    notify.success(t("ruleSource.forgotten"));
  } catch (err) {
    notify.warning(errorText(err));
    throw err;
  }
}

async function save() {
  if (!loaded.value || saving.value || !dirty.value) return;
  if (
    !modeOff.value &&
    rulesChanged.value &&
    !dnsRulesPayload(rules.value).length
  ) {
    notify.warning(t("dns.errNoRules"));
    return;
  }
  saving.value = true;
  try {
    const result = await saveDnsSettings({
      mode: mode.value,
      storedMode: storedMode.value,
      fallbackMode: fallbackMode.value,
      storedFallbackMode: storedFallbackMode.value,
      rules: rules.value,
      rulesDirty: rulesChanged.value,
    });
    if (result.status === "saved") {
      notify.success(t("dns.saved"));
      emit("close");
      return;
    }
    if (result.status === "partial") {
      storedRules.value = cloneDnsRules(rules.value);
      await readStoredSettings();
      notify.warning(
        result.mode && result.fallback
          ? t("dns.settingsSaveFailed", { message: result.error })
          : result.mode
            ? t("dns.modeSaveFailed", { message: result.error })
            : t("dns.fallbackSaveFailed", { message: result.error }),
      );
      return;
    }
    notify.warning(t("dns.saveFailed", { message: result.error }));
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <v-card tag="form" rounded="xl" @submit.prevent="save">
    <v-card-item class="px-6 pt-6 pb-2">
      <v-card-title class="md3-headline-small pa-0 d-flex align-center ga-1">
        {{ t("dns.title") }}
        <DocsLink section="transparent-proxy" new-tab />
      </v-card-title>
    </v-card-item>
    <v-card-text class="px-6">
      <v-skeleton-loader v-if="loading" type="article" />
      <v-alert v-else-if="loadError" type="warning" variant="tonal">
        {{ loadError }}
      </v-alert>
      <template v-else>
        <v-sheet color="surface-container-low" rounded="lg" class="pa-4 mb-3">
          <v-select
            v-model="mode"
            :items="modeItems"
            item-title="title"
            item-value="value"
            :label="t('dns.mode')"
            :disabled="saving"
            hide-details="auto"
          />
          <p class="md3-body-small text-on-surface-variant mt-2 mb-0">
            {{ modeTexts[mode] }}
          </p>
          <div class="d-flex align-center ga-1 mt-4">
            <v-select
              v-model="fallbackMode"
              :items="fallbackItems"
              item-title="title"
              item-value="value"
              :label="t('dns.fallbackMode')"
              :disabled="saving"
              hide-details="auto"
              class="flex-grow-1"
              data-testid="dns-fallback-mode"
            />
            <v-tooltip location="top" max-width="440">
              <template #activator="{ props }">
                <v-btn
                  v-bind="props"
                  icon
                  variant="text"
                  type="button"
                  size="40"
                  :aria-label="t('dns.fallbackInfoLabel')"
                  data-testid="dns-fallback-info"
                >
                  <v-icon :icon="mdiInformationOutline" size="20" />
                </v-btn>
              </template>
              <div class="md3-body-small" data-testid="dns-fallback-risks">
                <p class="font-weight-medium mb-1">
                  {{ t("dns.fallbackRiskTitle") }}
                </p>
                <p class="mb-1">{{ fallbackRisks["system+public"] }}</p>
                <p class="mb-0">{{ fallbackRisks.system }}</p>
              </div>
            </v-tooltip>
          </div>
          <p
            class="md3-body-small text-on-surface-variant mt-2 mb-0"
            data-testid="dns-fallback-help"
          >
            {{ fallbackTexts[fallbackMode] }}
          </p>
          <p
            class="md3-body-small text-on-surface-variant mt-2 mb-0"
            data-testid="dns-fallback-rule-note"
          >
            {{ t("dns.fallbackRuleNote") }}
          </p>
        </v-sheet>
        <RuleSource
          subject="dns"
          :source="dnsSource"
          :picks-set="false"
          :import-source="importFromSource"
          :clear-source="clearSource"
        />
        <v-expand-transition>
          <div v-if="modeOff">
            <v-sheet
              color="surface-container-low"
              rounded="lg"
              class="pa-4 mb-3 md3-body-small text-on-surface-variant"
            >
              {{ t("dns.offKeepsRules", { n: storedRules.length }) }}
            </v-sheet>
          </div>
        </v-expand-transition>
        <v-expand-transition>
          <div v-if="!modeOff">
            <v-sheet
              v-for="(rule, index) in rules"
              :key="index"
              color="surface-container-low"
              rounded="lg"
              class="pa-4 mb-3"
            >
              <div class="d-flex flex-wrap align-center ga-1 mb-3">
                <span class="md3-title-small">
                  {{ t("dns.rule", { n: index + 1 }) }}
                </span>
                <v-spacer />
                <v-btn
                  variant="text"
                  type="button"
                  size="small"
                  :prepend-icon="mdiTagSearchOutline"
                  :disabled="saving"
                  data-testid="dns-geo-picker"
                  @click="chooseDomains(rule)"
                >
                  {{ t("routingA.geoPicker.open") }}
                </v-btn>
                <v-tooltip :text="t('operations.delete')">
                  <template #activator="{ props }">
                    <v-btn
                      v-bind="props"
                      icon
                      variant="text"
                      type="button"
                      size="40"
                      :aria-label="t('operations.delete')"
                      :disabled="saving"
                      @click="rules.splice(index, 1)"
                    >
                      <v-icon :icon="mdiDeleteOutline" size="20" />
                    </v-btn>
                  </template>
                </v-tooltip>
              </div>
              <v-row dense>
                <v-col cols="12" sm="6">
                  <v-text-field
                    v-model="rule.server"
                    :label="t('dns.colServer')"
                    :placeholder="t('dns.serverPlaceholder')"
                    :disabled="saving"
                    hide-details="auto"
                    dir="ltr"
                  />
                </v-col>
                <v-col cols="12" sm="6">
                  <v-select
                    v-model="rule.outbound"
                    :label="t('dns.colOutbound')"
                    :items="choices"
                    :disabled="saving"
                    hide-details="auto"
                    dir="ltr"
                  />
                </v-col>
                <v-col cols="12">
                  <v-textarea
                    v-model="rule.domains"
                    :label="t('dns.colDomains')"
                    :placeholder="t('dns.domainsPlaceholder')"
                    :disabled="saving"
                    rows="2"
                    auto-grow
                    hide-details="auto"
                    dir="ltr"
                  />
                </v-col>
              </v-row>
            </v-sheet>
            <div class="d-flex flex-wrap ga-2">
              <v-btn
                variant="tonal"
                type="button"
                :prepend-icon="mdiPlus"
                :disabled="saving"
                @click="
                  rules.push({ server: '', domains: '', outbound: 'direct' })
                "
              >
                {{ t("dns.addRule") }}
              </v-btn>
              <v-btn
                variant="text"
                type="button"
                :disabled="saving"
                @click="resetDefault"
              >
                {{ t("dns.resetDefault") }}
              </v-btn>
            </div>
          </div>
        </v-expand-transition>
      </template>
    </v-card-text>
    <v-card-actions class="px-6 pb-4">
      <v-spacer />
      <v-btn variant="text" type="button" @click="emit('close')">
        {{ t("operations.cancel") }}
      </v-btn>
      <v-btn
        variant="flat"
        color="primary"
        type="submit"
        :loading="saving"
        :disabled="!loaded || !dirty"
      >
        {{ t("operations.save") }}
      </v-btn>
    </v-card-actions>
  </v-card>
</template>
