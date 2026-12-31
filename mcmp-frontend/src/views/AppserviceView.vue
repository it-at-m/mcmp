<template>
  <v-container
    fluid
    class="split-container"
  >
    <div
      class="split-view"
      :class="{ resizing: isResizing }"
    >
      <div
        class="left-panel"
        :style="{ width: leftPanelWidth + 'px' }"
      >
        <appservice-list
          :selected="selectedAppserviceRows"
          :initial-search="appserviceSearch"
          @update:selected="onAppserviceSelected"
          @update:search="appserviceSearch = $event"
        />
      </div>

      <div
        class="split-handle"
        tabindex="0"
        @mousedown="startResize"
        @touchstart="startResize"
        @keyup.left.prevent="resizeLeft"
        @keyup.right.prevent="resizeRight"
      >
        <span class="split-handle-bar left"></span>
        <span class="split-handle-bar right"></span>
      </div>

      <div class="right-panel">
        <div v-if="notFound">
          <v-row class="pa-4">
            <v-col cols="12">
              <common-alert
                type="warning"
                prominent
              >
                <div class="text-subtitle-1">
                  Der Anwendungsservice existiert nicht (mehr) oder Sie haben
                  keine Berechtigung.
                </div>
                <div class="text-body-2 mt-2">
                  Bitte aktualisieren Sie Ihr Lesezeichen oder wählen Sie einen
                  Anwendungsservice aus der Liste links aus.
                  <span v-if="notFoundId !== null">
                    (ID: {{ notFoundId }})</span
                  >
                </div>
              </common-alert>
            </v-col>
          </v-row>
        </div>
        <div
          v-else-if="selectedAppservice"
          class="right-panel-inner"
        >
          <div class="right-panel-sticky">
            <detail-page-header
              :appservice-id="selectedAppservice.id"
              :appservice-name="selectedAppservice.name"
            >
              <template #actions>
                <action-button
                  v-for="ticket in appserviceShopLinks"
                  :key="ticket.Name"
                  :color="ticket.color"
                  :icon="ticket.icon"
                  :tooltip="ticket.Name"
                  :link="ticket.href"
                />
              </template>
            </detail-page-header>
            <div class="d-flex align-center">
              <v-tabs
                v-model="tabAppservices"
                align-tabs="start"
                slider-color="primary"
                class="flex-grow-1"
              >
                <v-tab value="Allgemeines">
                  Allgemeines
                  <template #prepend>
                    <v-icon size="x-large">{{ mdiHome }}</v-icon>
                  </template>
                </v-tab>
                <v-tab value="History">
                  History
                  <template #prepend>
                    <v-icon size="x-large">{{ mdiHistory }}</v-icon>
                  </template>
                </v-tab>
              </v-tabs>

              <collapse-all-cards-button
                :expanded="allCardsExpanded"
                @toggle="toggleAllCards"
              />
            </div>
          </div>
          <div
            ref="scrollContainer"
            class="right-panel-scroll"
            tabindex="-1"
          >
            <v-tabs-window v-model="tabAppservices">
              <v-tabs-window-item value="Allgemeines">
                <appservice-details-allgemein
                  :selected-appservice="selectedAppservice"
                />
                <app-service-details-green-i-t
                  :selected-appservice="selectedAppservice"
                />
                <appservice-details-server
                  :selected-appservice="selectedAppservice"
                />
                <appservice-details-storage
                  :selected-appservice="selectedAppservice"
                />
                <appservice-details-loadbalancer
                  :selected-appservice="selectedAppservice"
                />
                <appservice-details-openshift
                  :selected-appservice="selectedAppservice"
                />
                <appservice-details-repos
                  :selected-appservice="selectedAppservice"
                />
              </v-tabs-window-item>

              <v-tabs-window-item value="History">
                <app-service-detail-history
                  :history="history"
                  :loading="loadingHistory"
                  :page="currentPage"
                  :items-per-page="currentItemsPerPage"
                  :job-id-to-expand="historyJobId"
                  @refresh-jobs="fetchHistory"
                  @update:page="handlePageUpdate($event)"
                  @update:items-per-page="handleItemsPerPageUpdate($event)"
                  @update:sort="onSort"
                  @update:filters="onHistoryFilters"
                />
              </v-tabs-window-item>
            </v-tabs-window>
          </div>
        </div>
        <div
          v-else
          class="d-flex justify-center align-center h-100 text-grey"
        ></div>
      </div>
    </div>
  </v-container>
</template>

<script setup lang="ts">
import type { HistoryFilters } from "@/components/Appservice/AppServiceDetailHistory.vue";
import type Appservice from "@/types/Appservice";
import type AppserviceListItem from "@/types/AppserviceList";
import type JobList from "@/types/JobList";
import type { Page } from "@/types/Page";

import {
  mdiAccountKey,
  mdiDelete,
  mdiHistory,
  mdiHome,
  mdiPencil,
  mdiPlus,
} from "@mdi/js";
import { computed, onMounted, onUnmounted, provide, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";

import appserviceService from "@/api/appserviceService";
import jobService from "@/api/jobService";
import AppServiceDetailHistory from "@/components/Appservice/AppServiceDetailHistory.vue";
import AppserviceDetailsAllgemein from "@/components/Appservice/AppserviceDetailsAllgemein.vue";
import AppServiceDetailsGreenIT from "@/components/Appservice/AppServiceDetailsGreenIT.vue";
import AppserviceDetailsLoadbalancer from "@/components/Appservice/AppserviceDetailsLoadbalancer.vue";
import AppserviceDetailsOpenshift from "@/components/Appservice/AppserviceDetailsOpenshift.vue";
import AppserviceDetailsRepos from "@/components/Appservice/AppserviceDetailsRepos.vue";
import AppserviceDetailsServer from "@/components/Appservice/AppserviceDetailsServer.vue";
import AppserviceDetailsStorage from "@/components/Appservice/AppserviceDetailsStorage.vue";
import AppserviceList from "@/components/Appservice/AppserviceList.vue";
import CollapseAllCardsButton from "@/components/common/CollapseAllCardsButton.vue";
import CommonAlert from "@/components/common/CommonAlert.vue";
import DetailPageHeader from "@/components/common/DetailPageHeader.vue";
import ActionButton from "@/components/Server/ActionButtons/ActionButton.vue";
import { useAutoRefresh } from "@/composables/useAutoRefresh";
import { useCollapsibleCards } from "@/composables/useCollapsibleCards";
import { useScrollRestoration } from "@/composables/useScrollRestoration";
import { useTabQuerySync } from "@/composables/useTabQuerySync";

const selectedAppserviceRows = ref<AppserviceListItem[]>([]);
const selectedAppservice = ref<Appservice | null>(null);
const tabAppservices = ref("Allgemeines");
const appserviceSearch = ref("");
const loadingDetails = ref(false);
const scrollContainer = ref<HTMLElement | null>(null);

// History State
const history = ref<Page<JobList> | null>(null);
const loadingHistory = ref(false);
const currentPage = ref(1);
const currentItemsPerPage = ref(10);
const currentSortBy = ref<string | null>(null);
const currentSortDesc = ref(false);
const historyFilters = ref<HistoryFilters>({
  searchText: null,
  createdFrom: null,
  createdTo: null,
});

const hasOpenDialog = ref(false);
provide("registerOpenDialog", () => {
  hasOpenDialog.value = true;
});
provide("unregisterOpenDialog", () => {
  hasOpenDialog.value = false;
});

const { allCardsExpanded, toggleAllCards, setCardExpanded } =
  useCollapsibleCards(tabAppservices);
useTabQuerySync(tabAppservices);
useTabQuerySync(appserviceSearch, "search");
useScrollRestoration(scrollContainer);

const notFound = ref(false);
const notFoundId = ref<number | null>(null);

const appserviceShopLinks = [
  {
    Name: "Erstellen",
    icon: mdiPlus,
    color: "btn_green",
    href: "https://it-services.muenchen.de/sp?id=sc_cat_item&sys_id=b3b788ca1b2ca550e52dfddacd4bcbb4",
  },
  {
    Name: "Bearbeiten",
    icon: mdiPencil,
    color: "accent",
    href: "https://it-services.muenchen.de/sp?id=sc_cat_item&sys_id=fc165be41b49e990e52dfddacd4bcb1b",
  },
  {
    Name: "Stilllegen",
    icon: mdiDelete,
    color: "btn_red",
    href: "https://it-services.muenchen.de/sp?id=sc_cat_item&sys_id=a58ee9d71b4f16104b4ffd509b4bcbbb",
  },
  {
    Name: "Zugriff bearbeiten",
    icon: mdiAccountKey,
    color: "secondary",
    href: "https://it-services.muenchen.de/sp?id=sc_cat_item&sys_id=58f6edb71b77ec10e52dfddacd4bcb6c",
  },
];

const route = useRoute();
const router = useRouter();
const historyJobId = computed(() => {
  const queryJobId = route.query.jobId;
  if (typeof queryJobId !== "string") return null;
  const jobId = Number(queryJobId);
  return Number.isSafeInteger(jobId) && jobId > 0 ? jobId : null;
});

const leftPanelWidth = ref(400);
const isResizing = ref(false);
const minWidthPercent = 0.07;
const maxWidthPercent = 0.35;

function onAppserviceSelected(rows: AppserviceListItem[]) {
  const query = { ...route.query };
  delete query.jobId;

  const id = rows[0]?.id;
  if (!id) {
    void router.push({ path: "/appservice", query });
    return;
  }

  const targetPath = `/appservice/${id}`;
  if (route.path !== targetPath) {
    void router.push({ path: targetPath, query });
  }
}

async function loadSelectedAppservice(id: number) {
  try {
    const res = await appserviceService.getAppservice(loadingDetails, id);
    if (!res || !res.id) {
      selectedAppservice.value = null;
      notFound.value = true;
      notFoundId.value = id;
      return;
    }

    selectedAppservice.value = res;
    selectedAppserviceRows.value = [
      { id: res.id, name: res.name } as AppserviceListItem,
    ];
    notFound.value = false;
    notFoundId.value = null;

    if (tabAppservices.value === "History") {
      void fetchHistory();
    }
  } catch {
    selectedAppservice.value = null;
    notFound.value = true;
    notFoundId.value = id;
  }
}

async function syncSelectionFromRoute(
  appIdParam: string | string[] | undefined
) {
  const routeAppId = typeof appIdParam === "string" ? Number(appIdParam) : NaN;
  if (Number.isNaN(routeAppId)) {
    selectedAppservice.value = null;
    selectedAppserviceRows.value = [];
    notFound.value = false;
    notFoundId.value = null;
    return;
  }

  notFound.value = false;
  notFoundId.value = null;

  if (selectedAppservice.value?.id === routeAppId) {
    selectedAppserviceRows.value = [
      {
        id: selectedAppservice.value.id,
        name: selectedAppservice.value.name,
      } as AppserviceListItem,
    ];
    return;
  }

  selectedAppserviceRows.value = [{ id: routeAppId } as AppserviceListItem];
  await loadSelectedAppservice(routeAppId);
}

// History API Handler & Pagination
function fetchHistory(silent = false) {
  const appId = selectedAppservice.value?.id;
  if (appId) {
    const loadingRef = silent ? ref(false) : loadingHistory;
    return jobService
      .getJobsByAppServiceId(
        loadingRef,
        appId,
        currentPage.value,
        currentItemsPerPage.value,
        currentSortBy.value,
        currentSortDesc.value,
        historyFilters.value,
        historyJobId.value
      )
      .then((res) => {
        if (
          historyJobId.value !== null &&
          res.content.some((job) => job.id === historyJobId.value)
        ) {
          currentPage.value = res.page.number + 1;
        }
        history.value = res;
      });
  } else {
    history.value = null;
    return Promise.resolve();
  }
}

function handlePageUpdate(page: number) {
  currentPage.value = page;
  void fetchHistory();
}

function handleItemsPerPageUpdate(items: number) {
  currentItemsPerPage.value = items;
  currentPage.value = 1;
  void fetchHistory();
}

function onSort(sort: { by: string; desc: boolean }) {
  currentSortBy.value = sort.by;
  currentSortDesc.value = sort.desc;
  void fetchHistory();
}

function onHistoryFilters(filters: HistoryFilters) {
  historyFilters.value = filters;
  currentPage.value = 1;
  void fetchHistory();
}

/**
 * Silent refresh used by the auto refresh timer (analogous to
 * ServerView.refreshServerData): reloads the selected appservice and,
 * if the history tab is active, its job list.
 */
async function refreshAppserviceData() {
  const appserviceId = selectedAppservice.value?.id;
  if (!appserviceId || notFound.value || hasOpenDialog.value) return;

  try {
    const res = await appserviceService.getAppservice(ref(false), appserviceId);
    if (res?.id) selectedAppservice.value = res;
  } catch (error) {
    console.debug("Auto refresh of appservice details failed:", error);
  }

  if (tabAppservices.value === "History") {
    void fetchHistory(true);
  }
}

const { start: startAutoRefresh } = useAutoRefresh(() =>
  refreshAppserviceData()
);

onMounted(() => {
  startAutoRefresh();
});

function startResize(event: MouseEvent | TouchEvent) {
  isResizing.value = true;
  const splitView = document.querySelector(".split-view");
  splitView?.classList.add("resizing");
  document.addEventListener("mousemove", handleResize);
  document.addEventListener("mouseup", stopResize);
  document.addEventListener("touchmove", handleResize);
  document.addEventListener("touchend", stopResize);
  event.preventDefault();
}

function resizeLeft() {
  const container = document.querySelector(".split-container") as HTMLElement;
  if (!container) return;
  const minWidth = container.offsetWidth * minWidthPercent;
  leftPanelWidth.value = Math.max(leftPanelWidth.value - 20, minWidth);
}

function resizeRight() {
  const container = document.querySelector(".split-container") as HTMLElement;
  if (!container) return;
  const maxWidth = container.offsetWidth * maxWidthPercent;
  leftPanelWidth.value = Math.min(leftPanelWidth.value + 20, maxWidth);
}

function handleResize(event: MouseEvent | TouchEvent) {
  if (!isResizing.value) return;

  const clientX =
    "touches" in event
      ? (event.touches[0]?.clientX ?? event.changedTouches[0]?.clientX)
      : event.clientX;
  if (clientX === undefined) return;

  const containerRect = (event.target as HTMLElement)
    .closest(".split-container")
    ?.getBoundingClientRect();

  if (containerRect) {
    const containerWidth = containerRect.width;
    const minWidth = containerWidth * minWidthPercent;
    const maxWidth = containerWidth * maxWidthPercent;
    const newWidth = clientX - containerRect.left;
    leftPanelWidth.value = Math.min(Math.max(newWidth, minWidth), maxWidth);
  }
}

function stopResize() {
  isResizing.value = false;
  const splitView = document.querySelector(".split-view");
  splitView?.classList.remove("resizing");
  document.removeEventListener("mousemove", handleResize);
  document.removeEventListener("mouseup", stopResize);
  document.removeEventListener("touchmove", handleResize);
  document.removeEventListener("touchend", stopResize);
}

onUnmounted(() => {
  document.removeEventListener("mousemove", handleResize);
  document.removeEventListener("mouseup", stopResize);
  document.removeEventListener("touchmove", handleResize);
  document.removeEventListener("touchend", stopResize);
});

watch(
  () => route.params.appId,
  (newId) => {
    void syncSelectionFromRoute(newId);
  },
  { immediate: true }
);

watch(historyJobId, () => {
  currentPage.value = 1;
  if (selectedAppservice.value?.id && tabAppservices.value === "History") {
    void fetchHistory();
  }
});

watch(history, (historyPage) => {
  const linkedJob = historyPage?.content.find(
    (job) => job.id === historyJobId.value
  );
  if (linkedJob?.awxJobEnabled) {
    setCardExpanded(`${tabAppservices.value}::AWX`, true);
  }
});

watch(tabAppservices, (newTab) => {
  if (selectedAppservice.value?.id && newTab === "History") {
    currentPage.value = 1;
    currentItemsPerPage.value = 10;
    void fetchHistory();
  }
});
</script>
