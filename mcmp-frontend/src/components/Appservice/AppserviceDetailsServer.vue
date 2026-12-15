<template>
  <div
    v-if="props.selectedAppservice"
    class="links"
  >
    <common-card
      :title="cardTitle"
      top-margin="0"
      :is-default-expanded="false"
    >
      <template #append-title>
        <v-tooltip
          location="top"
          :text="`Gesamtanzahl Server: ${serverCount}`"
        >
          <template #activator="{ props: tooltipProps }">
            <span
              v-bind="tooltipProps"
              class="d-inline-flex"
            >
              <count-badge :count="serverCount" />
            </span>
          </template>
        </v-tooltip>
        <v-tooltip
          v-if="anyServerHasWarnings"
          location="top"
          text="Handlungsbedarf an mind. einem Server"
        >
          <template #activator="{ props: tooltipProps }">
            <span
              v-bind="tooltipProps"
              class="ml-2 d-inline-flex warning-badge"
            >
              <count-badge
                :count="
                  (props.selectedAppservice?.servers || []).filter(
                    (s: any) => s.hasWarnings
                  ).length
                "
              />
            </span>
          </template>
        </v-tooltip>
        <v-tooltip
          v-if="anyServerPoweredOff"
          location="top"
          :text="`${poweredOffCount} Server ausgeschaltet (poweredOff) – ggf. abbaubar`"
        >
          <template #activator="{ props: tooltipProps }">
            <span
              v-bind="tooltipProps"
              class="ml-2 d-inline-flex powered-off-badge"
            >
              <count-badge :count="poweredOffCount" />
            </span>
          </template>
        </v-tooltip>
      </template>

      <template #toolbar-actions>
        <div class="action-buttons">
          <add-snapshot
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :selected-servers="serversForBatch"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleForSnapshot
            "
            :parent-disabled-tooltip="snapshotDisabledTooltip"
            @save="onBatchOrderCompleteDone"
          />
          <action-button
            color="btn_green"
            :icon="mdiPlay"
            :tooltip="powerStartTooltip"
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :selected-servers="serversForBatch"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleToStart
            "
            job-to-call="START_SERVER"
            show-confirm-dialog
            confirm-dialog-title="VM starten"
            confirm-dialog-text="Wollen Sie diese VMs wirklich starten?"
            @change="onBatchOrderCompleteDone"
          />
          <action-button
            color="btn_red"
            :icon="mdiStop"
            :tooltip="powerStopTooltip"
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :selected-servers="serversForBatch"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleToStop
            "
            job-to-call="STOP_SERVER"
            show-confirm-dialog
            confirm-dialog-title="VM Stoppen"
            confirm-dialog-text="Wollen Sie diese VMs wirklich stoppen?"
            :confirm-dialog-warning="
              serversForBatch.some((server) => server.dbOracle)
                ? oracleBackupWarning
                : undefined
            "
            confirm-text-at-bottom
            use-extra-sure-dialog
            extra-sure-checkbox-text="Mir ist bewusst, dass durch das Stoppen der VM eine Serviceunterbrechung entsteht."
            @change="onBatchOrderCompleteDone"
          />
          <action-button
            color="btn_red"
            :icon="mdiRestart"
            :tooltip="powerRestartTooltip"
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :selected-servers="serversForBatch"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleToRestart
            "
            job-to-call="RESTART_SERVER"
            show-confirm-dialog
            confirm-dialog-title="VM Neustarten"
            confirm-dialog-text="Wollen Sie diese VMs wirklich neustarten?"
            use-extra-sure-dialog
            extra-sure-checkbox-text="Mir ist bewusst, dass durch das Neustarten der VM eine Serviceunterbrechung entsteht."
            @change="onBatchOrderCompleteDone"
          />
          <pause-server-btn
            :icon="mdiWrenchClock"
            :tooltip="powerPauseTooltip"
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :selected-servers="serversForBatch"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleToPause
            "
            @change="onBatchOrderCompleteDone"
          />
          <root-admin-rechte-btn
            :icon="mdiKeyChain"
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :selected-servers="serversForBatch"
            :disabled="!allSelectedServersEligibleForRoot"
            :tooltip="rootAdminTooltip"
            :show-confirm-dialog="true"
            :confirm-dialog-title="`Root/Admin-Rechte für ${selectedServers.length} Server bestellen`"
            :confirm-dialog-text="`Sind Sie sicher, dass Sie Root/Admin-Rechte für die ${selectedServers.length} ausgewählten Server bestellen möchten?`"
            @change="onBatchOrderCompleteDone"
          />
          <check-mk-dialog
            title="checkmk Überwachung Downtime"
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleForDowntime
            "
            :parent-disabled-tooltip="downtimeDisabledTooltip"
            @save="onBatchOrderCompleteDone"
          />
          <win-wartungs-modus-batch-menu
            :selected-server-ids="selectedServers"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleForWindowsMaintenance
            "
            :parent-disabled-tooltip="windowsMaintenanceDisabledTooltip"
            @save="onBatchOrderCompleteDone"
          />
          <action-button
            color="btn_red"
            :icon="mdiDelete"
            :tooltip="deleteTooltip"
            :is-batch-operation="true"
            :selected-server-ids="selectedServers"
            :selected-servers="serversForBatch"
            :parent-all-selected-servers-eligible="
              allSelectedServersEligibleToDelete
            "
            :job-resolver="
              (server) =>
                server.roleLinux
                  ? 'LINUX_DELETE_SERVER'
                  : 'WINDOWS_DELETE_SERVER'
            "
            show-confirm-dialog
            confirm-dialog-title="Server abbauen"
            confirm-dialog-text="Wollen Sie die ausgewählten Server wirklich abbauen?"
            confirm-dialog-hint="Hinweis: Shares/Netzlaufwerke welche mit dem Abbau dieser Server verwaist sind werden automatisch mit abgebaut."
            use-extra-sure-dialog
            extra-sure-checkbox-text="Ich bin mir sicher."
            @change="onBatchOrderCompleteDone"
          />
          <install-dialog
            :key="props.selectedAppservice.id"
            :appservice="props.selectedAppservice"
            @order-done="onBatchOrderCompleteDone"
          >
            <template #activator="{ props: activatorProps }">
              <v-tooltip
                location="top"
                text="zusätzlichen Server bestellen"
              >
                <template #activator="{ props: tooltipProps }">
                  <v-btn
                    v-bind="{ ...activatorProps, ...tooltipProps }"
                    icon
                    flat
                    aria-label="zusätzlichen Server bestellen"
                  >
                    <v-icon :icon="mdiPlus" />
                  </v-btn>
                </template>
              </v-tooltip>
            </template>
          </install-dialog>
        </div>
      </template>

      <v-data-table
        v-model="selectedServers"
        :headers="headers"
        :items="servers"
        :items-per-page="-1"
        item-value="id"
        density="compact"
        hover
        show-select
        hide-default-footer
        class="server-table"
      >
        <template #no-data>
          <div class="py-4 text-center text-medium-emphasis">
            Keine Server zugewiesen
          </div>
        </template>
        <template #item.serverKind="{ item }">
          <v-icon
            v-if="serverKindText(item.serverKind)"
            size="small"
            class="server-kind-icon"
            @mouseenter="
              onRowTooltipHover($event, serverKindText(item.serverKind))
            "
            @mouseleave="onRowTooltipLeave"
            @focus="onRowTooltipHover($event, serverKindText(item.serverKind))"
            @blur="onRowTooltipLeave"
          >
            {{ serverKindIcon(item.serverKind) }}
          </v-icon>
        </template>
        <template #item.name="{ item }">
          <div class="d-flex align-center">
            <span class="font-weight-bold">
              <router-link :to="`/server/${item.id}`">
                {{ item.name }}
              </router-link>
            </span>
            <router-link
              v-if="item.hasWarnings"
              :to="`/server/${item.id}`"
              class="d-flex align-center text-decoration-none"
            >
              <v-icon
                :icon="mdiAlert"
                color="orange"
                size="20"
                class="ml-1"
                @mouseenter="onRowTooltipHover($event, getWarningTooltip(item))"
                @mouseleave="onRowTooltipLeave"
                @focus="onRowTooltipHover($event, getWarningTooltip(item))"
                @blur="onRowTooltipLeave"
              />
            </router-link>
          </div>
        </template>
        <template #item.powerState="{ item }">
          <div class="d-flex align-center">
            <div class="power-state-icon-inline mr-2">
              <v-icon
                :color="
                  item.powerState === 'poweredOn'
                    ? 'btn_green'
                    : item.powerState === 'poweredOff'
                      ? 'btn_red'
                      : 'accent'
                "
                size="20"
              >
                {{
                  item.powerState === "poweredOn"
                    ? mdiPlayCircle
                    : item.powerState === "poweredOff"
                      ? mdiStopCircle
                      : mdiPauseCircle
                }}
              </v-icon>
            </div>
            <span>
              {{
                item.powerState === "poweredOn"
                  ? "Ein"
                  : item.powerState === "poweredOff"
                    ? "Aus"
                    : "Standby"
              }}
            </span>
          </div>
        </template>
        <template #item.managed="{ item }">
          <v-icon
            v-if="getManagedServerItem(item).managed"
            :icon="mdiCheckCircle"
            color="btn_green"
            @mouseenter="onRowTooltipHover($event, 'in Foreman verwaltet')"
            @mouseleave="onRowTooltipLeave"
            @focus="onRowTooltipHover($event, 'in Foreman verwaltet')"
            @blur="onRowTooltipLeave"
          />
          <v-icon
            v-else-if="getManagedServerItem(item).virtualAppliance"
            :icon="mdiServerNetwork"
            color="accent"
            @mouseenter="
              onRowTooltipHover(
                $event,
                'virtuelle Appliance, eingeschränkte Funktionen'
              )
            "
            @mouseleave="onRowTooltipLeave"
            @focus="
              onRowTooltipHover(
                $event,
                'virtuelle Appliance, eingeschränkte Funktionen'
              )
            "
            @blur="onRowTooltipLeave"
          />
          <v-icon
            v-else
            :icon="mdiCancel"
            color="grey"
            @mouseenter="
              onRowTooltipHover(
                $event,
                'nicht verwaltet, eingeschränkte Funktionen'
              )
            "
            @mouseleave="onRowTooltipLeave"
            @focus="
              onRowTooltipHover(
                $event,
                'nicht verwaltet, eingeschränkte Funktionen'
              )
            "
            @blur="onRowTooltipLeave"
          />
        </template>
        <template #item.os="{ item }">
          <div class="d-flex align-center">
            <os-cell
              :os-full-name="item.os || ''"
              size="small"
              class="os-icon-inline mr-2"
            />
            <span class="text-caption">
              {{ item.os }}
            </span>
          </div>
        </template>
        <template #item.memoryMb="{ item }">
          {{ formatter.formatMBtoGB(item.memoryMb ?? 0) }} GB
        </template>
        <template #item.vdisksCapacityInBytes="{ item }">
          {{ formatter.formatBtoGB(item.vdisksCapacityInBytes ?? 0) }} GB
        </template>
      </v-data-table>
    </common-card>

    <v-tooltip
      :model-value="!!rowTooltipActivator"
      :activator="rowTooltipActivator"
      :text="rowTooltipText"
    ></v-tooltip>
  </div>
</template>

<script setup lang="ts">
import type Appservice from "@/types/Appservice.ts";
import type Server from "@/types/Server.ts";
import type { ServerListExtended } from "@/types/ServerListExtended.ts";
import type { DataTableHeader } from "vuetify";

import {
  mdiAlert,
  mdiCancel,
  mdiCheckCircle,
  mdiCloud,
  mdiDelete,
  mdiKeyChain,
  mdiPauseCircle,
  mdiPlay,
  mdiPlayCircle,
  mdiPlus,
  mdiRestart,
  mdiServer,
  mdiServerNetwork,
  mdiStop,
  mdiStopCircle,
  mdiWrenchClock,
} from "@mdi/js";
import { computed, ref, watch } from "vue";

import serverService from "@/api/serverService";
import snapshotService from "@/api/snapshotService";
import CommonCard from "@/components/common/CommonCard.vue";
import CountBadge from "@/components/common/CountBadge.vue";
import InstallDialog from "@/components/install/InstallDialog.vue";
import ActionButton from "@/components/Server/ActionButtons/ActionButton.vue";
import CheckMkDialog from "@/components/Server/ActionButtons/CheckMkDialog.vue";
import PauseServerBtn from "@/components/Server/ActionButtons/PauseServerBtn.vue";
import RootAdminRechteBtn from "@/components/Server/ActionButtons/RootAdminRechteBtn.vue";
import WinWartungsModusBatchMenu from "@/components/Server/ActionButtons/WinWartungsModusBatchMenu.vue";
import AddSnapshot from "@/components/Server/AddSnapshot.vue";
import OsCell from "@/components/Server/OsCell.vue";
import { useFormatter } from "@/composables/formatter.ts";
import { useAppStore } from "@/stores/app";
import { useUserStore } from "@/stores/user.ts";
import { oracleBackupWarning } from "@/util/oracleBackupWarning";

const props = defineProps<{
  selectedAppservice: Appservice | null;
}>();

const formatter = useFormatter();
const appStore = useAppStore();
const userStore = useUserStore();

const isOperator = computed(() =>
  userStore.getUser?.authorities.includes("ROLE_OPERATOR")
);

const cardTitle = computed(() => "Server");
const serverCount = computed(
  () => props.selectedAppservice?.servers?.length ?? 0
);

const rowTooltipActivator = ref<HTMLElement | undefined>(undefined);
const rowTooltipText = ref("");

function onRowTooltipHover(event: Event, text: string) {
  rowTooltipActivator.value = event.currentTarget as HTMLElement;
  rowTooltipText.value = text;
}

function onRowTooltipLeave() {
  rowTooltipActivator.value = undefined;
}

const getWarningTooltip = (item: ServerListExtended) => {
  const parts: string[] = [];

  const curCpu = Number(item.numCpu ?? 0);
  const recCpu = Number(item.numCpuRecommended ?? 0);
  if (recCpu > 0 && recCpu < curCpu) {
    parts.push(`CPU: ${curCpu} -> ${recCpu} Cores`);
  }

  const curRam = Number(item.memoryMb ?? 0);
  const recRam = Number(item.memoryMbRecommended ?? 0);
  if (recRam > 0 && recRam < curRam) {
    parts.push(
      `RAM: ${formatter.formatMBtoGB(curRam)} -> ${formatter.formatMBtoGB(recRam)} GB`
    );
  }

  return parts.length > 0
    ? `Green-IT Empfehlung: ${parts.join(" | ")}`
    : "Handlung erforderlich";
};

const serverKindText = (kind?: string | null) => {
  if (!kind) return "";
  switch (String(kind).toUpperCase()) {
    case "HARDWARE":
      return "Hardware Server";
    case "VIRTUAL":
      return "Virtuelle Maschine";
    default:
      return "";
  }
};

const serverKindIcon = (kind?: string | null) => {
  if (!kind) return "";
  switch (String(kind).toUpperCase()) {
    case "HARDWARE":
      return mdiServer;
    case "VIRTUAL":
      return mdiCloud;
    default:
      return "";
  }
};

const localeCompare = (a: unknown, b: unknown) =>
  String(a ?? "")
    .toLowerCase()
    .localeCompare(String(b ?? "").toLowerCase());

const numericCompare = (a: unknown, b: unknown) =>
  Number(a ?? 0) - Number(b ?? 0);

const headers: DataTableHeader[] = [
  { title: "Typ", key: "serverKind", sort: localeCompare, width: 60 },
  { title: "Servername", key: "name", sort: localeCompare },
  { title: "Status", key: "powerState", sort: localeCompare },
  { title: "Modus", key: "managed" },
  { title: "Betriebssystem", key: "os", sort: localeCompare },
  { title: "CPUs", key: "numCpu", sort: numericCompare },
  { title: "RAM", key: "memoryMb", sort: numericCompare },
  {
    title: "Disks",
    key: "vdisksCapacityInBytes",
    sort: numericCompare,
  },
];

const servers = computed(() => props.selectedAppservice?.servers || []);

const selectedServers = ref<number[]>([]);
const fullServerCache = ref<Map<number, Server | null>>(new Map());
const snapshotCountCache = ref<Map<number, number | null>>(new Map());

const loadFullServer = async (id: number) => {
  const numId = Number(id);
  if (fullServerCache.value.has(numId)) return;
  const loading = ref(false);
  try {
    const server = await serverService.getServerById(loading, numId);
    fullServerCache.value.set(numId, server as Server);
    loadSnapshotCount(numId);
  } catch {
    fullServerCache.value.set(numId, null);
    loadSnapshotCount(numId);
  }
};

const preloadFullServers = (ids: number[]) => {
  ids.forEach((id) => {
    loadFullServer(id);
    loadSnapshotCount(id);
  });
};

const loadSnapshotCount = async (id: number) => {
  const numId = Number(id);
  if (snapshotCountCache.value.has(numId)) return;
  const loading = ref(false);
  try {
    const snaps = await snapshotService.getSnapshotsByServerId(loading, numId);
    snapshotCountCache.value.set(numId, snaps?.length ?? 0);
  } catch {
    snapshotCountCache.value.set(numId, null);
  }
};

const getManagedServerItem = (item: ServerListExtended): ServerEligibility => {
  const serverId = Number(item.id);
  const fullServer = fullServerCache.value.get(serverId);

  if (!fullServer && !fullServerCache.value.has(serverId)) {
    loadFullServer(serverId);
  }

  return fullServer || item;
};

const serversForBatch = computed(() => {
  return selectedServers.value
    .map((id) => fullServerCache.value.get(Number(id)))
    .filter((s): s is Server => !!s);
});

watch(
  () => props.selectedAppservice?.id,
  () => {
    selectedServers.value = [];
    fullServerCache.value = new Map();
  }
);

watch(
  () => props.selectedAppservice?.servers,
  (newServers) => {
    if (newServers && newServers.length) {
      const ids = newServers.map((s) => Number(s.id)).filter(Boolean);
      preloadFullServers(ids);
    }
  },
  { immediate: true, deep: true }
);

watch(selectedServers, (newIds, oldIds) => {
  const addedIds = newIds.filter((id) => !oldIds?.includes(id));
  if (addedIds.length) preloadFullServers(addedIds);
});

const onBatchOrderCompleteDone = () => {
  selectedServers.value = [];
};

const allSelectedDataLoaded = () =>
  selectedServers.value.length > 0 &&
  Array.from(fullServerCache.value.keys()).length >=
    selectedServers.value.length;

// Felder, die für die Berechtigungsprüfung gelesen werden. Erfüllt sowohl der
// vollständige Server als auch der Listeneintrag (Fallback bis zum Laden).
interface ServerEligibility {
  serverKind?: string;
  canEdit?: boolean;
  canManageSnapshots?: boolean;
  managed?: boolean;
  locked?: boolean;
  roleLinux?: boolean;
  roleWindows?: boolean;
  virtualAppliance?: boolean;
  powerState?: string;
  cloud?: { cloudType?: string } | null;
}

const allSelectedPass = (
  check: (s: ServerEligibility, id: number) => boolean
) => {
  if (selectedServers.value.length === 0) return false;
  if (!allSelectedDataLoaded()) return false;
  return selectedServers.value.every((id) => {
    const s =
      fullServerCache.value.get(Number(id)) ||
      (props.selectedAppservice?.servers || []).find(
        (ss) => Number(ss.id) === Number(id)
      );
    if (!s) return false;
    return check(s, Number(id));
  });
};

const isVmwareOrProxmox = (s: ServerEligibility) =>
  s.cloud?.cloudType === "VMWARE" || s.cloud?.cloudType === "PROXMOX";

const allSelectedServersEligibleForSnapshot = computed(
  () =>
    !appStore.isReadOnly &&
    !appStore.isLocked &&
    serversForBatch.value.length === selectedServers.value.length &&
    allSelectedPass((s, id) => {
      if (String(s.serverKind).toUpperCase() !== "VIRTUAL") return false;
      if (!isVmwareOrProxmox(s) || s.locked) return false;
      if (!(s.canManageSnapshots ?? s.canEdit)) return false;
      const cached = snapshotCountCache.value.get(Number(id));
      if (cached == null) return false;
      return cached === 0;
    })
);

const allSelectedServersEligibleForRoot = computed(() =>
  allSelectedPass((s) => {
    if (s.roleLinux) {
      return !!(s.canEdit || (isOperator.value && !s.locked)) && !!s.managed;
    }
    if (s.roleWindows) return !!s.canEdit && !!s.managed;
    return false;
  })
);

const allSelectedServersEligibleToStart = computed(() =>
  allSelectedPass(
    (s) => !!s.canEdit && isVmwareOrProxmox(s) && s.powerState === "poweredOff"
  )
);

const allSelectedServersEligibleToStop = computed(
  () =>
    serversForBatch.value.length === selectedServers.value.length &&
    allSelectedPass(
      (s) => !!s.canEdit && isVmwareOrProxmox(s) && s.powerState === "poweredOn"
    )
);

const allSelectedServersEligibleToPause = computed(() =>
  allSelectedPass(
    (s) => !!s.canEdit && isVmwareOrProxmox(s) && s.powerState === "poweredOn"
  )
);

const allSelectedServersEligibleToRestart = computed(() =>
  allSelectedPass(
    (s) => !!s.canEdit && isVmwareOrProxmox(s) && s.powerState === "poweredOn"
  )
);

const allSelectedServersEligibleToDelete = computed(() =>
  allSelectedPass((s) => {
    const hasValidOsRole = !!s.roleLinux || !!s.roleWindows;
    return !!s.canEdit && !!s.managed && hasValidOsRole && isVmwareOrProxmox(s);
  })
);

const allSelectedServersEligibleForDowntime = computed(() =>
  allSelectedPass((s) => !!s.canEdit)
);

const allSelectedServersEligibleForWindowsMaintenance = computed(() =>
  allSelectedPass((s) => !!s.roleWindows && !!s.canEdit && !!s.managed)
);

const noSelectionTooltip = "Keine Server ausgewählt.";

const snapshotDisabledTooltip = computed(() => {
  if (allSelectedServersEligibleForSnapshot.value) return "";
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (
    Array.from(fullServerCache.value.keys()).length <
    selectedServers.value.length
  ) {
    return "Serverdaten werden geladen. Bitte warten.";
  }
  return "Nur auf nicht gesperrten VMware-/Proxmox-Servern mit Snapshot-Berechtigung und ohne bestehenden Snapshot können Snapshots erstellt werden.";
});

const downtimeDisabledTooltip = computed(() => {
  if (allSelectedServersEligibleForDowntime.value) return "";
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (
    Array.from(fullServerCache.value.keys()).length <
    selectedServers.value.length
  ) {
    return "Serverdaten werden geladen. Bitte warten.";
  }
  return "Nur auf Servern mit Bestellberechtigung kann eine Downtime gesetzt werden.";
});

const windowsMaintenanceDisabledTooltip = computed(() => {
  if (allSelectedServersEligibleForWindowsMaintenance.value) return "";
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (
    Array.from(fullServerCache.value.keys()).length <
    selectedServers.value.length
  ) {
    return "Serverdaten werden geladen. Bitte warten.";
  }
  return "Nur auf verwalteten Windows-Servern mit Bestellberechtigung kann der Wartungsmodus gesetzt werden.";
});

const powerStartTooltip = computed(() => {
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (!allSelectedDataLoaded()) return "Wird geladen...";
  return allSelectedServersEligibleToStart.value
    ? "Start"
    : "die/eine ausgewählte VM ist bereits gestartet";
});

const powerStopTooltip = computed(() => {
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (
    selectedServers.value.some(
      (id) =>
        fullServerCache.value.has(Number(id)) &&
        !fullServerCache.value.get(Number(id))
    )
  ) {
    return "Serverdaten konnten nicht geladen werden.";
  }
  if (serversForBatch.value.length !== selectedServers.value.length)
    return "Serverdaten werden geladen. Bitte warten.";
  return allSelectedServersEligibleToStop.value
    ? "Stop"
    : "die/eine ausgewählte VM ist bereits gestoppt";
});

const powerPauseTooltip = computed(() => {
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (!allSelectedDataLoaded()) return "Wird geladen...";
  return allSelectedServersEligibleToPause.value
    ? "Pausieren / geplante Server Downtime"
    : "Nicht möglich";
});

const anyServerHasWarnings = computed(() => {
  return (props.selectedAppservice?.servers || []).some(
    (server) => server.hasWarnings
  );
});

const powerRestartTooltip = computed(() => {
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (!allSelectedDataLoaded()) return "Wird geladen...";
  return allSelectedServersEligibleToRestart.value
    ? "Restart"
    : "Nicht möglich";
});

const deleteTooltip = computed(() => {
  if (selectedServers.value.length === 0) return noSelectionTooltip;
  if (!allSelectedDataLoaded()) return "Wird geladen...";
  if (allSelectedServersEligibleToDelete.value) {
    return `Ausgewählte ${selectedServers.value.length} Server abbauen`;
  }
  return "Nur möglich, wenn ALLE ausgewählten Server verwaltete VMware/Proxmox-Server mit Bestellberechtigung sind.";
});

const rootAdminTooltip = computed(() => {
  if (selectedServers.value.length === 0) return noSelectionTooltip;

  if (
    Array.from(fullServerCache.value.keys()).length <
    selectedServers.value.length
  ) {
    return "Serverdaten werden geladen. Bitte warten.";
  }

  if (allSelectedServersEligibleForRoot.value) {
    return `Root/Admin-Rechte für ${selectedServers.value.length} Server bestellen`;
  }

  const notManaged: string[] = [];
  const noPermission: string[] = [];
  const unknownOs: string[] = [];

  selectedServers.value.forEach((id) => {
    const s = fullServerCache.value.get(Number(id));
    const name = s?.name || `Server ${id}`;
    if (!s) return;
    if (!s.managed) {
      notManaged.push(name);
      return;
    }
    if (s.roleLinux) {
      if (!(s.canEdit || (isOperator.value && !s.locked))) {
        noPermission.push(name);
      }
      return;
    }
    if (s.roleWindows) {
      if (!s.canEdit) {
        noPermission.push(name);
      }
      return;
    }
    unknownOs.push(name);
  });

  if (notManaged.length)
    return `Deaktiviert: ${notManaged.length} ausgewählte Server sind nicht verwaltet.`;
  if (noPermission.length)
    return `Deaktiviert: ${noPermission.length} ausgewählte Server haben keine Bestellberechtigung.`;
  if (unknownOs.length)
    return `Deaktiviert: ${unknownOs.length} ausgewählte Server haben unbekanntes Betriebssystem.`;

  return "Aktion deaktiviert.";
});

const poweredOffCount = computed(
  () =>
    (props.selectedAppservice?.servers || []).filter(
      (s) => s.powerState === "poweredOff"
    ).length
);

const anyServerPoweredOff = computed(() => poweredOffCount.value > 0);
</script>

<style scoped>
.server-table {
  table-layout: fixed;
  width: 100%;
}

.server-table th,
.server-table td {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.server-table th:first-child,
.server-table td:first-child {
  min-width: 64px;
  max-width: 64px;
  width: 64px;
  padding-left: 6px;
  padding-right: 6px;
  box-sizing: border-box;
  white-space: normal;
  text-align: center;
}

:deep(.server-table td:first-child .v-input--selection-controls),
:deep(.server-table th:first-child .v-input--selection-controls) {
  margin: 0 !important;
  display: inline-flex !important;
  align-items: center !important;
  justify-content: center !important;
}

.power-state-icon-inline {
  display: flex;
  /* noinspection CssUnresolvedCustomProperty */
  background-color: rgb(var(--v-theme-bg_icon));
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
}

:deep(.os-icon-inline img),
:deep(.os-icon-inline .os-icon) {
  width: 24px !important;
  height: 24px !important;
}

.action-buttons {
  display: flex;
  gap: 8px;
  align-items: center;
}
.warning-badge :deep(*) {
  background-color: orange !important;
  color: white !important;
}

.powered-off-badge :deep(*) {
  /* noinspection CssUnresolvedCustomProperty */
  background-color: rgb(var(--v-theme-_blue)) !important;
  color: white !important;
}
</style>
