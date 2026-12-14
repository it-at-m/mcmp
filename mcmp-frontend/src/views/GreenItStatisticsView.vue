<template>
  <v-container fluid>
    <h1 class="text-h5 mt-2">Green-IT Vergleich</h1>
    <p class="text-body-2 mt-2">
      Auflistung von Anwendungsservices nach maximal möglicher Einsparung.
      Anwendungsservices mit ausschließlich ausgeschalteten Servern werden
      separat angezeigt.
    </p>
    <v-alert
      v-if="error"
      type="error"
      class="mt-4"
    >
      Die Green-IT Statistik konnte nicht geladen werden.
    </v-alert>
    <template v-else>
      <green-it-ranking-chart
        title="Einsparpotenzial des Anwendungsservice "
        :statistics="activeStatistics"
        ranking="absolute"
        :loading="loading"
      />
      <green-it-ranking-chart
        title="Einsparpotenzial im Verhältnis zu den Gesamtressourcen des Anwendungsservice "
        :statistics="activeStatistics"
        ranking="percentage"
        :loading="loading"
      />
      <green-it-ranking-chart
        title="Einsparpotenzial von Anwendungsservices mit ausschließlich ausgeschalteten Servern"
        :statistics="poweredOffStatistics"
        ranking="absolute"
        include-zero
        :loading="loading"
      />
    </template>
  </v-container>
</template>

<script setup lang="ts">
import type { AppserviceGreenItStatistics } from "@/types/AppserviceGreenItStatistics";

import { computed, onMounted, ref } from "vue";

import appserviceService from "@/api/appserviceService";
import GreenItRankingChart from "@/components/Appservice/GreenItRankingChart.vue";

const statistics = ref<AppserviceGreenItStatistics[]>([]);
const activeStatistics = computed(() =>
  statistics.value.filter((item) => !item.onlyPoweredOff)
);
const poweredOffStatistics = computed(() =>
  statistics.value.filter((item) => item.onlyPoweredOff)
);
const loading = ref(false);
const error = ref(false);

onMounted(async () => {
  try {
    statistics.value = await appserviceService.getGreenItStatistics(loading);
  } catch {
    error.value = true;
  }
});
</script>
