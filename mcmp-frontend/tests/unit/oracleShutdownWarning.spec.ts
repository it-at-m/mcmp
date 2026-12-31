import { flushPromises, RouterLinkStub, shallowMount } from "@vue/test-utils";
import { createPinia } from "pinia";
import { describe, expect, test, vi } from "vitest";
import { createVuetify } from "vuetify";

import serverService from "@/api/serverService";
import snapshotService from "@/api/snapshotService";
import AppserviceDetailsServer from "@/components/Appservice/AppserviceDetailsServer.vue";
import CommonAlert from "@/components/common/CommonAlert.vue";
import CommonDialog from "@/components/common/CommonDialog.vue";
import DialogExtraSure from "@/components/common/dialogExtraSure.vue";
import ActionButton from "@/components/Server/ActionButtons/ActionButton.vue";
import SelectedServerActionsAndStatus from "@/components/Server/SelectedServerActionsAndStatus.vue";
import { oracleBackupWarning } from "@/util/oracleBackupWarning";

vi.mock("@/plugins/router.ts", () => ({ default: { push: vi.fn() } }));

const server = (id: number, dbOracle: boolean, roleWindows = false) => ({
  id,
  name: `server-${id}`,
  dbOracle,
  canEdit: true,
  powerState: "poweredOn",
  managed: true,
  roleLinux: !roleWindows,
  roleWindows,
  cloud: { cloudType: "VMWARE" },
  activeGreenItJobs: [],
});

const plugins = () => [createPinia(), createVuetify()];
const slotStub = {
  template:
    "<div><slot /><slot name='actions' /><slot name='toolbar-actions' /></div>",
};

describe("Oracle-Vollsicherung beim Serverstopp", () => {
  test.each([
    [false, false],
    [true, false],
    [false, true],
    [true, true],
  ])("Einzelstopp: Oracle=%s, Windows=%s", (dbOracle, windows) => {
    const wrapper = shallowMount(SelectedServerActionsAndStatus, {
      props: {
        selectedServer: server(1, dbOracle, windows) as never,
        loadingServerDetails: false,
      },
      global: { plugins: plugins(), stubs: { DetailPageHeader: slotStub } },
    });
    const stopButton = wrapper
      .findAllComponents(ActionButton)
      .find((button) => button.props("jobToCall") === "STOP_SERVER");
    expect(stopButton).toBeDefined();
    expect(stopButton?.props("confirmDialogWarning")).toBe(
      dbOracle ? oracleBackupWarning : undefined
    );
    expect(stopButton?.props("confirmTextAtBottom")).toBe(true);
    for (const button of wrapper.findAllComponents(ActionButton)) {
      if (button.props("jobToCall") !== "STOP_SERVER") {
        expect(button.props("confirmDialogWarning")).toBeUndefined();
      }
    }
  });

  test("Sammelstopp berücksichtigt nur ausgewählte Server und vollständig geladene Daten", async () => {
    const allServers = [server(1, false), server(2, true)];
    vi.spyOn(serverService, "getServerById").mockImplementation(
      async (_loading, id) => allServers.find((s) => s.id === id) as never
    );
    vi.spyOn(snapshotService, "getSnapshotsByServerId").mockResolvedValue([]);
    const wrapper = shallowMount(AppserviceDetailsServer, {
      props: { selectedAppservice: { id: 1, servers: allServers } as never },
      global: {
        plugins: plugins(),
        stubs: { CommonCard: slotStub, RouterLink: RouterLinkStub },
      },
    });
    await flushPromises();
    const table = wrapper.findComponent({ name: "v-data-table" });
    const stopButton = () =>
      wrapper
        .findAllComponents(ActionButton)
        .find((button) => button.props("jobToCall") === "STOP_SERVER");

    expect(stopButton()).toBeDefined();
    table.vm.$emit("update:modelValue", [1]);
    await flushPromises();
    expect(stopButton()?.props("confirmDialogWarning")).toBeUndefined();
    expect(stopButton()?.props("parentAllSelectedServersEligible")).toBe(true);

    table.vm.$emit("update:modelValue", [1, 2]);
    await flushPromises();
    expect(stopButton()?.props("confirmDialogWarning")).toBe(
      oracleBackupWarning
    );

    table.vm.$emit("update:modelValue", [1]);
    await flushPromises();
    expect(stopButton()?.props("confirmDialogWarning")).toBeUndefined();

    table.vm.$emit("update:modelValue", [1, 3]);
    await flushPromises();
    expect(stopButton()?.props("parentAllSelectedServersEligible")).toBe(false);
    expect(stopButton()?.props("tooltip")).toBe(
      "Serverdaten konnten nicht geladen werden."
    );
    vi.restoreAllMocks();
  });

  test("zeigt die Warnung im ersten und im abschließenden Dialog", async () => {
    const wrapper = shallowMount(ActionButton, {
      props: {
        icon: "delete",
        tooltip: "Server stoppen",
        server: server(1, true) as never,
        jobToCall: "STOP_SERVER",
        showConfirmDialog: true,
        useExtraSureDialog: true,
        confirmDialogWarning: oracleBackupWarning,
        confirmTextAtBottom: true,
      },
      global: {
        provide: { registerOpenDialog: vi.fn(), unregisterOpenDialog: vi.fn() },
        stubs: {
          CommonDialog: {
            ...slotStub,
            name: "CommonDialog",
            props: ["changeWarningAdditionalHint"],
          },
          CommonAlert: slotStub,
        },
      },
    });
    expect(
      wrapper
        .findComponent({ name: "CommonDialog" })
        .props("changeWarningAdditionalHint")
    ).toBe(oracleBackupWarning);
    expect(wrapper.text().endsWith("Wollen sie die Aktion ausführen?")).toBe(
      true
    );
    wrapper.findComponent({ name: "CommonDialog" }).vm.$emit("dialog-confirm");
    await flushPromises();
    expect(wrapper.findComponent(DialogExtraSure).props("warning")).toBe(
      oracleBackupWarning
    );

    const confirmation = shallowMount(DialogExtraSure, {
      props: {
        title: "Server stoppen",
        text: "Bestätigen",
        checkboxText: "Sicher",
        icon: "delete",
        warning: oracleBackupWarning,
        textAtBottom: true,
      },
      global: {
        stubs: { CommonDialog: slotStub, CommonAlert: false, VAlert: slotStub },
      },
    });
    expect(confirmation.text()).toContain(oracleBackupWarning);
    expect(confirmation.text()).toContain(
      "Bei dieser Aktion wird ein Change in ServiceNow erstellt."
    );
    expect(confirmation.text().indexOf(oracleBackupWarning)).toBeLessThan(
      confirmation.text().indexOf("Bestätigen")
    );
  });

  test("fasst Change- und Oracle-Hinweis nur bei Oracle als Aufzählung zusammen", async () => {
    const wrapper = shallowMount(CommonAlert, {
      props: { isSnowChange: true },
      global: { stubs: { VAlert: slotStub } },
    });
    expect(wrapper.text()).toContain(
      "Bei dieser Aktion wird ein Change in ServiceNow erstellt."
    );
    expect(wrapper.text()).not.toContain(oracleBackupWarning);
    expect(wrapper.findAll("li")).toHaveLength(0);

    await wrapper.setProps({ snowChangeAdditionalHint: oracleBackupWarning });
    expect(wrapper.findAll("li").map((item) => item.text())).toEqual([
      "Bei dieser Aktion wird ein Change in ServiceNow erstellt.",
      oracleBackupWarning,
    ]);
  });

  test("übergibt den zusätzlichen Hinweis an die Change-Hinweisbox", () => {
    const wrapper = shallowMount(CommonDialog, {
      props: {
        modelValue: false,
        submitActivated: true,
        showChangeWarning: true,
        changeWarningAdditionalHint: oracleBackupWarning,
      },
      global: {
        stubs: { VDialog: slotStub, VCard: slotStub, VCardText: slotStub },
      },
    });
    const alert = wrapper.findComponent(CommonAlert);
    expect(alert.props("isSnowChange")).toBe(true);
    expect(alert.props("snowChangeAdditionalHint")).toBe(oracleBackupWarning);
  });
});
