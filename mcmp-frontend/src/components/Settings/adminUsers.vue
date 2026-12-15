<template>
  <common-card
    title="Rechte/Rollen"
    :is-default-expanded="false"
  >
    <v-table>
      <thead>
        <tr>
          <th scope="col">Rolle</th>
          <th scope="col">Beschreibung</th>
        </tr>
      </thead>
      <tbody>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_ADMIN
          </th>
          <td class="py-3">
            Administration und privilegierte Funktionen. Volle globale
            Funktionen der MCMP inkl. Admin-Bereich. Adminrolle kann durch
            Admins erteilt werden, alle nachfolgenden Rollen sind nicht frei
            zugänglich bzw. werden durch Organisationszugehörigkeit automatisch vergeben.
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_USER
          </th>
          <td class="py-3">
            Grundrolle; Zugriff auf zugeordnete Ressourcen abhängig von
            Anwendungsservices
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_OPERATOR
          </th>
          <td class="py-3">
            ITM-IBS4 Lesezugriff auf alle, Schreibzugriff nur auf eigene
            Systeme.
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_LINUX
          </th>
          <td class="py-3">
            ITM-IBS48 voller Zugriff auf als Linux gekennzeichnete Server
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_WINDOWS
          </th>
          <td class="py-3">
            ITM-IBS49 voller Zugriff auf als Windows gekennzeichnete Server
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_ORACLE
          </th>
          <td class="py-3">
            ITM-IBS45 voller Zugriff auf entsprechend gekennzeichnete Server (OracleDBs)
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_NON-ORACLE
          </th>
          <td class="py-3">
            ITM-IBS46 voller Zugriff auf entsprechend gekennzeichnete Server (nonOracleDBs)
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_NETWORK
          </th>
          <td class="py-3">
            ITM-IBS341 Netzwerkfunktionen und erweiterte Sichtrechte
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_SECURITY
          </th>
          <td class="py-3">
            ITM-IBS72 Erweiterte Sichtrechte, z. B. bei Servern
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_STORAGE
          </th>
          <td class="py-3">
            ITM-IBS43 Berechtigungen im Storage-Bereich + globale Rechte auf
            Snapshotfunktion
          </td>
        </tr>
        <tr>
          <th
            scope="row"
            class="text-start text-no-wrap"
          >
            ROLE_LOADBALANCER
          </th>
          <td class="py-3">
            ITM-IBS342 Erweiterte Berechtigungen im Loadbalancer-Bereich
          </td>
        </tr>
      </tbody>
    </v-table>
  </common-card>
  <common-card title="Adminbenutzer">
    <template #toolbar-actions>
      <v-btn
        :icon="mdiPlus"
        aria-label="Adminrechte hinzufügen"
        @click="askAddPermission"
      />
    </template>

    <v-data-table
      :headers="headers"
      :items="adminUsers"
      :items-per-page="-1"
      hide-default-footer
    >
      <template #item.edit="{ item }">
        <v-btn
          :icon="mdiDelete"
          :aria-label="`Adminrechte für ${item.username} löschen`"
          @click="askDeletePermission(item)"
        />
      </template>
    </v-data-table>
  </common-card>
  <v-dialog
    v-model="addDialog"
    max-width="500px"
  >
    <admin-user-add
      @add-dialog="(dialog) => (addDialog = dialog)"
      @to-add="(item) => updatePermission(item)"
    />
  </v-dialog>
  <v-dialog
    v-model="deleteDialog"
    max-width="500px"
  >
    <v-card>
      <v-toolbar>
        <v-toolbar-title class="text-h5">Adminrechte löschen </v-toolbar-title>
        <v-btn
          :icon="mdiClose"
          @click="deleteDialog = false"
        />
      </v-toolbar>
      <v-card-text
        >Wollen Sie die Adminrechte für
        <strong>{{ toEdit.username }}</strong> löschen?</v-card-text
      >
      <v-card-actions>
        <v-spacer />
        <v-btn
          color="cancel"
          @click="deleteDialog = false"
          >Abbrechen</v-btn
        >
        <v-btn
          variant="flat"
          color="do"
          @click="deletePermission(toEdit)"
          >Löschen</v-btn
        >
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
import type { AdminUser } from "@/types/AdminUser";
import type { DataTableHeader } from "vuetify";

import { mdiClose, mdiDelete, mdiPlus } from "@mdi/js";
import { onMounted, ref } from "vue";

import userService from "@/api/userService";
import CommonCard from "@/components/common/CommonCard.vue";
import AdminUserAdd from "./adminUserAdd.vue";

const adminUsers = ref<AdminUser[]>([]);
const loadingAdminUsers = ref(false);

function getAdminUsers() {
  userService.getAdminUsers(loadingAdminUsers).then((res) => {
    adminUsers.value = res;
  });
}

onMounted(() => {
  getAdminUsers();
});

const headers: DataTableHeader[] = [
  { title: "Loginname", key: "username" },
  { title: "Abteilung", key: "department" },
  { title: "Begründung", key: "adminNotes" },
  { title: "Löschen", key: "edit", sortable: false, align: "end" },
];

const addDialog = ref(false);
const deleteDialog = ref(false);
const toEdit = ref();

function askDeletePermission(item: AdminUser) {
  deleteDialog.value = true;
  toEdit.value = item;
}

function askAddPermission() {
  addDialog.value = true;
}

function deletePermission(item: AdminUser) {
  deleteDialog.value = false;
  item.admin = false;
  updatePermission(item);
}

const loading = ref(false);
async function updatePermission(item: AdminUser) {
  await userService.updateAdminPermission(item, loading);
  getAdminUsers();
}
</script>
