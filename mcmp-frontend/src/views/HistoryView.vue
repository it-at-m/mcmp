<template>
  <common-history
    :type="'user'"
    :history="history"
    :loading="loading"
    :headers="headers"
    :page="currentPage"
    :items-per-page="itemsPerPage"
    :total-items="totalItems"
    server-side
    title="Aufgaben"
    :show-refresh="true"
    @refresh="fetchHistory"
    @update:page="currentPage = $event"
    @update:items-per-page="itemsPerPage = $event"
    @update:sort="onSort"
  />
</template>

<script setup lang="ts">
import type JobList from "@/types/JobList.ts";

import { onMounted, provide, ref, watch } from "vue";

import jobService from "@/api/jobService";
import CommonHistory from "@/components/common/CommonHistory.vue";
import { useAutoRefresh } from "@/composables/useAutoRefresh";

const history = ref<JobList[]>([]);
const loading = ref(false);
const totalItems = ref(0);

const currentPage = ref(1);
const itemsPerPage = ref(10);
const sortBy = ref<string | null>("id");
const sortDesc = ref(true);

const hasOpenDialog = ref(false);
provide("registerOpenDialog", () => {
  hasOpenDialog.value = true;
});
provide("unregisterOpenDialog", () => {
  hasOpenDialog.value = false;
});

const emit = defineEmits<{
  getNotification: [];
}>();

const { start: startAutoRefresh } = useAutoRefresh(() => {
  // Keep the existing dialog guard: never refresh underneath an open dialog
  if (hasOpenDialog.value) return;
  fetchHistory();
  resetNotification();
});

onMounted(() => {
  fetchHistory();
  startAutoRefresh();
  resetNotification();
});

watch([currentPage, itemsPerPage], () => {
  fetchHistory();
});

function resetNotification(): void {
  jobService.resetNotifications(loading).then(() => {
    emit("getNotification");
  });
}

function fetchHistory() {
  jobService
    .getJobsByUsername(
      loading,
      currentPage.value,
      itemsPerPage.value,
      sortBy.value,
      sortDesc.value
    )
    .then((jobs) => {
      history.value = jobs.content;
      totalItems.value = jobs.page.totalElements;
    });
}

function onSort(sort: { by: string; desc: boolean }) {
  sortBy.value = sort.by;
  sortDesc.value = sort.desc;
  fetchHistory();
}

const headers = ref([
  { title: "Job-ID", key: "id" },
  { title: "Status", key: "status" },
  { title: "Titel", key: "title" },
  { title: "Erstellt am", key: "createdAt" },
  { title: "Startdatum", key: "changeStartDate" },
  { title: "Server", key: "serverName" },
]);
</script>
