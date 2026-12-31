<template>
  <div>
    <v-form ref="form">
      <!-- Cluster Checkbox statt Präfix-Dropdown -->
      <v-checkbox
        v-if="(instlServerDetails.category?.allowedPrefixes.length ?? 0) > 0"
        v-model="useClusterPrefix"
        label="Server wird Teil eines DB-Clusters"
        @change="onClusterToggle"
      />

      <v-text-field
        v-model="instlServerDetails.serverName!.application"
        label="Applikationsname*"
        clearable
        :rules="nameRule"
        rounded
        @input="debouncedGenerateServerName()"
      />

      <v-checkbox
        v-model="changeNumbers"
        label="Servernummerierung anpassen?"
      />
      <v-number-input
        v-if="changeNumbers"
        v-model="instlServerDetails.serverName!.customNumber"
        :min="1"
        :max="999"
        hint="Erlaubte Werte 1 bis 999"
        persistent-hint
        control-variant="split"
        @update:model-value="debouncedGenerateServerName()"
      >
      </v-number-input>

      <strong>Domäne*</strong>
      <v-radio-group
        v-model="instlServerDetails.serverName!.domain"
        inline
        :rules="domainRule"
      >
        <v-radio
          v-for="domain in domains"
          :key="domain"
          :label="domain"
          :value="domain"
          @change="generateServerName()"
        />
      </v-radio-group>

      <common-alert
        :type="serverNameError || serverNameConflict ? 'error' : 'info'"
      >
        Voraussichtlicher Servername:
        <v-progress-circular
          v-if="loading"
          indeterminate
          size="16"
        />
        <strong v-else>
          {{
            serverNameConflict
              ? conflictingServerName
              : instlServerDetails.expectedServerName
          }}
        </strong>
        <div
          v-if="serverNameError"
          class="mt-1"
        >
          {{ serverNameError }}
        </div>
      </common-alert>
    </v-form>
  </div>
</template>

<script setup lang="ts">
import type { ServerCategoryType } from "@/types/ServerTypes.ts";

import { computed, nextTick, onMounted, ref, watch } from "vue";

import infobloxFQDNService from "@/api/infobloxFQDNService.ts";
import CommonAlert from "@/components/common/CommonAlert.vue";
import { useRules } from "@/composables/rules";
import installServerDetails, {
  categoryType,
  OperatingSystem,
} from "@/types/installServerDetails.ts";

const instlServerDetails = defineModel<installServerDetails>(
  "instlServerDetails",
  { required: true }
);

const changeNumbers = ref(false);
const useClusterPrefix = ref(false); // neue Checkbox
const domains = computed(() =>
  OperatingSystem.Windows.includes(instlServerDetails.value.osVersion ?? "")
    ? ["srv.muenchen.de", "testlhm.de"]
    : ["srv.muenchen.de"]
);
const form = ref<HTMLFormElement>();
const loading = ref(false);
const serverNameConflict = ref(false);
const conflictingServerName = ref("");
const serverNameError = ref("");
const debounceTimer = ref<number | null>(null);
const DEBOUNCE_MS = 500;

const validationRules = useRules();

function computeMaxLength(): number {
  const prefix = instlServerDetails.value.serverName?.prefix ?? "";
  const osVersion = instlServerDetails.value.osVersion ?? "";
  let allowedAppLength = 12;

  // Windows Server names can be max 15 chars long
  if (OperatingSystem.Windows.includes(osVersion)) {
    allowedAppLength = 9;
  }

  return allowedAppLength - prefix.length;
}

const nameRule = computed(() => [
  validationRules.minLengthRule(
    3,
    "Der Name muss mindestens 3 Zeichen lang sein."
  ),
  validationRules.maxLengthRule(
    computeMaxLength(),
    `Der Name darf maximal ${computeMaxLength()} Zeichen lang sein.`
  ),
  validationRules.notEmptyRule("Der Name darf nicht leer sein."),
  validationRules.regexRule(
    /^[a-z][a-z0-9]+$/,
    "Der Name muss mit einem Kleinbuchstaben anfangen und darf nur aus Kleinbuchstaben und Zahlen bestehen."
  ),
]);

const domainRule = [
  validationRules.notEmptyRule("Es muss eine Domäne ausgewählt werden."),
];

function debouncedGenerateServerName() {
  if (debounceTimer.value !== null) {
    clearTimeout(debounceTimer.value);
  }
  debounceTimer.value = window.setTimeout(() => {
    generateServerName();
    debounceTimer.value = null;
  }, DEBOUNCE_MS);
}

function generateServerName() {
  serverNameConflict.value = false;
  conflictingServerName.value = "";
  serverNameError.value = "";
  instlServerDetails.value.expectedServerName = "";
  nextTick(() => {
    form.value?.validate().then((validation: { valid: boolean }) => {
      if (validation.valid) {
        const serverName = instlServerDetails.value.serverName;
        if (serverName == null) {
          console.debug("serverName is null, that should not be possible.");
          return;
        }
        if (instlServerDetails.value.osVersion == null) {
          return;
        }
        const appserviceId = instlServerDetails.value.appservice?.id;
        if (appserviceId === undefined) {
          return;
        }
        instlServerDetails.value.expectedServerName = "";

        let serverType = serverName.serverType;
        if (
          instlServerDetails.value.category &&
          "kenner" in instlServerDetails.value.category &&
          !("appCategorys" in instlServerDetails.value.category)
        ) {
          const category = instlServerDetails.value
            .category as ServerCategoryType;
          if (category.kenner) {
            serverType = serverType + category.kenner;
          }
        }

        // set Os prefix only if no kenner is set
        if (serverType.length == 0) {
          if (
            OperatingSystem.Linux.includes(instlServerDetails.value.osVersion)
          ) {
            serverType = serverType + "lx";
          } else if (
            OperatingSystem.Windows.includes(instlServerDetails.value.osVersion)
          ) {
            serverType = serverType + "wi";
          } else {
            return;
          }
        }

        infobloxFQDNService
          .getFreeServerFQDN(
            loading,
            serverName.prefix,
            serverName.application,
            serverType,
            appserviceId,
            serverName.domain,
            serverName.customNumber
          )
          .then((responseFQDN) => {
            instlServerDetails.value.expectedServerName = responseFQDN;
          })
          .catch((error: unknown) => {
            const message = error instanceof Error ? error.message : "";
            const conflict = getReservedServerName(message);
            if (conflict) {
              conflictingServerName.value = conflict;
              serverNameConflict.value = true;
              serverNameError.value = message;
            } else {
              serverNameError.value =
                message || "Fehler bei der Servernamen-Abfrage.";
            }
          });
      }
    });
  });
}

function getReservedServerName(message: string): string | null {
  if (!/bereits durch einen aktiven Auftrag reserviert/i.test(message)) {
    return null;
  }
  return message.match(/'([^']+)'/)?.[1] ?? null;
}

// Handler für die Cluster-Checkbox
function onClusterToggle() {
  const serverName = instlServerDetails.value.serverName;
  if (!serverName) return;
  serverName.prefix = useClusterPrefix.value ? "cn-" : "";
  debouncedGenerateServerName();
}

onMounted(() => {
  // set srv.muenchen.de as default domain
  const serverName = instlServerDetails.value.serverName;
  if (serverName && !serverName.domain) {
    serverName.domain = "srv.muenchen.de";
  }
});

watch(
  () => [
    instlServerDetails.value.appservice,
    instlServerDetails.value.osType,
    instlServerDetails.value.osVersion,
    instlServerDetails.value.categoryType,
    instlServerDetails.value.category,
  ],
  ([appservice, osType, osVersion, categoryTypeInst, category]) => {
    const serverName = instlServerDetails.value.serverName;
    if (!serverName) return;
    serverName.prefix = "";
    useClusterPrefix.value = false;
    // reset domain if it is not available for the selected OS
    if (!domains.value.includes(serverName.domain)) {
      serverName.domain = "srv.muenchen.de";
    }
    if (appservice && osType && osVersion && categoryTypeInst && category) {
      generateServerName();
    } else if (
      appservice &&
      osType &&
      osVersion &&
      categoryTypeInst == categoryType.Standard
    ) {
      generateServerName();
    } else {
      instlServerDetails.value.expectedServerName = "";
    }
  }
);
</script>
