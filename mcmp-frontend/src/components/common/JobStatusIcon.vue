<template>
  <v-tooltip
    :text="tooltipText"
    :disabled="hideTooltip"
  >
    <template #activator="{ props: activatorProps }">
      <div
        :class="[
          'status-icon',
          isSquare ? 'square-icon' : 'round-icon',
          backgroundClass !== '' ? 'transparent-bg' : '',
        ]"
      >
        <v-icon
          v-bind="activatorProps"
          :icon="icon"
          :color="color"
          :class="backgroundClass"
        />
      </div>
    </template>
  </v-tooltip>
</template>

<script setup lang="ts">
import {
  mdiAutorenew,
  mdiCancel,
  mdiCheckCircle,
  mdiClockOutline,
  mdiCloseCircle,
  mdiCogSync,
  mdiMinusCircle,
  mdiNewBox,
  mdiProgressClock,
  mdiProgressWrench,
  mdiRedo,
} from "@mdi/js";
import { computed } from "vue";

import { getStatusLabel, isIntermediateJobStatus } from "@/util/jobStatus";

const props = defineProps<{
  status: string | null | undefined;
  hideTooltip?: boolean;
  /**
   * Marks the value as the overall job status. Intermediate stages such as
   * "AWX_COMPLETED" are then shown as progress instead of a final success.
   */
  overall?: boolean;
}>();

const upperStatus = computed(() => props.status?.toUpperCase() ?? "");

// Note: this intentionally uses the raw upper case value, because some
// branches rely on values containing a space (e.g. "NOT EXECUTED").
const isIntermediateStage = computed(
  () => props.overall === true && isIntermediateJobStatus(props.status)
);

const tooltipText = computed(() => {
  if (isIntermediateStage.value) {
    return `${getStatusLabel(props.status)} – der Job läuft weiter`;
  }
  return getStatusLabel(props.status);
});

const isSquare = computed(() => upperStatus.value === "NEW");

const icon = computed(() => {
  // A finished stage inside a still running job must not look finished.
  if (isIntermediateStage.value) return mdiProgressClock;

  switch (upperStatus.value) {
    case "SUCCESSFUL":
    case "AWX_COMPLETED":
    case "QUICKDISCOVERY_COMPLETED":
    case "TAGGING_COMPLETED":
    case "APPROVED":
    case "INCIDENT_SUCCESSFUL":
      return mdiCheckCircle;
    case "FAILED":
    case "ERROR":
    case "QUICKDISCOVERY_FAILED":
    case "TAGGING_FAILED":
    case "INCIDENT_FAILED":
    case "LOGICAL_FAILED":
      return mdiCloseCircle;
    case "NEW":
      return mdiNewBox;
    case "CANCELED":
    case "REJECTED":
      return mdiCancel;
    case "WAITING_FOR_APPROVAL":
    case "WAITING_FOR_INCIDENT_RESOLUTION":
      return mdiProgressWrench;
    case "NOT EXECUTED":
      return mdiMinusCircle;
    case "SKIPPED":
      return mdiRedo;
    case "AWX_RUNNING":
      return mdiCogSync;
    case "WAITING_FOR_QUICKDISCOVERY":
    case "WAITING_FOR_DATA_IMPORT":
    case "WAITING_FOR_TAGGING":
    case "WAITING_FOR_AWX_ENABLEMENT":
    case "WAITING_FOR_AWX_CONFIGURATION":
    case "WAITING_FOR_SERVICE_NOW_ENABLEMENT":
    case "WAITING_FOR_SERVICE_NOW_CONFIGURATION":
      return mdiClockOutline;
    default:
      return mdiAutorenew;
  }
});

const color = computed(() => {
  if (isIntermediateStage.value) return "info";

  switch (upperStatus.value) {
    case "SUCCESSFUL":
    case "AWX_COMPLETED":
    case "QUICKDISCOVERY_COMPLETED":
    case "TAGGING_COMPLETED":
    case "APPROVED":
    case "INCIDENT_SUCCESSFUL":
    case "SKIPPED":
      return "success";
    case "FAILED":
    case "ERROR":
    case "QUICKDISCOVERY_FAILED":
    case "TAGGING_FAILED":
    case "INCIDENT_FAILED":
    case "CANCELED":
    case "REJECTED":
    case "LOGICAL_FAILED":
      return "error";
    case "NEW":
      return "accent";
    case "WAITING_FOR_INCIDENT_RESOLUTION":
    case "WAITING_FOR_APPROVAL":
    case "WAITING_FOR_QUICKDISCOVERY":
    case "WAITING_FOR_DATA_IMPORT":
    case "WAITING_FOR_TAGGING":
    case "WAITING_FOR_SERVICE_NOW_ENABLEMENT":
    case "WAITING_FOR_SERVICE_NOW_CONFIGURATION":
    case "WAITING_FOR_AWX_ENABLEMENT":
    case "WAITING_FOR_AWX_CONFIGURATION":
    case "AWX_RUNNING":
    case "WAITING":
      return "warning";
    default:
      return "grey";
  }
});

const backgroundClass = computed(() => {
  // Intermediate stages keep the plain info color without a colored circle.
  if (isIntermediateStage.value) return "";

  switch (upperStatus.value) {
    case "SUCCESSFUL":
    case "AWX_COMPLETED":
    case "QUICKDISCOVERY_COMPLETED":
    case "TAGGING_COMPLETED":
    case "FAILED":
    case "ERROR":
    case "INCIDENT_FAILED":
    case "TAGGING_FAILED":
    case "QUICKDISCOVERY_FAILED":
    case "NEW":
    case "APPROVED":
    case "CANCELED":
    case "REJECTED":
    case "LOGICAL_FAILED":
    case "INCIDENT_SUCCESSFUL":
      return "";
    case "NOT EXECUTED":
      return "icon-grey-bg";
    case "WAITING_FOR_INCIDENT_RESOLUTION":
    case "WAITING_FOR_APPROVAL":
    case "WAITING_FOR_QUICKDISCOVERY":
    case "WAITING_FOR_DATA_IMPORT":
    case "WAITING_FOR_TAGGING":
    case "WAITING_FOR_SERVICE_NOW_ENABLEMENT":
    case "WAITING_FOR_SERVICE_NOW_CONFIGURATION":
    case "WAITING_FOR_AWX_ENABLEMENT":
    case "WAITING_FOR_AWX_CONFIGURATION":
    case "AWX_RUNNING":
    case "WAITING":
      return "icon-yellow-bg";
    case "SKIPPED":
      return "icon-green-bg";
    default:
      return "icon-blue-bg";
  }
});
</script>

<!--suppress CssUnresolvedCustomProperty -->
<style scoped>
.status-icon {
  display: flex;
  background-color: rgb(var(--v-theme-bg_icon));
  align-items: center;
  justify-content: center;
  width: 15px !important;
  flex-shrink: 0;
}

.transparent-bg {
  background-color: transparent !important;
}

.round-icon {
  height: 15px !important;
  border-radius: 50%;
}

.square-icon {
  height: 12px !important;
}

.icon-grey-bg {
  background-color: grey;
  color: rgb(var(--v-theme-bg_icon)) !important;
  border-radius: 50%;
  font-size: 18px;
  text-align: center;
}

.icon-blue-bg {
  background-color: rgb(var(--v-theme-accent));
  color: rgb(var(--v-theme-bg_icon)) !important;
  border-radius: 50%;
  font-size: 18px;
  text-align: center;
}

.icon-yellow-bg {
  background-color: rgb(var(--v-theme-warning));
  color: rgb(var(--v-theme-bg_icon)) !important;
  border-radius: 50%;
  font-size: 18px;
  text-align: center;
}

.icon-green-bg {
  background-color: rgb(var(--v-theme-success));
  color: #ffffff !important;
  border-radius: 50%;
  font-size: 18px;
  text-align: center;
}
</style>
