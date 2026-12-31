<template>
  <common-dialog
    :model-value="dialog"
    :title="title"
    :icon="mdiDelete"
    max-width="600"
    show-actions
    :submit-activated="canConfirm"
    show-change-warning
    :check-for-enabled-actions="['PAKETSHOP_REPO_DELETE']"
    @dialog-confirm="onDialogConfirm"
    @dialog-cancel="onDialogCancel"
  >
    <template #activator="{ props: activatorProps }">
      <v-tooltip
        :text="tooltipText"
        location="bottom"
      >
        <template #activator="{ props: tooltipProps }">
          <span
            v-bind="tooltipProps"
            style="display: inline-flex"
          >
            <v-btn
              v-bind="activatorProps"
              :disabled="loading || isDisabled"
              color="btn_red"
              :loading="loading"
              class="material-action-btn"
              variant="flat"
              icon
              size="small"
              :aria-label="title"
              @click="openDialog"
            >
              <v-icon
                :icon="mdiDelete"
                size="x-large"
              />
            </v-btn>
          </span>
        </template>
      </v-tooltip>
    </template>

    <common-alert color="accent">
      <div class="confirm-entity-label">
        {{
          selectedRepositories.length > 1
            ? "Ausgewählte Repositories:"
            : "Ausgewähltes Repository:"
        }}
      </div>
      <div
        v-for="repo in selectedRepositories"
        :key="repo.id"
        class="confirm-entity-name"
      >
        {{ repo.name }}
      </div>
    </common-alert>
    <br />
    <common-alert
      v-if="submitError"
      color="error"
    >
      {{ submitError }}
    </common-alert>
    <common-alert
      v-else-if="mountedRepositories.length"
      color="error"
    >
      Abbau nicht möglich, solange das Repo an einem oder mehreren Servern
      gemountet ist:
      <div
        v-for="repo in mountedRepositories"
        :key="repo.id"
      >
        {{ repo.name }}
      </div>
    </common-alert>
    <common-alert
      v-else-if="mountCheckFailed"
      color="error"
    >
      Die Serverzuordnungen konnten nicht geprüft werden. Ein Abbau ist nicht
      möglich.
    </common-alert>
    <div v-else-if="checkingMounts">Serverzuordnungen werden geprüft …</div>
    {{ questionText }}
  </common-dialog>

  <dialog-extra-sure
    v-if="extraSureDialog"
    v-model="extraSureDialog"
    :title="title"
    :text="questionText"
    :checkbox-text="
      selectedRepositories.length > 1
        ? 'Ich bin mir sicher, dass ich die ausgewählten Repositories löschen möchte.'
        : 'Ich bin mir sicher, dass ich dieses Repository löschen möchte.'
    "
    :icon="mdiDelete"
    @do="onExtraSureDialogConfirm"
    @cancel="onDialogCancel"
  />
</template>

<script setup lang="ts">
import type { RepositoryLockStatus } from "@/types/Repository";

import { mdiDelete } from "@mdi/js";
import { computed, inject, ref } from "vue";

import jobService from "@/api/jobService";
import repositoryService from "@/api/repositoryService";
import CommonAlert from "@/components/common/CommonAlert.vue";
import CommonDialog from "@/components/common/CommonDialog.vue";
import DialogExtraSure from "@/components/common/dialogExtraSure.vue";

interface DeletableRepository {
  id: number;
  name: string;
  lockStatus: RepositoryLockStatus;
}

const props = withDefaults(
  defineProps<{
    repositories: DeletableRepository[];
    disabled?: boolean;
    disabledTooltip?: string;
  }>(),
  {
    disabled: false,
    disabledTooltip: "",
  }
);

const emit = defineEmits<(e: "deleted") => void>();

const registerOpenDialog = inject<() => void>("registerOpenDialog");
const unregisterOpenDialog = inject<() => void>("unregisterOpenDialog");

const loading = ref(false);
const dialog = ref(false);
const extraSureDialog = ref(false);
const selectedRepositories = ref<DeletableRepository[]>([]);
const mountedRepositories = ref<DeletableRepository[]>([]);
const checkingMounts = ref(false);
const mountCheckFailed = ref(false);
const submitError = ref("");
let checkId = 0;

const canConfirm = computed(
  () =>
    selectedRepositories.value.length > 0 &&
    !checkingMounts.value &&
    !mountCheckFailed.value &&
    !submitError.value &&
    mountedRepositories.value.length === 0 &&
    !loading.value
);

const title = computed(() =>
  (dialog.value || extraSureDialog.value
    ? selectedRepositories.value.length
    : props.repositories.length) > 1
    ? "Repositories löschen"
    : "Repository löschen"
);
const questionText = computed(() =>
  selectedRepositories.value.length > 1
    ? `Wollen Sie die ${selectedRepositories.value.length} ausgewählten Repositories wirklich löschen?`
    : "Wollen Sie dieses Repository wirklich löschen?"
);

const disableReason = computed(() => {
  if (props.disabled) return props.disabledTooltip;
  if (props.repositories.length === 0) return "Keine Repositories ausgewählt.";
  if (props.repositories.some((r) => r.lockStatus === "LOCKED"))
    return "Gesperrte Repositories können nicht gelöscht werden.";
  return "";
});
const isDisabled = computed(() => !!disableReason.value);
const tooltipText = computed(() => disableReason.value || title.value);

async function openDialog() {
  if (isDisabled.value) return;
  const currentCheck = ++checkId;
  selectedRepositories.value = [...props.repositories];
  mountedRepositories.value = [];
  mountCheckFailed.value = false;
  submitError.value = "";
  checkingMounts.value = true;
  dialog.value = true;
  registerOpenDialog?.();
  try {
    const results = await Promise.all(
      selectedRepositories.value.map(async (repo) => ({
        repo,
        servers: await repositoryService.getServersByRepositoryId(
          ref(false),
          repo.id
        ),
      }))
    );
    if (currentCheck === checkId) {
      mountedRepositories.value = results
        .filter(({ servers }) => servers.length > 0)
        .map(({ repo }) => repo);
    }
  } catch {
    if (currentCheck === checkId) mountCheckFailed.value = true;
  } finally {
    if (currentCheck === checkId) checkingMounts.value = false;
  }
}

function onDialogConfirm() {
  if (!canConfirm.value) return;
  dialog.value = false;
  extraSureDialog.value = true;
}

function onExtraSureDialogConfirm() {
  if (!canConfirm.value) return;
  extraSureDialog.value = false;
  void makeJobCalls();
}

function onDialogCancel() {
  checkId++;
  dialog.value = false;
  extraSureDialog.value = false;
  unregisterOpenDialog?.();
}

async function makeJobCalls() {
  try {
    await jobService.startRepositoryDeleteJobs(
      loading,
      selectedRepositories.value.map((repo) => repo.name)
    );
    unregisterOpenDialog?.();
    emit("deleted");
  } catch (error) {
    submitError.value =
      error instanceof Error
        ? error.message
        : "Der Abbau konnte nicht beauftragt werden.";
    dialog.value = true;
  }
}
</script>
