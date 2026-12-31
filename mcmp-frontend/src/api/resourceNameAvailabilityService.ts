import type { Ref } from "vue";

import { apiFetch } from "@/api/fetch-utils.ts";
import { getApiBase, JOB_BASE } from "@/constants.ts";

export interface ResourceNameAvailability {
  available: boolean;
  message: string | null;
}

export default {
  isRepositoryNameAvailable(
    loading: Ref<boolean>,
    name: string,
    appserviceId?: number,
    copyFrom?: string
  ): Promise<ResourceNameAvailability> {
    const params = new URLSearchParams({ name });
    if (appserviceId !== undefined) {
      params.set("appserviceId", appserviceId.toString());
    }
    if (copyFrom !== undefined) {
      params.set("copyFrom", copyFrom);
    }
    return apiFetch<ResourceNameAvailability>(
      `${getApiBase()}${JOB_BASE}/repository-name-available?${params.toString()}`,
      {},
      loading,
      true
    );
  },

  isNamespaceNameAvailable(
    loading: Ref<boolean>,
    name: string,
    appserviceId: number
  ): Promise<ResourceNameAvailability> {
    const params = new URLSearchParams({
      name,
      appserviceId: appserviceId.toString(),
    });
    return apiFetch<ResourceNameAvailability>(
      `${getApiBase()}${JOB_BASE}/namespace-name-available?${params.toString()}`,
      {},
      loading,
      true
    );
  },
};
