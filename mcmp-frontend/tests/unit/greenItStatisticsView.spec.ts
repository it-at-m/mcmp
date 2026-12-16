import { flushPromises, shallowMount } from "@vue/test-utils";
import { describe, expect, test, vi } from "vitest";

import appserviceService from "@/api/appserviceService";
import GreenItRankingChart from "@/components/Appservice/GreenItRankingChart.vue";
import GreenItStatisticsView from "@/views/GreenItStatisticsView.vue";

vi.mock("@/api/appserviceService", () => ({
  default: { getGreenItStatistics: vi.fn() },
}));

describe("Green-IT Vergleich", () => {
  test("zeigt ausschließlich ausgeschaltete Services im dritten Ranking", async () => {
    const mixed = {
      name: "Gemischt",
      favorite: true,
      onlyPoweredOff: false,
      totalCpu: 10,
      totalRamMb: 1024,
      savedCpu: 5,
      savedRamMb: 512,
    };
    const poweredOff = {
      ...mixed,
      name: "Ausgeschaltet",
      onlyPoweredOff: true,
    };
    vi.mocked(appserviceService.getGreenItStatistics).mockResolvedValue([
      mixed,
      poweredOff,
    ]);

    const wrapper = shallowMount(GreenItStatisticsView, {
      global: {
        stubs: { VContainer: { template: "<div><slot /></div>" } },
      },
    });
    await flushPromises();
    const charts = wrapper.findAllComponents(GreenItRankingChart);
    expect(charts).toHaveLength(3);
    expect(charts[0].props("ranking")).toBe("absolute");
    expect(charts[0].props("statistics")).toEqual([mixed]);
    expect(charts[1].props("ranking")).toBe("percentage");
    expect(charts[1].props("statistics")).toEqual([mixed]);
    expect(charts[2].props("ranking")).toBe("absolute");
    expect(charts[2].props("statistics")).toEqual([poweredOff]);
    expect(charts[2].props("includeZero")).toBe(true);
  });
});
