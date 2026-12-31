import { mount } from "@vue/test-utils";
import { describe, expect, test, vi } from "vitest";
import { nextTick, ref } from "vue";

import GreenItRankingChart from "@/components/Appservice/GreenItRankingChart.vue";

const routerPush = vi.hoisted(() => vi.fn());

vi.mock("vue-router", () => ({ useRouter: () => ({ push: routerPush }) }));
vi.mock("vuetify", () => ({
  useTheme: () => ({ global: { current: ref({ dark: false }) } }),
}));
vi.mock("vue-echarts", () => ({
  default: {
    name: "ChartStub",
    props: { option: Object },
    emits: ["click"],
    template: "<div />",
  },
}));

const selectStub = {
  name: "VSelect",
  props: { modelValue: Number, items: Array },
  emits: ["update:modelValue"],
  template: "<div />",
};

describe("Green-IT Ranking-Diagramm", () => {
  test("begrenzt jedes Diagramm unabhängig und bietet höchstens 50 Zeilen", async () => {
    const statistics = Array.from({ length: 60 }, (_, index) => ({
      name: `Service ${index}`,
      favorite: false,
      onlyPoweredOff: false,
      totalCpu: 100,
      savedCpu: index + 1,
      totalRamMb: 1024,
      savedRamMb: 512,
    }));
    const mountChart = () =>
      mount(GreenItRankingChart, {
        props: {
          title: "Test",
          statistics,
          ranking: "absolute",
          loading: false,
        },
        global: {
          stubs: {
            CommonCard: { template: "<div><slot /></div>" },
            VBtnToggle: { template: "<div><slot /></div>" },
            VBtn: true,
            VSelect: selectStub,
          },
        },
      });
    const first = mountChart();
    const second = mountChart();
    const select = first.findComponent(selectStub);
    const chart = first.findComponent({ name: "ChartStub" });
    expect(select.props("modelValue")).toBe(10);
    expect(
      select.props("items").map((item: { value: number }) => item.value)
    ).toEqual([10, 20, 50]);
    expect(chart.props("option").series[0].data).toHaveLength(10);
    select.vm.$emit("update:modelValue", 50);
    await nextTick();
    expect(chart.props("option").series[0].data).toHaveLength(50);
    expect(
      second.findComponent({ name: "ChartStub" }).props("option").series[0].data
    ).toHaveLength(10);
  });

  test("kennzeichnet Favoriten oberhalb der Topliste und zeigt den tatsächlichen Rang", () => {
    const statistics = [
      {
        name: "Top",
        favorite: false,
        onlyPoweredOff: false,
        totalCpu: 10,
        savedCpu: 8,
        totalRamMb: 0,
        savedRamMb: 0,
      },
      {
        name: "Favorit",
        favorite: true,
        onlyPoweredOff: false,
        totalCpu: 10,
        savedCpu: 2,
        totalRamMb: 0,
        savedRamMb: 0,
      },
    ];
    const wrapper = mount(GreenItRankingChart, {
      props: { title: "Test", statistics, ranking: "absolute", loading: false },
      global: {
        stubs: {
          CommonCard: { template: "<div><slot /></div>" },
          VBtnToggle: { template: "<div><slot /></div>" },
          VBtn: true,
          VSelect: selectStub,
        },
      },
    });
    const option = wrapper.findComponent({ name: "ChartStub" }).props("option");
    expect(option.yAxis.data).toEqual(["1. Top", "★ 2. Favorit"]);
    expect(
      option.series[0].data.map((item: { value: number }) => item.value)
    ).toEqual([8, 2]);
    expect(option.series[0].data[1].itemStyle.color).toBe("#f9a825");
  });

  test("verlinkt nur berechtigte Balken und ordnet auch gleiche Namen korrekt zu", () => {
    routerPush.mockClear();
    const statistics = [
      {
        name: "Gleich",
        favorite: false,
        onlyPoweredOff: false,
        totalCpu: 10,
        savedCpu: 8,
        totalRamMb: 0,
        savedRamMb: 0,
      },
      {
        id: 42,
        name: "Gleich",
        favorite: true,
        onlyPoweredOff: false,
        totalCpu: 10,
        savedCpu: 2,
        totalRamMb: 0,
        savedRamMb: 0,
      },
    ];
    const wrapper = mount(GreenItRankingChart, {
      props: { title: "Test", statistics, ranking: "absolute", loading: false },
      global: {
        stubs: {
          CommonCard: { template: "<div><slot /></div>" },
          VBtnToggle: { template: "<div><slot /></div>" },
          VBtn: true,
          VSelect: selectStub,
        },
      },
    });
    const chart = wrapper.findComponent({ name: "ChartStub" });
    const click = (dataIndex: number, componentType = "series") =>
      chart.vm.$emit("click", { componentType, seriesType: "bar", dataIndex });
    click(0);
    click(-1);
    click(1, "yAxis");
    expect(routerPush).not.toHaveBeenCalled();
    click(1);
    expect(routerPush).toHaveBeenCalledExactlyOnceWith("/appservice/42");
  });
});
