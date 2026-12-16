import { mdiPineTree, mdiPineTreeFire } from "@mdi/js";
import { mount } from "@vue/test-utils";
import { describe, expect, test } from "vitest";

import AppServiceDetailsGreenIT from "@/components/Appservice/AppServiceDetailsGreenIT.vue";
import Appservice from "@/types/Appservice";
import { EnvironmentType } from "@/types/EnvironmentType";

const iconStub = {
  name: "VIcon",
  props: { icon: String, color: String },
  template: "<span />",
};

function mountDetails(cpuSavings: number, ramSavings: number) {
  const service = new Appservice(
    1,
    "Test",
    "",
    "",
    "",
    EnvironmentType.P,
    "",
    "",
    "",
    "",
    0,
    "",
    "",
    false,
    [
      {
        id: 1,
        name: "Server",
        powerState: "poweredOn",
        numCpu: 1000,
        numCpuRecommended: 1000 - cpuSavings * 10,
        memoryMb: 1000,
        memoryMbRecommended: 1000 - ramSavings * 10,
      },
    ]
  );

  return mount(AppServiceDetailsGreenIT, {
    props: { selectedAppservice: service },
    global: {
      stubs: {
        CommonCard: {
          template: '<div><slot name="append-title" /><slot /></div>',
        },
        VTooltip: {
          template: '<div><slot name="activator" :props="{}" /><slot /></div>',
        },
        VIcon: iconStub,
        VRow: { template: "<div><slot /></div>" },
        VCol: { template: "<div><slot /></div>" },
      },
    },
  });
}

describe("Green-IT Effizienzsymbole", () => {
  test.each([
    [0, "green", mdiPineTree],
    [15, "green", mdiPineTree],
    [15.1, "orange", mdiPineTreeFire],
    [20, "orange", mdiPineTreeFire],
    [20.1, "red", mdiPineTreeFire],
  ])(
    "zeigt bei %s%% die Farbe %s und das passende Symbol",
    (percentage, color, icon) => {
      const wrapper = mountDetails(percentage, percentage);
      const efficiencyIcons = wrapper
        .findAllComponents(iconStub)
        .filter((component) => component.props("color"));

      expect(efficiencyIcons).toHaveLength(3);
      for (const component of efficiencyIcons) {
        expect(component.props("color")).toBe(color);
        expect(component.props("icon")).toBe(icon);
      }
    }
  );

  test("bewertet CPU und RAM separat und verwendet den höheren Wert für das Gesamtsymbol", () => {
    const wrapper = mountDetails(10, 25);
    const icons = wrapper
      .findAllComponents(iconStub)
      .filter((component) => component.props("color"));

    expect(
      icons.map((component) => [
        component.props("color"),
        component.props("icon"),
      ])
    ).toEqual([
      ["red", mdiPineTreeFire],
      ["green", mdiPineTree],
      ["red", mdiPineTreeFire],
    ]);
    expect(wrapper.text()).toContain("10.0%");
    expect(wrapper.text()).toContain("25.0%");
  });
});
