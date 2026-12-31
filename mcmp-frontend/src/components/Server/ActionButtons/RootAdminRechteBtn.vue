<template>
  <v-tooltip
    :text="tooltip"
    location="bottom"
  >
    <template #activator="{ props: tooltipProps }">
      <span v-bind="tooltipProps">
        <v-btn
          :disabled="disabled || loading"
          :color="color"
          :loading="loading"
          class="material-action-btn"
          variant="flat"
          icon
          size="small"
          :aria-label="tooltip"
          @click="onBtnClick"
        >
          <v-icon
            :icon="icon"
            size="x-large"
            class="InnerIcon"
          />
        </v-btn>
      </span>
    </template>
  </v-tooltip>
  <common-dialog
    :model-value="dialog"
    :title="confirmDialogTitle"
    :icon="icon"
    max-width="600"
    show-actions
    :submit-activated="validated"
    show-change-warning
    :check-for-enabled-actions="jobToCall ? [jobToCall] : undefined"
    @dialog-confirm="onDialogConfirm"
    @dialog-cancel="onDialogCancel"
  >
    <common-alert
      v-if="server || (isBatchOperation && selectedServerIds?.length)"
      color="accent"
    >
      <div
        v-if="server"
        class="confirm-entity-label"
      >
        Ausgewählter Server:
      </div>
      <div
        v-if="server"
        class="confirm-entity-name"
      >
        {{ server.name }}
      </div>

      <div
        v-if="isBatchOperation"
        class="confirm-entity-label"
      >
        Ausgewählte Server:
      </div>
      <div
        v-if="isBatchOperation"
        class="confirm-entity-name"
      >
        {{ selectedServerIds?.length }} Server
      </div>

      <div
        v-if="isBatchOperation && selectedServers && selectedServers.length"
        class="mt-2"
      >
        <ul class="pl-4">
          <li
            v-for="s in selectedServers.filter((x) =>
              selectedServerIds?.includes(x.id)
            )"
            :key="s.id"
          >
            {{ s.name }}
          </li>
        </ul>
      </div>
    </common-alert>

    <br />
    {{ confirmDialogText || "Wollen Sie die Aktion ausführen?" }}

    <v-form ref="form">
      <v-checkbox
        v-model="isOtherUser"
        label="Für einen anderen Nutzer bestellen"
        @input="tryValidation"
      />
      <v-text-field
        v-if="isOtherUser"
        v-model="otherUsername"
        label="Benutzername"
        placeholder="max.mustermann"
        variant="outlined"
        :rules="[
          rules.notEmptyRule('Benutzername ist erforderlich'),
          rules.regexRule(
            /^[a-zA-Z0-9][a-zA-Z0-9-_.]*$/,
            'Benutzername muss alphanumerisch sein und darf nur - _ oder . enthalten'
          ),
        ]"
        @input="tryValidation"
      ></v-text-field>

      <!-- Textbox / Hinweisbox bei Windows und anderem Benutzer -->
      <common-alert
        v-if="isOtherUser && isWindowsSystem"
        color="info"
        class="mt-2"
      >
        Hinweis: .admin Accounts werden nicht unterstützt.
      </common-alert>
    </v-form>

    <!-- Link Section -->
    <div
      v-if="confirmDialogLink"
      class="link-section"
    >
      <v-divider class="mb-4" />
      <a
        :href="confirmDialogLink"
        target="_blank"
        class="info-link"
      >
        <v-icon
          :icon="mdiOpenInNew"
          size="16"
          class="mr-2"
        />
        {{ confirmDialogLinkText || "Weitere Hinweise hier" }}
      </a>
    </div>

    <!-- Date Input (hidden for now) -->
    <div
      v-if="false"
      class="date-section"
    >
      <v-divider class="mb-4" />
      <v-date-input
        v-model="rootUntilDate"
        label="Root bis (optional)"
        :min="
          new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString().split('T')[0]
        "
        :max="
          new Date(Date.now() + 7 * 24 * 60 * 60 * 1000)
            .toISOString()
            .split('T')[0]
        "
        class="mt-4"
        clearable
        landscape
        :display-format="
          (date: any) =>
            date.toLocaleDateString('de-DE', {
              year: 'numeric',
              month: '2-digit',
              day: '2-digit',
            })
        "
      />
    </div>
  </common-dialog>
</template>

<script setup lang="ts">
import { mdiOpenInNew } from "@mdi/js";
import { computed, inject, ref } from "vue";

import jobService from "@/api/jobService";
import CommonAlert from "@/components/common/CommonAlert.vue";
import CommonDialog from "@/components/common/CommonDialog.vue";
import { useRules } from "@/composables/rules.ts";
import Server from "@/types/Server";

const props = defineProps<{
  color?: string;
  icon: string;
  disabled?: boolean;
  tooltip: string;
  server?: Server;
  selectedServerIds?: number[];
  selectedServers?: Server[];
  jobToCall?: string;
  showConfirmDialog?: boolean;
  confirmDialogTitle?: string;
  confirmDialogText?: string;
  confirmDialogLink?: string;
  confirmDialogLinkText?: string;
  isBatchOperation?: boolean;
}>();

const emit = defineEmits<(e: "change") => void>();

const registerOpenDialog = inject<() => void>("registerOpenDialog");
const unregisterOpenDialog = inject<() => void>("unregisterOpenDialog");

const loading = ref(false);
const dialog = ref(false);
const rootUntilDate = ref<string | null>(null);
const isOtherUser = ref(false);
const otherUsername = ref("");
const form = ref<HTMLFormElement>();
const validated = ref(true);
const rules = useRules();

const isWindowsSystem = computed(() => {
  if (props.server) {
    return (props.server.os || "").toLowerCase().includes("windows");
  }
  if (props.jobToCall) {
    return props.jobToCall.toUpperCase().includes("WINDOWS");
  }
  if (props.isBatchOperation && props.selectedServers?.length) {
    const ids = props.selectedServerIds ?? [];
    return props.selectedServers.some(
      (s) =>
        (!ids.length || ids.includes(s.id)) &&
        (s.os || "").toLowerCase().includes("windows")
    );
  }
  return false;
});

function tryValidation() {
  if (!isOtherUser.value) {
    validated.value = true;
    return;
  }
  form.value?.validate().then((validation: { valid: boolean }) => {
    validated.value = validation.valid;
  });
}

function onBtnClick() {
  if (props.showConfirmDialog) {
    isOtherUser.value = false;
    validated.value = true;
    dialog.value = true;
    registerOpenDialog?.();
  } else {
    makeJobCall();
  }
}

function onDialogConfirm() {
  dialog.value = false;
  unregisterOpenDialog?.();
  makeJobCall();
}

function onDialogCancel() {
  dialog.value = false;
  unregisterOpenDialog?.();
}

// determine action identifier by server OS if jobToCall not explicitly provided
const getActionIdentifierForServer = (server?: Server) => {
  const os = (server?.os || "").toLowerCase();
  if (os.includes("windows")) return "WINDOWS_TEMP_ADMIN";
  return "LINUX_TEMP_ROOT";
};

function makeJobCall() {
  // if batch operation, iterate over selectedServerIds
  if (props.isBatchOperation) {
    const ids =
      props.selectedServerIds ?? props.selectedServers?.map((s) => s.id) ?? [];
    if (ids.length === 0) {
      return;
    }

    loading.value = true;
    const promises = ids.map((id) => {
      const server = props.selectedServers?.find((s) => s.id === id);
      const action = props.jobToCall ?? getActionIdentifierForServer(server);
      const extraVars: Record<string, unknown> = {
        duration: "3 days",
      };
      if (isOtherUser.value) extraVars.other_username = otherUsername.value;
      return jobService.startJob(loading, action, id, extraVars);
    });

    Promise.all(promises)
      .then(() => emit("change"))
      .catch((err) => console.debug("Batch job error", err))
      .finally(() => (loading.value = false));

    return;
  }

  if (!props.jobToCall) {
    return;
  }

  // format duration in awx format e.g. 3 days or 72 hours
  const duration = "3 days";

  const serverId = props.server?.id;
  if (serverId === undefined) {
    return;
  }

  jobService
    .startJob(loading, props.jobToCall, serverId, {
      duration: duration,
      other_username: isOtherUser.value ? otherUsername.value : undefined,
    })
    .then(() => {
      emit("change");
    })
    .catch((err) => console.debug("Job start error", err));
}
</script>

<style scoped>
.link-section {
  margin-top: 16px;
}

.info-link {
  display: inline-flex;
  align-items: center;
  /* noinspection CssUnresolvedCustomProperty */
  color: rgb(var(--v-theme-link));
  text-decoration: none;
  font-weight: 500;
  padding: 8px 12px;
  border-radius: 8px;
  transition: all 0.2s ease;
  background: rgba(25, 118, 210, 0.04);
  border: 1px solid rgba(25, 118, 210, 0.12);
}

.info-link:hover {
  background: rgba(25, 118, 210, 0.08);
  border-color: rgba(25, 118, 210, 0.24);
  text-decoration: none;
  transform: translateY(-1px);
}

.date-section {
  margin-top: 16px;
}

@keyframes dialogSlideIn {
  from {
    opacity: 0;
    transform: translateY(-20px) scale(0.95);
  }
  to {
    opacity: 1;
    transform: translateY(0) scale(1);
  }
}

/* Responsive Design Update */
@media (max-width: 700px) {
  .modern-dialog :deep(.v-overlay__content) {
    margin: 16px;
    max-width: calc(100vw - 32px);
  }

  .confirm-entity-name {
    font-size: 1.125rem;
  }
}
</style>
