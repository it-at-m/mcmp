<template>
  <v-form
    ref="form"
    v-model="isValid"
  >
    <v-row>
      <v-col>
        <v-text-field
          v-model="order.namespaceName"
          label="Namespace Name*"
          rounded
          variant="outlined"
          class="mt-2"
          :rules="[
            rules.notEmptyRule('Ein Namespace Name muss angegeben werden'),
            rules.minLengthRule(
              1,
              'Der Namespace Name muss mindestens 1 Zeichen lang sein'
            ),
            rules.maxLengthRule(
              64,
              'Der Namespace Name darf maximal 64 Zeichen lang sein'
            ),
            rules.regexRule(
              /^[a-z0-9-]+$/,
              'Nur Kleinbuchstaben, Zahlen und Bindestriche erlaubt'
            ),
            namespaceAvailabilityRule,
          ]"
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col>
        <v-textarea
          v-model="order.description"
          label="Projektbeschreibung"
          rounded
          variant="outlined"
          :rules="[
            rules.maxLengthRule(
              1024,
              'Die Projektbeschreibung darf maximal 1024 Zeichen lang sein'
            ),
          ]"
        />
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="11">
        <v-select
          v-model="order.nodeSelector"
          label="Node Selector*"
          :items="nodeSelectorItems"
          rounded
          variant="outlined"
          :menu-props="{ closeOnContentClick: true }"
          :rules="[
            rules.notEmptySelectRule(
              'Ein Node Selector muss ausgewählt werden'
            ),
          ]"
        />
      </v-col>
      <v-col cols="1">
        <inline-tooltip
          margin-top="3"
          class="links_inverted"
        >
          <p>
            worker (normale stadtweite Anwendung)
            <br />stargate (Ins Internet exponierte Anwendung) <br />holyplace
            (stadtweite Anwendung mit besonders schützenswerten Daten) <br />
            <a
              href="https://git.muenchen.de/openshift/openshift-configs/-/wikis/Internet#stargate"
              target="_blank"
              >weitere Infos zu stargate und holyplace</a
            >
          </p>
        </inline-tooltip>
      </v-col>
    </v-row>
  </v-form>
</template>

<script setup lang="ts">
import type OpenshiftNamespaceOrder from "@/types/OpenshiftNamespaceOrder.ts";

import { computed, ref, watch } from "vue";

import resourceNameAvailabilityService from "@/api/resourceNameAvailabilityService.ts";
import InlineTooltip from "@/components/common/InlineTooltip.vue";
import { useRules } from "@/composables/rules.ts";

const order = defineModel<OpenshiftNamespaceOrder>("order", { required: true });
const rules = useRules();
const isValid = ref(false);
const form = ref<HTMLFormElement>();
const nameAvailable = ref<boolean | null>(null);
const checkingName = ref(false);
const requestLoading = ref(false);
const nameAvailabilityError = ref("");
const emit = defineEmits(["validation-change"]);
let nameCheckTimeout: ReturnType<typeof setTimeout> | null = null;
let nameCheckSequence = 0;

const nodeSelectorItems = ["worker", "stargate", "holyplace"];

const canContinue = computed(
  () => isValid.value && nameAvailable.value === true && !checkingName.value
);

const namespaceAvailabilityRule = () => {
  if (nameAvailabilityError.value) return nameAvailabilityError.value;
  return (
    nameAvailable.value !== false ||
    "Dieser Namespace existiert bereits oder ist bereits zur Erstellung vorgemerkt."
  );
};

watch(canContinue, (valid) => {
  emit("validation-change", valid);
});

watch(
  [() => order.value.namespaceName, () => order.value.appservice?.id],
  ([namespaceName, appserviceId]) => {
    if (nameCheckTimeout) clearTimeout(nameCheckTimeout);
    const sequence = ++nameCheckSequence;
    nameAvailable.value = null;
    nameAvailabilityError.value = "";

    const locallyValid =
      namespaceName.length >= 1 &&
      namespaceName.length <= 64 &&
      /^[a-z0-9-]+$/.test(namespaceName);
    if (!appserviceId || !locallyValid) {
      checkingName.value = false;
      void form.value?.validate();
      return;
    }

    checkingName.value = true;
    nameCheckTimeout = setTimeout(async () => {
      try {
        const availability =
          await resourceNameAvailabilityService.isNamespaceNameAvailable(
            requestLoading,
            namespaceName,
            appserviceId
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
  }
);
</script>
