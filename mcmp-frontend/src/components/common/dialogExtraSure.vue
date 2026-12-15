<template>
  <common-dialog
    :model-value="dialog"
    :title="title"
    :icon="icon"
    max-width="600"
    show-actions
    :submit-activated="checked"
    @dialog-confirm="onDo"
    @dialog-cancel="onCancel"
  >
    <template v-if="!textAtBottom">
      <strong>{{ text }}</strong>
      <v-spacer />
    </template>
    <common-alert
      v-if="hint"
      color="info"
      class="my-3"
    >
      {{ hint }}
    </common-alert>
    <common-alert
      v-if="warning"
      is-snow-change
      :snow-change-additional-hint="warning"
      class="my-3"
    />
    <v-form
      ref="form"
      @submit.prevent="onDo"
    >
      <v-checkbox
        v-model="checked"
        :label="checkboxText"
        :rules="[mustBeChecked]"
        required
      />
    </v-form>
    <strong v-if="textAtBottom">{{ text }}</strong>
  </common-dialog>
</template>

<script setup lang="ts">
import { ref } from "vue";

import CommonAlert from "@/components/common/CommonAlert.vue";
import CommonDialog from "@/components/common/CommonDialog.vue";

defineProps<{
  title: string;
  text: string;
  checkboxText: string;
  icon: string;
  hint?: string;
  warning?: string;
  textAtBottom?: boolean;
}>();

const emits = defineEmits<(e: "do" | "cancel") => void>();

const dialog = ref(true);
const checked = ref(false);
const form = ref<HTMLFormElement>();

const mustBeChecked = (v: boolean) => v || "";

function onCancel() {
  checked.value = false;
  dialog.value = false;
  emits("cancel");
}

function onDo() {
  form.value?.validate().then((validation: { valid: boolean }) => {
    if (validation.valid && checked.value) {
      emits("do");
      dialog.value = false;
      checked.value = false;
    }
  });
}
</script>
