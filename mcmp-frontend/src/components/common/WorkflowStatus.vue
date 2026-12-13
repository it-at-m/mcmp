<template>
  <!-- Normal (expanded) view -->
  <div
    v-if="!hideLabels"
    class="workflow"
  >
    <template v-if="!hideOverall">
      <v-tooltip
        :text="`Gesamtstatus des Auftrags: ${overallLabel}`"
        location="top"
      >
        <template #activator="{ props: tooltipProps }">
          <div
            v-bind="tooltipProps"
            class="overall"
            :class="`overall--${overallTone}`"
          >
            <job-status-icon
              v-if="overallStatus"
              :status="overallStatus"
              :overall="true"
              hide-tooltip
            />
            <span v-else>–</span>
            <span class="overall-label">{{ overallLabel }}</span>
          </div>
        </template>
      </v-tooltip>

      <v-divider
        v-if="changeRequired || phases.length > 0"
        vertical
        class="workflow-divider"
      />
    </template>

    <div
      v-if="changeRequired || phases.length > 0"
      class="workflow-body"
      :class="
        changeRequired
          ? `change-frame tone-${changeState.tone}`
          : 'change-frame tone-neutral'
      "
    >
      <template v-if="changeRequired">
        <v-tooltip
          :text="changeState.detail"
          location="top"
        >
          <template #activator="{ props: tooltipProps }">
            <div
              v-bind="tooltipProps"
              class="change-head"
            >
              <v-icon
                :icon="changeState.icon"
                size="14"
              />
              <span class="change-title">
                <template v-if="job.changeNumber && changeTitle.suffix">
                  <span>{{ changeTitle.prefix }}</span>
                  <a
                    v-if="job.changeLink"
                    :href="job.changeLink"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="change-number"
                  >
                    {{ job.changeNumber }}
                  </a>
                  <span
                    v-else
                    class="change-number"
                  >
                    {{ job.changeNumber }}
                  </span>
                  <span>{{ changeTitle.suffix }}</span>
                </template>
                <span v-else>{{ changeState.title }}</span>
                <a
                  v-if="!job.changeNumber && job.changeLink"
                  :href="job.changeLink"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="change-number"
                >
                  Change öffnen
                </a>
              </span>
            </div>
          </template>
        </v-tooltip>
      </template>

      <div
        v-if="phases.length"
        class="phase-track"
      >
        <template
          v-for="(phase, index) in phases"
          :key="phase.key"
        >
          <div class="phase">
            <v-tooltip location="top">
              <template #activator="{ props: tooltipProps }">
                <div
                  v-bind="tooltipProps"
                  class="phase-icon"
                >
                  <job-status-icon
                    v-if="phase.status"
                    :status="phase.status"
                    hide-tooltip
                  />
                  <span v-else>–</span>
                </div>
              </template>
              <div>{{ phase.tooltip }}</div>
              <div>Status: {{ phaseStatusLabel(phase) }}</div>
            </v-tooltip>
            <span class="phase-label">{{ phase.label }}</span>
          </div>
          <div
            v-if="index < phases.length - 1"
            class="phase-connector"
          ></div>
        </template>
      </div>
    </div>
  </div>

  <!-- Compact (table) view: only the overall status -->
  <div
    v-else
    class="workflow-compact"
  >
    <v-tooltip
      :text="`Gesamtstatus: ${overallLabel}`"
      location="top"
    >
      <template #activator="{ props: tooltipProps }">
        <div v-bind="tooltipProps">
          <job-status-icon
            v-if="overallStatus"
            :status="overallStatus"
            :overall="true"
            hide-tooltip
          />
          <span v-else>–</span>
        </div>
      </template>
    </v-tooltip>
  </div>
</template>

<script setup lang="ts">
import type JobList from "@/types/JobList";

import { computed } from "vue";

import JobStatusIcon from "@/components/common/JobStatusIcon.vue";
import { taggingActionOptions } from "@/types/TaggingAction";
import { getChangeState, splitChangeTitle } from "@/util/changeStatus";
import { getOverallStatusLabel, normalizeStatusKey } from "@/util/jobStatus";

const props = defineProps<{
  job: JobList;
  /**
   * Hides all text labels and reduces the component to its compact form.
   * The compact form only shows the overall status.
   */
  hideLabels?: boolean;
  /** Hides the overall status pill. Used when the overall status is shown separately. */
  hideOverall?: boolean;
}>();

interface WorkflowPhase {
  key: string;
  /** German UI label shown below the icon. */
  label: string;
  /** German explanation shown in the tooltip. */
  tooltip: string;
  status: string | null;
}

const OVERALL_SUCCESS = new Set<string>(["SUCCESSFUL"]);
const OVERALL_ERROR = new Set<string>([
  "FAILED",
  "ERROR",
  "REJECTED",
  "QUICKDISCOVERY_FAILED",
  "TAGGING_FAILED",
  "INCIDENT_FAILED",
]);
const OVERALL_RUNNING = new Set<string>([
  "APPROVED",
  "RUNNING",
  "AWX_RUNNING",
  "AWX_COMPLETED",
  "WAITING_FOR_QUICKDISCOVERY",
  "QUICKDISCOVERY_COMPLETED",
  "WAITING_FOR_TAGGING",
  "TAGGING_COMPLETED",
]);

/**
 * Trimmed version of a backend status. Kept in its original case for the
 * status icon, which knows the backend values.
 */
function normalizeStatus(value?: string | null): string | null {
  if (!value) return null;
  const trimmed = value.trim();
  return trimmed === "" || trimmed === "null" ? null : trimmed;
}

function isTaggingActionSet(value?: string | null): boolean {
  return taggingActionOptions.some((option) => option.key === value);
}

const changeRequired = computed(() => Boolean(props.job.changeRequired));

/** Plain-text statement about the change: open / closed / error / canceled. */
const changeState = computed(() =>
  getChangeState(
    props.job.changeStatus,
    props.job.status,
    props.job.changeCloseStatus
  )
);

/**
 * Title split for the inline rendering of the change number:
 * "Change" + change number (as link) + "erfolgreich geschlossen".
 */
const changeTitle = computed(() => splitChangeTitle(changeState.value.title));

const overallStatus = computed(() => normalizeStatus(props.job.status));

const overallLabel = computed(() => getOverallStatusLabel(props.job.status));

const overallTone = computed(() => {
  const key = normalizeStatusKey(overallStatus.value);
  if (OVERALL_SUCCESS.has(key)) return "success";
  if (OVERALL_ERROR.has(key)) return "error";
  if (OVERALL_RUNNING.has(key)) return "info";
  return "neutral";
});

/**
 * The phases run inside the change. There is intentionally no "change" phase of
 * its own, because the change is represented by the surrounding frame.
 */
const phases = computed<WorkflowPhase[]>(() => {
  const result: WorkflowPhase[] = [];

  if (props.job.awxJobEnabled) {
    result.push({
      key: "awx",
      label: "AWX",
      tooltip: "Die Änderung wird durch den AWX durchgeführt",
      status: normalizeStatus(props.job.awxStatus),
    });
  }

  // Discovery and tagging only if the action really enables them.
  if (isTaggingActionSet(props.job.taggingAction)) {
    result.push({
      key: "discovery",
      label: "Discovery",
      tooltip:
        "In ServiceNow wird ein neues CI für die neue Komponente angelegt",
      status: normalizeStatus(props.job.quickdiscoveryStatus),
    });
    result.push({
      key: "tagging",
      label: "Tagging",
      tooltip:
        "Die Komponente wird in ServiceNow einem Anwendungsservice zugeordnet",
      status: normalizeStatus(props.job.taggingStatus),
    });
  }

  return result;
});

function phaseStatusLabel(phase: WorkflowPhase): string {
  // Deutsch, analog zum Gesamtstatus: bekannte Werte werden uebersetzt,
  // unbekannte als "Unbekannt" statt als technischer snake_case-Wert.
  return phase.status
    ? getOverallStatusLabel(phase.status)
    : "noch kein Status";
}
</script>

<!--suppress CssUnresolvedCustomProperty -->
<style scoped>
/* ---------- Normal (expanded) view ---------- */
.workflow {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}

.overall {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border: 1px solid rgba(var(--v-theme-on-surface), 0.18);
  border-radius: 16px;
  background-color: rgba(var(--v-theme-on-surface), 0.04);
  white-space: nowrap;
  cursor: help;
}

.overall-label {
  font-size: 12px;
  font-weight: 600;
}

.overall--success {
  color: rgb(var(--v-theme-success));
  border-color: rgba(var(--v-theme-success), 0.4);
}

.overall--error {
  color: rgb(var(--v-theme-error));
  border-color: rgba(var(--v-theme-error), 0.4);
}

.overall--info {
  color: rgb(var(--v-theme-info));
  border-color: rgba(var(--v-theme-info), 0.4);
}

.overall--neutral {
  color: rgba(var(--v-theme-on-surface), 0.7);
}

.workflow-divider {
  height: 28px;
  opacity: 0.3;
}

.workflow-body.standalone {
  display: flex;
  align-items: flex-start;
}

/* ---------- Change frame (the "wrapper") ---------- */
.change-frame {
  display: inline-flex;
  flex-direction: column;
  gap: 4px;
  padding: 6px 10px;
  border: 1px solid rgba(var(--v-theme-on-surface), 0.22);
  border-left-width: 4px;
  border-left-color: rgba(var(--v-theme-on-surface), 0.4);
  border-radius: 8px;
  background-color: rgba(var(--v-theme-on-surface), 0.03);
}

.change-frame.tone-open {
  border-left-color: rgb(var(--v-theme-info));
}

.change-frame.tone-success {
  border-left-color: rgb(var(--v-theme-success));
}

.change-frame.tone-error {
  border-left-color: rgb(var(--v-theme-error));
}

.change-frame.tone-neutral {
  border-left-color: rgba(var(--v-theme-on-surface), 0.4);
}

.change-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 600;
  line-height: 1.3;
  cursor: help;
}

.change-title {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.tone-open .change-head {
  color: rgb(var(--v-theme-info));
}

.tone-success .change-head {
  color: rgb(var(--v-theme-success));
}

.tone-error .change-head {
  color: rgb(var(--v-theme-error));
}

.tone-neutral .change-head {
  color: rgba(var(--v-theme-on-surface), 0.7);
}

.change-number {
  font-size: 11px;
  font-weight: 500;
  color: rgb(var(--v-theme-primary));
  text-decoration: none;
  white-space: nowrap;
}

.change-number:hover {
  text-decoration: underline;
}

/* ---------- Phases inside the frame ---------- */
.phase-track {
  display: flex;
  align-items: flex-start;
  margin-top: 4px;
}

.phase {
  display: flex;
  flex-direction: column;
  align-items: center;
  min-width: 24px;
}

.phase-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: none;
  width: 24px;
  height: 18px;
  line-height: 0;
}

.phase-label {
  margin-top: 2px;
  font-size: 10px;
  line-height: 1.2;
  white-space: nowrap;
  text-align: center;
  color: rgba(var(--v-theme-on-surface), 0.75);
}

.phase-connector {
  flex: none;
  width: 16px;
  height: 2px;
  /* Center of the 18px icon box (9px) minus half the connector height. */
  margin-top: 8px;
  background-color: rgba(var(--v-theme-on-surface), 0.2);
}

/* ---------- Compact (table) view ---------- */
.workflow-compact {
  display: inline-flex;
  align-items: center;
  cursor: help;
}
</style>
