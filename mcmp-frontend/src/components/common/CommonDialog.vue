<template>
  <v-dialog
    v-model="dialog"
    :max-width="maxWidth"
    persistent
    class="modern-dialog"
    @keyup.esc="onDialogCancel()"
  >
    <template #activator="{ props: activatorProps }">
      <slot
        name="activator"
        :props="activatorProps"
      />
    </template>
    <v-card
      v-if="showMainCard"
      class="modern-card"
      elevation="24"
    >
      <v-toolbar
        class="dialog-header"
        flat
      >
        <v-toolbar-title>
          <div class="header-content">
            <div
              v-if="icon"
              class="header-icon"
            >
              <v-icon
                :icon="icon"
                size="28"
                color="text"
              />
            </div>
            <h2 class="dialog-title">{{ title || "Aktion Bestätigen" }}</h2>
          </div>
        </v-toolbar-title>
        <v-btn
          :icon="mdiClose"
          variant="text"
          color="text"
          size="default"
          class="close-btn"
          @click="onDialogCancel"
        />
      </v-toolbar>
      <v-card-text class="dialog-content">
        <common-alert
          v-if="showChangeWarning"
          is-snow-change
        />
        <br />
        <slot />
      </v-card-text>
      <v-card-actions
        v-if="showActions"
        class="dialog-actions"
      >
        <slot name="actions">
          <v-spacer />
          <v-btn
            :append-icon="mdiClose"
            variant="outlined"
            color="cancel"
            size="large"
            class="action-btn cancel-btn"
            rounded="xl"
            @click="onDialogCancel"
          >
            Abbrechen
          </v-btn>
          <v-btn
            :append-icon="mdiCheck"
            variant="flat"
            color="do"
            size="large"
            class="action-btn confirm-btn"
            rounded="xl"
            :disabled="!submitActivated"
            @click="onDialogConfirm"
          >
            Bestätigen
          </v-btn>
        </slot>
      </v-card-actions>
    </v-card>
    <v-card
      v-else-if="!showMainCard"
      class="modern-card"
      elevation="24"
    >
      <v-toolbar
        class="dialog-header"
        flat
      >
        <v-toolbar-title>
          <div class="header-content">
            <div
              v-if="icon"
              class="header-icon"
            >
              <v-icon
                :icon="icon"
                size="28"
                color="text"
              />
            </div>
            <h2 class="dialog-title">Aktion ist Deaktiviert</h2>
          </div>
        </v-toolbar-title>
        <v-btn
          :icon="mdiClose"
          variant="text"
          color="text"
          size="default"
          class="close-btn"
          @click="onDialogCancel"
        />
      </v-toolbar>
      <v-card-text class="dialog-content">
        <common-alert color="error">
          <div
            v-for="(enabled, action) in actionsEnabled"
            :key="action"
          >
            <div v-if="!enabled">
              Die Aktion <strong>{{ action }}</strong> ist derzeit deaktiviert
              und kann nicht ausgeführt werden.
              <template v-if="deactivationReasons[action]">
                <br class="mb-1" />
                Grund: <strong>{{ deactivationReasons[action] }}</strong>
              </template>
              <div v-if="!deactivationReasons[action]">
                Grund: Dies kann verschiedene Gründe haben, wie z.B. Wartung,
                oder eine fehlerhafte Konfiguration.
              </div>
              <br class="mb-5" />
            </div>
          </div>
          <div>
            <br class="mb-3" />
            Falls Sie eine Aktion in diesem Dialog ausführen möchten welche
            nicht oben genannt ist, drücken sie auf "Weiter" um fortzufahren.
            (Wenn z.b. In der Serverinstallation nur die Aktion Windows Server
            Installation deaktiviert ist, nicht aber die Linux Server
            Installation.)
          </div>
        </common-alert>
      </v-card-text>
      <v-card-actions class="dialog-actions">
        <v-spacer />
        <v-btn
          :append-icon="mdiClose"
          variant="outlined"
          color="cancel"
          size="large"
          class="action-btn cancel-btn"
          rounded="xl"
          @click="onDialogCancel"
        >
          Abbrechen
        </v-btn>
        <v-btn
          :append-icon="mdiCheck"
          variant="flat"
          color="do"
          size="large"
          class="action-btn confirm-btn"
          rounded="xl"
          :disabled="
            (actionsEnabled.value &&
              Object.values(actionsEnabled.value).every(
                (enabled) => !enabled
              )) ||
            acknowledgedActionDisabled
          "
          @click="acknowledgedActionDisabled = true"
        >
          Weiter
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import { mdiCheck, mdiClose } from "@mdi/js";
import { computed, inject, ref, watch } from "vue";

import actionService from "@/api/actionService.ts";
import CommonAlert from "@/components/common/CommonAlert.vue";

const props = withDefaults(
  defineProps<{
    modelValue: boolean;
    title?: string;
    icon?: string;
    color?: string;
    showActions?: boolean;
    maxWidth?: number | string;
    submitActivated: boolean;
    showChangeWarning?: boolean;
    checkForEnabledActions?: string[];
    closeAncestorMenusOnOpen?: boolean;
  }>(),
  {
    title: undefined,
    icon: undefined,
    color: undefined,
    maxWidth: undefined,
    checkForEnabledActions: undefined,
    closeAncestorMenusOnOpen: true,
  }
);

const closeAncestorMenus = inject<(() => void) | null>(
  "closeAncestorMenus",
  null
);
const loading = ref(false);
const actionsEnabled = ref<Record<string, boolean>>({});
const deactivationReasons = ref<Record<string, string | null>>({});
const actionsChecked = ref(false);
const acknowledgedActionDisabled = ref(false);

async function onOpenedCheckActions() {
  actionsChecked.value = false;
  deactivationReasons.value = {};
  if (props.checkForEnabledActions) {
    actionsEnabled.value = props.checkForEnabledActions.reduce<
      Record<string, boolean>
    >((acc, action) => {
      acc[action] = false;
      return acc;
    }, {});
    const promises = props.checkForEnabledActions.map((action) =>
      actionService.getActionEnabled(loading, action).then((response) => {
        actionsEnabled.value[action] = response.enabled;
        deactivationReasons.value[action] = response.actionDeactivationReason;
      })
    );
    await Promise.all(promises);
    actionsChecked.value = true;
  } else {
    actionsChecked.value = true;
  }
}

const hasDeactivationReason = computed(() =>
  Object.entries(actionsEnabled.value).some(
    ([action, enabled]) => !enabled && deactivationReasons.value[action]
  )
);

const showMainCard = computed(() => {
  return (
    !props.checkForEnabledActions ||
    !actionsChecked.value ||
    Object.values(actionsEnabled.value ?? {}).every((enabled) =>
      Boolean(enabled)
    ) ||
    acknowledgedActionDisabled.value
  );
});

const emit = defineEmits([
  "update:modelValue",
  "dialogConfirm",
  "dialogCancel",
]);

const dialog = computed({
  get: () => props.modelValue ?? false,
  set: (val: boolean) => emit("update:modelValue", val),
});

watch(
  dialog,
  (val) => {
    if (val) {
      acknowledgedActionDisabled.value = false;
      onOpenedCheckActions();
      if (props.closeAncestorMenusOnOpen) {
        closeAncestorMenus?.();
      }
    }
  },
  { immediate: true }
);

function onDialogConfirm() {
  emit("dialogConfirm");
}

function onDialogCancel() {
  emit("dialogCancel");
}
</script>

<style scoped>
.modern-card {
  border-radius: 16px !important;
  overflow: hidden;
  /* noinspection CssUnresolvedCustomProperty */
  background: rgb(var(--v-theme-bg));
}

.dialog-header {
  /* noinspection CssUnresolvedCustomProperty */
  background: rgb(var(--v-theme-bg_light));
  padding: 20px 4px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
}

.header-icon {
  width: 48px;
  height: 48px;
  /* noinspection CssUnresolvedCustomProperty */
  background: rgb(var(--v-theme-bg));
  border-radius: 12px;
  backdrop-filter: blur(10px);
  /* noinspection CssUnresolvedCustomProperty */
  border: 1px solid rgb(var(--v-theme-bg_dark));
  display: flex;
  align-items: center;
  justify-content: center;
}

.dialog-title {
  /* noinspection CssUnresolvedCustomProperty */
  color: rgb(var(--v-theme-text));
  font-size: 1.375rem;
  margin: 0;
}

.header-content {
  display: flex;
  align-items: center;
  gap: 16px;
}

.close-btn {
  opacity: 0.9;
  transition: all 0.2s ease;
}

.close-btn:hover {
  opacity: 1;
  background: rgba(255, 255, 255, 0.1) !important;
}

.dialog-content {
  padding: 32px 24px !important;
}

.dialog-actions {
  padding: 16px 24px 24px !important;
  gap: 12px;
}

.confirm-btn {
  background: linear-gradient(135deg, #3d74b6 0%, #3d74b6 100%);
  box-shadow: 0 4px 12px rgba(25, 118, 210, 0.3);
  color: white !important;
}

.confirm-btn:hover {
  background: linear-gradient(135deg, #2196f3 0%, #3d74b6 100%);
  transform: translateY(-1px);
}
</style>
