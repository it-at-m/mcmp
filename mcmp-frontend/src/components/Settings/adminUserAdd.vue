<template>
  <v-card>
    <v-toolbar>
      <v-toolbar-title class="text-h5"
        >Admin Berechtigung hinzufügen</v-toolbar-title
      >
      <v-btn
        :icon="mdiClose"
        @click="cancelAdd()"
      />
    </v-toolbar>
    <v-card-text>
      <v-form ref="form">
        Admin Berechtigung für:
        <v-autocomplete
          v-model="toAddUser"
          :items="users"
          :item-title="(item) => item.username"
          return-object
          :rules="[
            validationRules.notEmptyRule('Der Loginname darf nicht leer sein.'),
          ]"
        />
        <v-textarea
          v-if="toAddUser"
          v-model="adminNotes"
          label="Begründung"
          :rules="[
            validationRules.notEmptyRule(
              'Die Begründung darf nicht leer sein.'
            ),
            (value) =>
              (value && value.trim().length >= 20) ||
              'Die Begründung muss mindestens 20 Zeichen enthalten.',
          ]"
        />
      </v-form>
    </v-card-text>
    <v-card-actions>
      <v-spacer />
      <v-btn
        color="cancel"
        text
        @click="cancelAdd"
        >Abbrechen</v-btn
      >
      <v-btn
        variant="flat"
        color="do"
        @click="saveEdit"
        >Hinzufügen</v-btn
      >
    </v-card-actions>
  </v-card>
</template>

<script setup lang="ts">
import type { AdminUser } from "@/types/AdminUser";

import { mdiClose } from "@mdi/js";
import { onMounted, ref, watch } from "vue";

import userService from "@/api/userService";
import { useRules } from "@/composables/rules";

const emit = defineEmits<{
  (e: "addDialog", dialog: boolean): void;
  (e: "toAdd", toAdd: AdminUser): void;
}>();

const validationRules = useRules();
const form = ref<HTMLFormElement>();
const toAddUser = ref<AdminUser>();
const adminNotes = ref("");

watch(toAddUser, () => {
  adminNotes.value = "";
});

function saveEdit() {
  form.value?.validate().then((validation: { valid: boolean }) => {
    if (validation.valid) {
      const user = toAddUser.value;
      if (!user) return;
      user.admin = true;
      user.adminNotes = adminNotes.value.trim();
      emit("toAdd", user);
      emit("addDialog", false);
      form.value?.resetValidation();
      toAddUser.value = undefined;
    }
  });
}

function cancelAdd() {
  form.value?.resetValidation();
  toAddUser.value = undefined;
  emit("addDialog", false);
}

const users = ref<AdminUser[]>([]);
const loadingUsers = ref(false);

function getNotAdminUsers() {
  userService.getNotAdminUsers(loadingUsers).then((res) => {
    users.value = res;
  });
}

onMounted(() => {
  getNotAdminUsers();
});
</script>
