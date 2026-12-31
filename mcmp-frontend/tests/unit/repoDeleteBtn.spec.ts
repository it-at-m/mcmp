import { flushPromises, shallowMount } from "@vue/test-utils";
import { afterEach, describe, expect, test, vi } from "vitest";

import jobService from "@/api/jobService";
import repositoryService from "@/api/repositoryService";
import RepoDeleteBtn from "@/components/Paketshop/RepoDeleteBtn.vue";

vi.mock("@/plugins/router.ts", () => ({ default: { push: vi.fn() } }));

const firstRepo = { id: 1, name: "repo-eins", lockStatus: "OPEN" as const };
const repos = [
  firstRepo,
  { id: 2, name: "repo-zwei", lockStatus: "OPEN" as const },
];

const dialogStub = {
  props: ["modelValue", "submitActivated"],
  emits: ["dialogConfirm", "dialogCancel"],
  template: `<div><slot name="activator" :props="{}" /><div v-if="modelValue"><slot /><button class="confirm" :disabled="!submitActivated" @click="$emit('dialogConfirm')">Bestätigen</button></div></div>`,
};
const buttonStub = {
  props: ["disabled"],
  emits: ["click"],
  template: `<button class="open" :disabled="disabled" @click="$emit('click')"><slot /></button>`,
};
const extraSureStub = {
  emits: ["do", "cancel"],
  template: `<button class="extra-sure" @click="$emit('do')">Sicher</button>`,
};

function mountDialog(selection = repos) {
  return shallowMount(RepoDeleteBtn, {
    props: { repositories: selection },
    global: {
      provide: {
        registerOpenDialog: vi.fn(),
        unregisterOpenDialog: vi.fn(),
      },
      stubs: {
        CommonDialog: dialogStub,
        CommonAlert: { template: "<div><slot /></div>" },
        DialogExtraSure: extraSureStub,
        VTooltip: {
          template: '<div><slot name="activator" :props="{}" /></div>',
        },
        VBtn: buttonStub,
      },
    },
  });
}

afterEach(() => vi.restoreAllMocks());

describe("Repository-Abbau", () => {
  test("sperrt die gesamte Auswahl und nennt nur gemountete Repositories", async () => {
    vi.spyOn(repositoryService, "getServersByRepositoryId").mockImplementation(
      async (_loading, id) => (id === 2 ? [{ id: 10 } as never] : [])
    );
    const start = vi.spyOn(jobService, "startRepositoryDeleteJobs");
    const wrapper = mountDialog();
    await wrapper.find(".open").trigger("click");
    await flushPromises();

    expect(wrapper.text()).toContain("Abbau nicht möglich");
    expect(wrapper.text()).toContain("repo-zwei");
    expect(wrapper.find(".confirm").attributes("disabled")).toBeDefined();
    expect(start).not.toHaveBeenCalled();
  });

  test("sperrt den Abbau während der Prüfung und bei einem Fehler", async () => {
    let reject!: (reason: Error) => void;
    vi.spyOn(repositoryService, "getServersByRepositoryId").mockReturnValue(
      new Promise((_resolve, rejectPromise) => {
        reject = rejectPromise;
      })
    );
    const wrapper = mountDialog([firstRepo]);
    await wrapper.find(".open").trigger("click");
    expect(wrapper.find(".confirm").attributes("disabled")).toBeDefined();
    reject(new Error("offline"));
    await flushPromises();
    expect(wrapper.text()).toContain("konnten nicht geprüft werden");
    expect(wrapper.find(".confirm").attributes("disabled")).toBeDefined();
  });

  test("beauftragt ungemountete Repositories gemeinsam", async () => {
    vi.spyOn(repositoryService, "getServersByRepositoryId").mockResolvedValue(
      []
    );
    const start = vi
      .spyOn(jobService, "startRepositoryDeleteJobs")
      .mockResolvedValue();
    const wrapper = mountDialog();
    await wrapper.find(".open").trigger("click");
    await flushPromises();
    await wrapper.find(".confirm").trigger("click");
    await wrapper.find(".extra-sure").trigger("click");
    await flushPromises();
    expect(start).toHaveBeenCalledWith(expect.anything(), [
      "repo-eins",
      "repo-zwei",
    ]);
    expect(wrapper.emitted("deleted")).toHaveLength(1);
  });

  test("zeigt eine erneute Ablehnung des Backends und meldet keinen Erfolg", async () => {
    vi.spyOn(repositoryService, "getServersByRepositoryId").mockResolvedValue(
      []
    );
    vi.spyOn(jobService, "startRepositoryDeleteJobs").mockRejectedValue(
      new Error("repo-eins ist gemountet")
    );
    const wrapper = mountDialog([firstRepo]);
    await wrapper.find(".open").trigger("click");
    await flushPromises();
    await wrapper.find(".confirm").trigger("click");
    await wrapper.find(".extra-sure").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("repo-eins ist gemountet");
    expect(wrapper.find(".confirm").attributes("disabled")).toBeDefined();
    expect(wrapper.emitted("deleted")).toBeUndefined();
  });
});
