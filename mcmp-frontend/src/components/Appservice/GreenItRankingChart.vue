<template>
  <common-card
    :title="title"
    :loading="loading"
  >
    <div class="d-flex align-center flex-wrap ga-4 mb-4">
      <v-btn-toggle
        v-model="resource"
        color="primary"
        mandatory
        density="compact"
      >
        <v-btn value="cpu">CPU</v-btn>
        <v-btn value="ram">RAM</v-btn>
      </v-btn-toggle>
      <v-select
        v-model="limit"
        :items="limitOptions"
        label="Angezeigte Zeilen"
        density="compact"
        hide-details
        style="max-width: 200px"
      />
    </div>
    <p class="text-body-2 mb-2">
      ★ Anwendungsservice Favoriten werden oberhalb der Topliste angezeigt.
    </p>
    <v-chart
      v-if="rankingData.length > 0"
      :option="chartOption"
      :style="{ height: chartHeight, width: '100%' }"
      autoresize
      @click="onChartClick"
    />
    <p v-else-if="!loading">
      {{
        includeZero
          ? "Keine passenden Anwendungsservices vorhanden."
          : "Kein Einsparpotenzial vorhanden."
      }}
    </p>
  </common-card>
</template>

<script setup lang="ts">
import type { AppserviceGreenItStatistics } from "@/types/AppserviceGreenItStatistics";
import type { GreenItRanking, GreenItResource } from "@/util/greenItStatistics";

import { BarChart } from "echarts/charts";
import { GridComponent, TooltipComponent } from "echarts/components";
import { use } from "echarts/core";
import { LegacyGridContainLabel } from "echarts/features";
import { CanvasRenderer } from "echarts/renderers";
import { computed, ref } from "vue";
import VChart from "vue-echarts";
import { useRouter } from "vue-router";
import { useTheme } from "vuetify";

import CommonCard from "@/components/common/CommonCard.vue";
import { getGreenItRanking } from "@/util/greenItStatistics";

use([
  CanvasRenderer,
  BarChart,
  GridComponent,
  TooltipComponent,
  LegacyGridContainLabel,
]);

const props = defineProps<{
  title: string;
  statistics: AppserviceGreenItStatistics[];
  ranking: GreenItRanking;
  loading: boolean;
  includeZero?: boolean;
}>();

const resource = ref<GreenItResource>("cpu");
const limit = ref(10);
const limitOptions = [
  { title: "Top 10", value: 10 },
  { title: "Top 20", value: 20 },
  { title: "Top 50", value: 50 },
];
const theme = useTheme();
const router = useRouter();
const rankingData = computed(() =>
  getGreenItRanking(
    props.statistics,
    resource.value,
    props.ranking,
    limit.value,
    props.includeZero
  )
);
const chartData = computed(() => [...rankingData.value].reverse());
function onChartClick(event: {
  componentType?: string;
  seriesType?: string;
  dataIndex?: number;
}) {
  if (event.componentType !== "series" || event.seriesType !== "bar") return;
  const item =
    event.dataIndex == null ? undefined : chartData.value[event.dataIndex];
  if (item?.id != null) void router.push(`/appservice/${item.id}`);
}
const chartHeight = computed(
  () => `${Math.max(rankingData.value.length * 38 + 60, 200)}px`
);
const chartOption = computed(() => {
  const textColor = theme.global.current.value.dark ? "#ffffff" : "#000000";
  const unit =
    props.ranking === "percentage"
      ? "%"
      : resource.value === "cpu"
        ? "Cores"
        : "GB";
  const data = chartData.value;

  return {
    tooltip: { trigger: "axis", axisPointer: { type: "shadow" } },
    grid: {
      top: "2%",
      left: "3%",
      right: "12%",
      bottom: "4%",
      containLabel: true,
    },
    xAxis: {
      type: "value",
      name: unit,
      nameTextStyle: { color: textColor },
      axisLabel: { color: textColor },
      ...(props.ranking === "percentage" ? { max: 100 } : {}),
    },
    yAxis: {
      type: "category",
      data: data.map((item) => {
        const rank = item.rank === null ? "k. A." : `${item.rank}.`;
        return `${item.favorite ? "★ " : ""}${rank} ${item.name}`;
      }),
      axisLabel: {
        interval: 0,
        color: textColor,
        width: 260,
        overflow: "truncate",
      },
    },
    series: [
      {
        name: `Einsparpotenzial (${unit})`,
        type: "bar",
        data: data.map((item) => ({
          value: item.value === null ? null : Number(item.value.toFixed(1)),
          cursor: item.id != null ? "pointer" : "default",
          itemStyle: { color: item.favorite ? "#f9a825" : "#388E3C" },
        })),
        label: { show: true, position: "right", color: textColor },
      },
    ],
  };
});
</script>
