// German labels for the overall job status (cmp.job.status). Keys are the
// normalized UPPER_SNAKE_CASE form of the backend values.
//
// Style guide:
// - Every label starts with a capital letter so the mixed list looks consistent.
// - "Wartet auf ..." is used for every state which is blocked by an external step.
// - Labels are fragments (they are shown after "Gesamtstatus: "), not sentences.
// - NEW is intentionally "Noch nicht gestartet" and not "Neu": the label has to
//   describe the state (created, but not started yet), not the age of the job.
// - "CI" is technical jargon and intentionally kept short; it is explained in the
//   tooltips of the workflow display.
const JOB_STATUS_LABELS: Record<string, string> = {
  NEW: "Noch nicht gestartet",
  WAITING: "Wartet",
  WAITING_FOR_APPROVAL: "Wartet auf Genehmigung in ServiceNow",
  APPROVED: "In ServiceNow genehmigt",
  RUNNING: "Läuft",
  AWX_RUNNING: "AWX läuft",
  AWX_COMPLETED: "AWX abgeschlossen",
  WAITING_FOR_QUICKDISCOVERY: "Neues CI wird in ServiceNow angelegt",
  WAITING_FOR_DATA_IMPORT: "Wartet auf Daten-Import",
  QUICKDISCOVERY_COMPLETED: "Neues CI in ServiceNow angelegt",
  QUICKDISCOVERY_FAILED: "Anlegen des neuen CI in ServiceNow fehlgeschlagen",
  WAITING_FOR_TAGGING: "Zuordnung zum Anwendungsservice läuft",
  TAGGING_COMPLETED: "Zuordnung zum Anwendungsservice abgeschlossen",
  TAGGING_FAILED: "Zuordnung zum Anwendungsservice fehlgeschlagen",
  SUCCESSFUL: "Erfolgreich",
  FAILED: "Fehlgeschlagen",
  ERROR: "Fehlgeschlagen",
  LOGICAL_FAILED: "Fehlgeschlagen",
  CANCELED: "Abgebrochen",
  CANCELLED: "Abgebrochen",
  REJECTED: "Abgelehnt",
  SKIPPED: "Übersprungen",
  NOT_EXECUTED: "Nicht ausgeführt",
  INCIDENT_SUCCESSFUL: "Incident gelöst",
  WAITING_FOR_AWX_ENABLEMENT: "Wartet auf AWX-Freischaltung",
  WAITING_FOR_AWX_CONFIGURATION: "Wartet auf AWX-Konfiguration",
  WAITING_FOR_SERVICE_NOW_ENABLEMENT: "Wartet auf ServiceNow-Freischaltung",
  WAITING_FOR_SERVICE_NOW_CONFIGURATION: "Wartet auf ServiceNow-Konfiguration",
  WAITING_FOR_INCIDENT_RESOLUTION: "Wartet auf die Lösung des Incidents",
  INCIDENT_FAILED: "Incident konnte nicht gelöst werden",
};
// Statuses which only mark an intermediate step inside a still running job.
// They must never be rendered as a final success, even though the stage itself
// has been finished successfully.
const INTERMEDIATE_JOB_STATUSES = new Set<string>([
  "APPROVED",
  "AWX_COMPLETED",
  "QUICKDISCOVERY_COMPLETED",
  "TAGGING_COMPLETED",
]);

export function normalizeStatusKey(value?: string | null): string {
  if (!value) return "";
  return value
    .trim()
    .toUpperCase()
    .replace(/[\s-]+/g, "_");
}

/**
 * Returns true when the given value is an intermediate stage of a running job.
 * Unknown values and terminal statuses return false.
 */
export function isIntermediateJobStatus(status?: string | null): boolean {
  const key = normalizeStatusKey(status);
  return key !== "" && INTERMEDIATE_JOB_STATUSES.has(key);
}

/**
 * Returns the German label for a status and falls back to the raw backend value
 * for unknown ones. Used for tooltips, where showing the technical value is more
 * helpful than a generic "Unbekannt".
 */
export function getStatusLabel(status?: string | null): string {
  if (!status) return "Unbekannt";
  const key = normalizeStatusKey(status);
  return JOB_STATUS_LABELS[key] ?? status.trim();
}

/**
 * Tooltip text for an overall job status. Intermediate stages get an explicit
 * hint so a finished step is not mistaken for a finished job.
 */
export function getJobStatusTooltip(status?: string | null): string {
  const label = getStatusLabel(status);
  return isIntermediateJobStatus(status)
    ? `${label} – der Job läuft weiter`
    : label;
}

/**
 * Returns the German label for an overall job status. Unknown values are
 * reported as "Unbekannt".
 */
export function getOverallStatusLabel(status?: string | null): string {
  if (!status) return "Unbekannt";
  return JOB_STATUS_LABELS[normalizeStatusKey(status)] ?? "Unbekannt";
}
