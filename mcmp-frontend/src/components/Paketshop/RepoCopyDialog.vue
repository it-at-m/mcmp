<template>
  <common-dialog
    v-model="dialog"
    title="Repository kopieren"
    :icon="mdiContentCopy"
    max-width="600"
    show-actions
    show-change-warning
    :submit-activated="
      isValid && !!source && !loading && nameAvailable === true && !checkingName
    "
    :check-for-enabled-actions="['PAKETSHOP_REPO_COPY']"
    @dialog-cancel="close"
    @dialog-confirm="submit"
  >
    <template #activator="{ props: slotProps }">
      <slot
        name="activator"
        :props="{ ...slotProps, onClick: open }"
      >
        <v-btn
          v-bind="slotProps"
          flat
          @click="open"
        >
          Kopieren
        </v-btn>
      </slot>
    </template>

    <v-form
      ref="form"
      v-model="isValid"
    >
      <v-select
        v-if="props.sourceOptions"
        v-model="source"
        :items="copyableSourceOptions"
        item-title="name"
        return-object
        label="Kopieren von*"
        variant="outlined"
        rounded
        :rules="[
          (v: Repository | null) =>
            !!v || 'Es muss ein Repository ausgewählt werden.',
        ]"
      />
      <repo-autocomplete-field
        v-else
        v-model="source"
        label="Kopieren von*"
        editable-only
      />

      <v-text-field
        v-model="name"
        label="Name des neuen Repositories*"
        hint='Muss auf "-test" oder "-prod" enden'
        persistent-hint
        variant="outlined"
        rounded
        clearable
        :rules="copyNameRules"
      />
    </v-form>
  </common-dialog>
</template>

<script setup lang="ts">
import type Repository from "@/types/Repository";

import { mdiContentCopy } from "@mdi/js";
import { computed, inject, ref, watch } from "vue";

import jobService from "@/api/jobService";
import resourceNameAvailabilityService from "@/api/resourceNameAvailabilityService.ts";
import CommonDialog from "@/components/common/CommonDialog.vue";
import RepoAutocompleteField from "@/components/Paketshop/RepoAutocompleteField.vue";
import { useRepoRules } from "@/composables/repoRules.ts";

const props = defineProps<{
  /** Restricts the source to these repositories (e.g. those of an appservice); otherwise all visible repositories can be searched. */
  sourceOptions?: Repository[];
}>();

const emit = defineEmits<(e: "order-done") => void>();

const registerOpenDialog = inject<() => void>("registerOpenDialog");
const unregisterOpenDialog = inject<() => void>("unregisterOpenDialog");

const { newRepoNameRules } = useRepoRules();

const dialog = ref(false);
const loading = ref(false);
const isValid = ref(false);
const form = ref<HTMLFormElement>();
const source = ref<Repository | null>(null);
const name = ref("");
const nameAvailable = ref<boolean | null>(null);
const checkingName = ref(false);
const requestLoading = ref(false);
const nameAvailabilityError = ref("");
let nameCheckTimeout: ReturnType<typeof setTimeout> | null = null;
let nameCheckSequence = 0;

const repositoryAvailabilityRule = () => {
  if (nameAvailabilityError.value) return nameAvailabilityError.value;
  return (
    nameAvailable.value !== false ||
    "Dieses Repository existiert bereits oder ist bereits zur Erstellung vorgemerkt."
  );
};

const copyNameRules = computed(() => [
  ...newRepoNameRules,
  (value: string | null | undefined) =>
    !source.value ||
    value?.trim() !== source.value.name ||
    "Der Name muss sich vom Quell-Repository unterscheiden.",
  repositoryAvailabilityRule,
]);

watch([name, () => source.value?.name], ([newName, sourceName]) => {
  if (nameCheckTimeout) clearTimeout(nameCheckTimeout);
  const sequence = ++nameCheckSequence;
  nameAvailable.value = null;
  nameAvailabilityError.value = "";

  const trimmedName = newName.trim();
  const locallyValid =
    /^[A-Za-z0-9._/!-]+$/.test(trimmedName) &&
    /-(test|prod)$/.test(trimmedName);
  if (!sourceName || !locallyValid || trimmedName === sourceName) {
    checkingName.value = false;
    void form.value?.validate();
    return;
  }

  checkingName.value = true;
  nameCheckTimeout = setTimeout(async () => {
    try {
      const availability =
        await resourceNameAvailabilityService.isRepositoryNameAvailable(
          requestLoading,
          trimmedName,
          undefined,
          sourceName
        );
      if (sequence === nameCheckSequence) {
        nameAvailable.value = availability.available;
        nameAvailabilityError.value = availability.message ?? "";
      }
    } catch {
      if (sequence === nameCheckSequence) {
        nameAvailable.value = false;
        nameAvailabilityError.value =
          "Die Namensverfügbarkeit konnte nicht geprüft werden.";
      }
    } finally {
      if (sequence === nameCheckSequence) {
        checkingName.value = false;
        void form.value?.validate();
      }
    }
  }, 400);
});

// the backend only allows copying unlocked repositories the user can edit
const copyableSourceOptions = computed(() =>
  (props.sourceOptions ?? []).filter(
    (r) => r.lockStatus !== "LOCKED" && r.canEdit
  )
);

function open() {
  if (nameCheckTimeout) clearTimeout(nameCheckTimeout);
  nameCheckSequence++;
  checkingName.value = false;
  nameAvailable.value = null;
  nameAvailabilityError.value = "";
  source.value = null;
  name.value = "";
  dialog.value = true;
  registerOpenDialog?.();
}

function close() {
  dialog.value = false;
  unregisterOpenDialog?.();
}

function submit() {
  if (!source.value || nameAvailable.value !== true || checkingName.value)
    return;
  jobService
    .startJob(loading, "PAKETSHOP_REPO_COPY", -1, {
      name: name.value.trim(),
      "copy-from": source.value.name,
    })
    .then(() => {
      emit("order-done");
      close();
    });
}
</script>
