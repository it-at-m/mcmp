import { shallowMount } from "@vue/test-utils";
import { describe, expect, test, vi } from "vitest";

import CommonAlert from "@/components/common/CommonAlert.vue";
import CommonDialog from "@/components/common/CommonDialog.vue";
import LoadbalancerOrder from "@/components/Loadbalancer/LoadbalancerOrder.vue";
import OpenshiftNamespaceOrder from "@/components/Openshift/OpenshiftNamespaceOrder.vue";
import { delayedImportWarning } from "@/util/delayedImportWarning";

vi.mock("@/plugins/router.ts", () => ({ default: { push: vi.fn() } }));

describe("Hinweis zum verzögerten MCMP-Import", () => {
  test.each([
    ["OpenShift Namespace", OpenshiftNamespaceOrder],
    ["Loadbalancer", LoadbalancerOrder],
  ])(
    "%s übergibt den Hinweis unabhängig vom Appservice",
    async (_, component) => {
      const wrapper = shallowMount(component, {
        global: {
          provide: {
            registerOpenDialog: vi.fn(),
            unregisterOpenDialog: vi.fn(),
          },
        },
      });
      const dialog = wrapper.findComponent(CommonDialog);

      expect(dialog.props("showChangeWarning")).toBe(true);
      expect(dialog.props("changeWarningAdditionalHint")).toBe(
        delayedImportWarning
      );

      await wrapper.setProps({ appservice: { id: null } as never });
      expect(dialog.props("changeWarningAdditionalHint")).toBe(
        delayedImportWarning
      );
    }
  );

  test("zeigt Change- und Importhinweis gemeinsam an", () => {
    const wrapper = shallowMount(CommonAlert, {
      props: {
        isSnowChange: true,
        snowChangeAdditionalHint: delayedImportWarning,
      },
      global: { stubs: { VAlert: { template: "<div><slot /></div>" } } },
    });

    expect(wrapper.findAll("li").map((item) => item.text())).toEqual([
      "Bei dieser Aktion wird ein Change in ServiceNow erstellt.",
      "Das bestellte Element ist nicht sofort in der MCMP sichtbar, aber nach dem Joblauf effektiv verwendbar. Der Import in die MCMP findet systembedingt verzögert statt.",
    ]);
  });
});
