// German labels for the overall job status (cmp.job.status). Keys are the
// normalized UPPER_SNAKE_CASE form of the backend values.
//
// Style guide:
// - Every label starts with a capital letter so the mixed list looks consistent.
// - "Wartet auf ..." is used for every state which is blocked by an external step.
// - Labels are fragments (they are shown after "Gesamtstatus: "), not sentences.
// - "CI" is technical jargon and intentionally kept short; it is explained in the
//   tooltips of the workflow display.
const JOB_STATUS_LABELS: Record<string, string> = {
  NEW: "Neu",
  WAITING: "Wartet",
  WAITING_FOR_APPROVAL: "Wartet auf Genehmigung in ServiceNow",
  APPROVED: "In ServiceNow genehmigt",
  RUNNING: "Läuft",
  AWX_RUNNING: "AWX läuft",
  AWX_COMPLETED: "AWX abgeschlossen",
  WAITING_FOR_QUICKDISCOVERY: "Neues CI wird in ServiceNow angelegt",
  QUICKDISCOVERY_COMPLETED: "Neues CI in ServiceNow angelegt",
  QUICKDISCOVERY_FAILED: "Anlegen des neuen CI in ServiceNow fehlgeschlagen",
  WAITING_FOR_TAGGING: "Zuordnung zum Anwendungsservice läuft",
  TAGGING_COMPLETED: "Zuordnung zum Anwendungsservice abgeschlossen",
  TAGGING_FAILED: "Zuordnung zum Anwendungsservice fehlgeschlagen",
  SUCCESSFUL: "Erfolgreich",
  FAILED: "Fehlgeschlagen",
  ERROR: "Fehlgeschlagen",
  CANCELED: "Abgebrochen",
  CANCELLED: "Abgebrochen",
  REJECTED: "Abgelehnt",
  SKIPPED: "Übersprungen",
  WAITING_FOR_AWX_ENABLEMENT: "Wartet auf AWX-Freischaltung",
  WAITING_FOR_AWX_CONFIGURATION: "Wartet auf AWX-Konfiguration",
  WAITING_FOR_SERVICE_NOW_ENABLEMENT: "Wartet auf ServiceNow-Freischaltung",
  WAITING_FOR_SERVICE_NOW_CONFIGURATION: "Wartet auf ServiceNow-Konfiguration",
  WAITING_FOR_INCIDENT_RESOLUTION: "Wartet auf die Lösung des Incidents",
  INCIDENT_FAILED: "Incident konnte nicht gelöst werden",
};

export function normalizeStatusKey(value?: string | null): string {
  if (!value) return "";
  return value
    .trim()
    .toUpperCase()
    .replace(/[\s-]+/g, "_");
}

/**
 * Returns the German label for an overall job status. Unknown values are
 * reported as "Unbekannt".
 */
export function getOverallStatusLabel(status?: string | null): string {
  if (!status) return "Unbekannt";
  return JOB_STATUS_LABELS[normalizeStatusKey(status)] ?? "Unbekannt";
}
