import { flushPromises, RouterLinkStub, shallowMount } from "@vue/test-utils";
import { createPinia } from "pinia";
import { afterEach, describe, expect, test, vi } from "vitest";
import { createVuetify } from "vuetify";

import serverService from "@/api/serverService";
import snapshotService from "@/api/snapshotService";
import AppserviceDetailsServer from "@/components/Appservice/AppserviceDetailsServer.vue";
import AddSnapshot from "@/components/Server/AddSnapshot.vue";
import DeleteRevertSnapshot from "@/components/Server/DeleteRevertSnapshot.vue";
import ServerDetailsBackup from "@/components/Server/ServerDetailsBackup.vue";
import { useAppStore } from "@/stores/app";
import { SystemMode } from "@/types/AppConfig";

vi.mock("@/plugins/router.ts", () => ({ default: { push: vi.fn() } }));

const cardStub = {
  template: "<div><slot name='toolbar-actions' /><slot /></div>",
};
const tableStub = {
  props: ["items"],
  template: "<div><slot name='item.edit' :item='items[0]' /></div>",
};
const vm = (id: number, extra: object = {}) => ({
  id,
  name: `server-${id}`,
  serverKind: "VIRTUAL",
  canEdit: false,
  canManageSnapshots: true,
  locked: false,
  cloud: { cloudType: "VMWARE" },
  ...extra,
});

afterEach(() => vi.restoreAllMocks());

describe("Snapshot-Berechtigung", () => {
  test("ermöglicht Erstellen, Löschen und Zurücksetzen ohne allgemeine Bearbeitungsrechte", () => {
    const wrapper = shallowMount(ServerDetailsBackup, {
      props: {
        selectedServer: vm(1) as never,
        snapshots: [{ name: "snap1" }] as never,
        backups: [],
        loading: [false, false],
      },
      global: {
        plugins: [createPinia(), createVuetify()],
        stubs: { CommonCard: cardStub, VDataTable: tableStub },
      },
    });
    expect(wrapper.findComponent(AddSnapshot).exists()).toBe(true);
    expect(wrapper.findAllComponents(DeleteRevertSnapshot)).toHaveLength(2);
  });

  test.each([
    [{ canManageSnapshots: false }, SystemMode.NORMAL],
    [{ locked: true }, SystemMode.NORMAL],
    [{}, SystemMode.READ_ONLY],
    [{}, SystemMode.FRONTEND_READ_ONLY],
    [{}, SystemMode.LOCKED],
  ])("beachtet fehlende Rechte und Sperren: %o %s", (extra, mode) => {
    const pinia = createPinia();
    useAppStore(pinia).setSystemStatus(mode, "", "");
    const wrapper = shallowMount(ServerDetailsBackup, {
      props: {
        selectedServer: vm(1, extra) as never,
        snapshots: [{ name: "snap1" }] as never,
        backups: [],
        loading: [false, false],
      },
      global: {
        plugins: [pinia, createVuetify()],
        stubs: { CommonCard: cardStub, VDataTable: tableStub },
      },
    });
    expect(wrapper.findComponent(AddSnapshot).exists()).toBe(false);
    expect(wrapper.findAllComponents(DeleteRevertSnapshot)).toHaveLength(0);
  });

  test("Sammelaktion berücksichtigt alle ausgewählten Server, Cloudtypen, Snapshots und Wartungsmodus", async () => {
    const servers = [
      vm(1),
      vm(2, { cloud: { cloudType: "PROXMOX" } }),
      vm(3, { locked: true }),
      vm(4, { cloud: { cloudType: "OTHER" } }),
      vm(5),
    ];
    vi.spyOn(serverService, "getServerById").mockImplementation(
      async (_loading, id) => servers.find((s) => s.id === id) as never
    );
    vi.spyOn(snapshotService, "getSnapshotsByServerId").mockImplementation(
      async (_loading, id) => (id === 5 ? [{} as never] : [])
    );
    const pinia = createPinia();
    const wrapper = shallowMount(AppserviceDetailsServer, {
      props: { selectedAppservice: { id: 1, servers } as never },
      global: {
        plugins: [pinia, createVuetify()],
        stubs: { CommonCard: cardStub, RouterLink: RouterLinkStub },
      },
    });
    await flushPromises();
    const table = wrapper.findComponent({ name: "v-data-table" });
    const snapshotButton = () => wrapper.findComponent(AddSnapshot);
    const select = async (ids: number[]) => {
      table.vm.$emit("update:modelValue", ids);
      await flushPromises();
    };

    await select([1, 2]);
    expect(snapshotButton().props("parentAllSelectedServersEligible")).toBe(
      true
    );
    for (const id of [3, 4, 5]) {
      await select([1, id]);
      expect(snapshotButton().props("parentAllSelectedServersEligible")).toBe(
        false
      );
    }
    await select([1]);
    useAppStore(pinia).setSystemStatus(SystemMode.READ_ONLY, "", "");
    await flushPromises();
    expect(snapshotButton().props("parentAllSelectedServersEligible")).toBe(
      false
    );
  });
});
