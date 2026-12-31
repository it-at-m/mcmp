<template>
  <v-tooltip
    :text="tooltip"
    location="bottom"
    :aria-label="tooltip"
  >
    <template #activator="{ props: tooltipProps }">
      <span
        v-bind="tooltipProps"
        class="tooltip-activator"
        style="display: inline-flex"
      >
        <v-btn
          :disabled="computedDisabled || loading"
          :color="color"
          :loading="loading"
          class="material-action-btn"
          variant="flat"
          :href="link"
          target="_blank"
          icon
          size="small"
          :alt="tooltip"
          :aria-label="tooltip"
          v-on="server || props.isBatchOperation ? { click: onBtnClick } : {}"
        >
          <v-icon
            :size="tooltip == 'KVM Konsole öffnen' ? 'large' : 'x-large'"
            role="img"
            :style="
              tooltip == 'Server neustarten' ? 'transform: rotate(45deg);' : ''
            "
          >
            {{ icon }}
          </v-icon>
        </v-btn>
      </span>
    </template>
  </v-tooltip>

  <common-dialog
    :model-value="dialog"
    :title="confirmDialogTitle"
    :icon="icon"
    max-width="600"
    show-actions
    :submit-activated="validated"
    :show-change-warning="true"
    :change-warning-additional-hint="confirmDialogWarning"
    :check-for-enabled-actions="action"
    @dialog-confirm="onDialogConfirm"
    @dialog-cancel="onDialogCancel"
  >
    <common-alert
      v-if="
        server || (props.isBatchOperation && props.selectedServerIds?.length)
      "
      color="accent"
    >
      <div
        v-if="server"
        class="confirm-entity-label"
      >
        Ausgewählter Server:
      </div>
      <div
        v-if="server"
        class="confirm-entity-name"
      >
        {{ server.name }}
      </div>

      <div
        v-else-if="props.isBatchOperation"
        class="confirm-entity-label"
      >
        Ausgewählte Server:
      </div>
      <div
        v-if="!server && props.isBatchOperation"
        class="confirm-entity-name"
      >
        {{ props.selectedServerIds?.length }} Server
      </div>

      <div
        v-if="
          props.isBatchOperation &&
          props.selectedServers &&
          props.selectedServers.length
        "
        class="mt-2"
      >
        <ul class="pl-4">
          <li
            v-for="s in props.selectedServers.filter((x) =>
              props.selectedServerIds?.includes(x.id)
            )"
            :key="s.id"
          >
            {{ s.name }}
          </li>
        </ul>
      </div>
    </common-alert>

    <template v-if="!confirmTextAtBottom">
      <br />
      {{ confirmDialogText || "Wollen sie die Aktion ausführen?" }}
      <br />
    </template>
    <v-form ref="form">
      <v-checkbox
        v-model="schedule"
        label="Durchführungszeitpunkt anpassen"
        @change="changeToSchedule"
      />
      <common-time-picker
        v-if="schedule"
        v-model:raw-date-in="rawDate"
        lable-text="Durchführungs"
        :time-rules="[
          validationRules.notEmptyRule('Endzeitpunkt darf nicht leer sein.'),
          validationRules.isNotPastTime(
            new Date(),
            rawDate,
            'Endzeitpunkt darf nicht in der Vergangenheit liegen.'
          ),
        ]"
      />
    </v-form>
    <a
      v-if="confirmDialogLink"
      :href="confirmDialogLink"
      target="_blank"
    >
      hier
    </a>
    <div
      v-if="confirmTextAtBottom"
      class="mt-3"
    >
      {{ confirmDialogText || "Wollen sie die Aktion ausführen?" }}
    </div>
  </common-dialog>

  <dialog-extra-sure
    v-if="props.useExtraSureDialog && extraSureDialog"
    v-model="extraSureDialog"
    :title="confirmDialogTitle || 'Bestätigen sie die Aktion'"
    :text="confirmDialogText || 'Wollen sie die Aktion ausführen?'"
    :hint="confirmDialogHint"
    :warning="confirmDialogWarning"
    :text-at-bottom="confirmTextAtBottom"
    :checkbox-text="extraSureCheckboxText || 'Ich bin mir sicher.'"
    :icon="icon"
    @do="onExtraSureDialogConfirm"
    @cancel="onDialogCancel"
  />
</template>

<script setup lang="ts">
import { computed, inject, ref, watch } from "vue";

import jobService from "@/api/jobService";
import CommonAlert from "@/components/common/CommonAlert.vue";
import CommonDialog from "@/components/common/CommonDialog.vue";
import CommonTimePicker from "@/components/common/CommonTimePicker.vue";
import DialogExtraSure from "@/components/common/dialogExtraSure.vue";
import { useRules } from "@/composables/rules";
import Server from "@/types/Server";

const props = defineProps<{
  color?: string;
  icon: string;
  disabled?: boolean;
  tooltip: string;
  link?: string;
  server?: Server;
  jobToCall?: string;
  // NEU: Optionale Funktion, um den Jobnamen dynamisch pro Server zu ermitteln
  jobResolver?: (server: Server) => string;
  showConfirmDialog?: boolean;
  confirmDialogTitle?: string;
  confirmDialogText?: string;
  confirmDialogLink?: string;
  confirmDialogHint?: string;
  confirmDialogWarning?: string;
  confirmTextAtBottom?: boolean;
  useExtraSureDialog?: boolean;
  extraSureCheckboxText?: string;
  // batch support
  isBatchOperation?: boolean;
  selectedServerIds?: number[];
  selectedServers?: Server[];
  parentAllSelectedServersEligible?: boolean;
}>();

const emit = defineEmits<(e: "change") => void>();

const registerOpenDialog = inject<() => void>("registerOpenDialog");
const unregisterOpenDialog = inject<() => void>("unregisterOpenDialog");

const loading = ref(false);
const dialog = ref(false);
const form = ref<HTMLFormElement>();
const extraSureDialog = ref(false);

const schedule = ref(false);
const validated = ref(true);
const rawDate = ref<Date>(new Date());
const validationRules = useRules();

// NEU: Hilfsfunktion, die entweder den jobResolver nutzt oder auf jobToCall zurückfällt
function resolveJob(server?: Server): string | undefined {
  if (!server) return props.jobToCall;
  return props.jobResolver ? props.jobResolver(server) : props.jobToCall;
}

const action = computed(() => {
  if (props.isBatchOperation) {
    const servers = props.selectedServers || [];
    const requiredActions = servers.map((server) => {
      const job = resolveJob(server);
      if (!job?.includes("DELETE")) {
        return `${server.cloud.cloudType}_${job}`;
      }
      return job;
    });
    // Nur einzigartige Werte zurückgeben und leere Strings herausfiltern
    return [...new Set(requiredActions)].filter(Boolean) as string[];
  } else {
    const job = resolveJob(props.server);
    if (!job?.includes("DELETE")) {
      return [`${props.server?.cloud.cloudType}_${job}`];
    }
    return [job];
  }
});

function changeToSchedule() {
  rawDate.value = new Date();
}

function onBtnClick() {
  if (props.showConfirmDialog) {
    dialog.value = true;
    registerOpenDialog?.();
  } else {
    makeJobCall();
  }
}

function onDialogConfirm() {
  dialog.value = false;
  if (props.useExtraSureDialog) {
    extraSureDialog.value = true;
  } else {
    unregisterOpenDialog?.();
    makeJobCall();
  }
}

function onExtraSureDialogConfirm() {
  extraSureDialog.value = false;
  unregisterOpenDialog?.();
  makeJobCall();
}

function onDialogCancel() {
  dialog.value = false;
  extraSureDialog.value = false;
  validated.value = true;
  schedule.value = false;
  rawDate.value = new Date();
  unregisterOpenDialog?.();
}

function makeJobCall() {
  // batch operation: iterate over selectedServerIds
  if (props.isBatchOperation) {
    const servers = props.selectedServers || [];
    if (servers.length === 0) {
      return;
    }

    // parent-driven disabled reason takes precedence
    if (!props.parentAllSelectedServersEligible) {
      return;
    }

    loading.value = true;
    const promises = servers.map((server) => {
      // NEU: Jobnamen dynamisch pro Server auflösen
      const job = resolveJob(server);
      if (!job) return Promise.resolve(); // Fallback für fehlerhafte Konfiguration

      return jobService.startJob(
        loading,
        job,
        server.id,
        schedule.value ? { scheduleTime: rawDate.value.toISOString() } : {}
      );
    });

    Promise.all(promises)
      .then(() => emit("change"))
      .catch((err) => console.debug("Batch job error", err))
      .finally(() => {
        loading.value = false;
        validated.value = true;
        schedule.value = false;
        rawDate.value = new Date();
      });

    return;
  }

  // Einzelner Server
  const singleJob = resolveJob(props.server);
  if (!singleJob) {
    return;
  }

  const serverId = props.server?.id;
  if (serverId === undefined) {
    return;
  }

  jobService
    .startJob(
      loading,
      singleJob,
      serverId,
      schedule.value ? { scheduleTime: rawDate.value.toISOString() } : {}
    )
    .then(() => {
      emit("change");
    });
  validated.value = true;
  schedule.value = false;
  rawDate.value = new Date();
}

// computed disabled: respect parent batch eligibility only when used as batch operation
const computedDisabled = computed(() => {
  if (props.isBatchOperation) {
    if (!props.parentAllSelectedServersEligible) return true;
    const ids = props.selectedServerIds ?? [];
    return ids.length === 0;
  }
  return props.disabled ?? false;
});

watch([rawDate], async () => {
  form.value?.validate().then((validation: { valid: boolean }) => {
    validated.value = validation.valid;
  });
});
</script>
