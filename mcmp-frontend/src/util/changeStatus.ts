import {
  mdiCancel,
  mdiHelpCircleOutline,
  mdiLockAlert,
  mdiLockCheck,
  mdiLockClock,
  mdiLockOpenVariant,
} from "@mdi/js";

export type ChangeTone = "open" | "success" | "error" | "neutral";

export interface ChangeState {
  /** German label shown in the normal (non-compact) view. */
  title: string;
  /** Very short German label used in the compact table view. */
  shortTitle: string;
  /** Explanation for the tooltip. */
  detail: string;
  tone: ChangeTone;
  icon: string;
}

/**
 * Splits a statement so the change number can be rendered as a link inside the
 * sentence: "Change erfolgreich geschlossen" becomes
 * { prefix: "Change", suffix: "erfolgreich geschlossen" } and is displayed as
 * "Change CHG000012 erfolgreich geschlossen".
 */
export function splitChangeTitle(title: string): {
  prefix: string;
  suffix: string;
} {
  const prefix = "Change";
  if (!title.startsWith(`${prefix} `)) return { prefix: title, suffix: "" };
  return { prefix, suffix: title.slice(prefix.length + 1) };
}

function normalize(value?: string | null): string {
  if (!value) return "";
  return value
    .trim()
    .toUpperCase()
    .replace(/[\s-]+/g, "_");
}

// Statuses of the change request itself (cmp.job.change_status). The backend
// stores lowercase snake_case values, so normalization to UPPER_SNAKE_CASE is
// required before matching.
const OPEN_CHANGE_STATUSES = new Set<string>([
  "NEW",
  "WAITING_FOR_APPROVAL",
  "APPROVED",
  "WAITING_FOR_SERVICE_NOW_ENABLEMENT",
  "WAITING_FOR_SERVICE_NOW_CONFIGURATION",
  "WAITING_FOR_INCIDENT_RESOLUTION",
  "OPEN",
  "IN_PROGRESS",
  "PENDING",
  "ASSESS",
  "AUTHORIZE",
  "SCHEDULED",
  "IMPLEMENT",
  "REVIEW",
]);

const SUCCESS_CHANGE_STATUSES = new Set<string>([
  "SUCCESSFUL",
  "SUCCESS",
  "CLOSED",
  "CLOSED_COMPLETE",
  "CLOSED_SUCCESSFUL",
  "COMPLETE",
  "COMPLETED",
  "IMPLEMENTED",
]);

const ERROR_CHANGE_STATUSES = new Set<string>([
  "FAILED",
  "ERROR",
  "INCIDENT_FAILED",
  "CLOSED_INCOMPLETE",
  "CLOSED_UNSUCCESSFUL",
  "UNSUCCESSFUL",
]);

// A rejected change was never executed, so it is not reported as "failed".
// Handled explicitly in both the close-status and the legacy branch.
const REJECTED_CHANGE_STATUS = "REJECTED";

const CANCELED_CHANGE_STATUSES = new Set<string>([
  "CANCELED",
  "CANCELLED",
  "SKIPPED",
  "CLOSED_SKIPPED",
]);

// Terminal overall job status which means the work inside the change is done.
const OVERALL_SUCCESS = new Set<string>(["SUCCESSFUL"]);

// Job statuses which can only occur before the change has been created in
// ServiceNow. Used to tell "change not created yet" apart from "change open".
const JOB_STATUSES_BEFORE_CHANGE_CREATION = new Set<string>([
  "NEW",
  "WAITING",
  "WAITING_FOR_AWX_ENABLEMENT",
  "WAITING_FOR_AWX_CONFIGURATION",
  "WAITING_FOR_SERVICE_NOW_ENABLEMENT",
  "WAITING_FOR_SERVICE_NOW_CONFIGURATION",
]);

// Single source of truth for every state. Keeping the texts in one place avoids
// the branches drifting apart, which happened when they were inlined.
function notCreatedState(): ChangeState {
  return {
    title: "Change noch nicht erstellt",
    shortTitle: "ausstehend",
    detail:
      "Der Change wurde noch nicht in ServiceNow angelegt. Er wird erstellt, sobald der Auftrag gestartet wird.",
    tone: "neutral",
    icon: mdiLockClock,
  };
}

function openState(): ChangeState {
  return {
    title: "Change ist offen",
    shortTitle: "offen",
    detail:
      "Der Change ist noch nicht abgeschlossen. Die Arbeitsschritte laufen innerhalb dieses Changes.",
    tone: "open",
    icon: mdiLockOpenVariant,
  };
}

function successState(): ChangeState {
  return {
    title: "Change erfolgreich geschlossen",
    shortTitle: "erfolgreich",
    detail: "Der Change wurde erfolgreich abgeschlossen.",
    tone: "success",
    icon: mdiLockCheck,
  };
}

function errorState(): ChangeState {
  return {
    title: "Change mit Fehler geschlossen",
    shortTitle: "Fehler",
    detail:
      "Der Change wurde abgeschlossen, aber mindestens ein Schritt ist fehlgeschlagen.",
    tone: "error",
    icon: mdiLockAlert,
  };
}

function canceledState(): ChangeState {
  return {
    title: "Change abgebrochen",
    shortTitle: "abgebrochen",
    detail: "Der Change wurde abgebrochen bzw. übersprungen.",
    tone: "neutral",
    icon: mdiCancel,
  };
}

function rejectedState(): ChangeState {
  return {
    title: "Change abgelehnt",
    shortTitle: "abgelehnt",
    detail: "Der Change wurde abgelehnt und nicht durchgeführt.",
    tone: "neutral",
    icon: mdiCancel,
  };
}

function unknownState(technicalStatus: string): ChangeState {
  return {
    title: "Change-Status unbekannt",
    shortTitle: "unbekannt",
    detail:
      technicalStatus === ""
        ? "Vom Change-System liegt noch kein Status vor."
        : `Technischer Status: ${technicalStatus}`,
    tone: "neutral",
    icon: mdiHelpCircleOutline,
  };
}

export function getChangeState(
  changeStatus?: string | null,
  overallStatus?: string | null,
  changeCloseStatus?: string | null
): ChangeState {
  const value = normalize(changeStatus);
  const close = normalize(changeCloseStatus);
  const overall = normalize(overallStatus);

  // A new job has not created its change in ServiceNow yet. For such rows the
  // backend either reports no close status or the neutral default "NOT_CLOSED",
  // which would otherwise be rendered as "Change ist offen". This check must run
  // before the close status is evaluated. A meaningful close status (successful,
  // failed, canceled, ...) still takes precedence.
  const changeNotCreatedYet =
    (value === "" || value === "NEW") &&
    (overall === "" || JOB_STATUSES_BEFORE_CHANGE_CREATION.has(overall));

  if (
    changeNotCreatedYet &&
    (close === "" || close === "UNKNOWN" || close === "NOT_CLOSED")
  ) {
    return notCreatedState();
  }

  // Preferred source: the explicit close state written by the backend.
  if (close !== "" && close !== "UNKNOWN") {
    if (SUCCESS_CHANGE_STATUSES.has(close)) return successState();
    if (close === REJECTED_CHANGE_STATUS) return rejectedState();
    if (CANCELED_CHANGE_STATUSES.has(close)) return canceledState();
    if (ERROR_CHANGE_STATUSES.has(close)) return errorState();
    if (close === "NOT_CLOSED" || OPEN_CHANGE_STATUSES.has(close)) {
      return openState();
    }
    return unknownState(close);
  }

  // Legacy fallback for rows without an explicit close state.
  if (CANCELED_CHANGE_STATUSES.has(value)) return canceledState();
  if (value === REJECTED_CHANGE_STATUS) return rejectedState();
  if (ERROR_CHANGE_STATUSES.has(value)) return errorState();
  if (SUCCESS_CHANGE_STATUSES.has(value)) return successState();

  if (OPEN_CHANGE_STATUSES.has(value)) {
    // "approved" only means ServiceNow has approved the change. The change is
    // still open while AWX, discovery and tagging are running inside it.
    if (value === "APPROVED" && OVERALL_SUCCESS.has(overall)) {
      return successState();
    }
    return openState();
  }

  return unknownState(value);
}
