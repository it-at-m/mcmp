import type JobAwxDetails from "@/types/JobAwxDetails";
import type JobCiDetails from "@/types/JobCiDetails";
import type JobIncidentSummary from "@/types/JobIncidentSummary";
import type JobList from "@/types/JobList.ts";
import type JobStatistics from "@/types/JobStatistics";
import type { Page } from "@/types/Page";
import type { Ref } from "vue";

import {
  apiFetch,
  defaultResponseHandler,
  getConfig,
  postConfig,
  putConfig,
} from "@/api/fetch-utils";
import { getApiBase, JOB_BASE } from "@/constants";

export default {
  async startRepositoryDeleteJobs(
    loading: Ref<boolean>,
    names: string[]
  ): Promise<void> {
    loading.value = true;
    try {
      const response = await fetch(
        `${getApiBase()}${JOB_BASE}/create/PAKETSHOP_REPO_DELETE`,
        postConfig({ names })
      );
      await defaultResponseHandler(response, true, "Abbau beauftragt.");
    } finally {
      loading.value = false;
    }
  },

  startJob(
    loading: Ref<boolean>,
    actionIdentifier: string,
    serverId: number,
    awxExtraVars: Record<string, unknown> | null = null
  ): Promise<void> {
    loading.value = true;
    return fetch(
      `${getApiBase()}${JOB_BASE}/create/${actionIdentifier}?serverId=${serverId}`,
      postConfig(awxExtraVars ? awxExtraVars : {})
    )
      .then((response) => {
        defaultResponseHandler(response, true, "Job erfolgreich gestartet.");
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobsByServerId(
    loading: Ref<boolean>,
    serverId: number,
    page = 1,
    itemsPerPage = 10,
    sortBy: string | null = null,
    sortDesc = false
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());

    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }

    return fetch(
      `${getApiBase()}${JOB_BASE}/server/${serverId}?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobsByAppServiceId(
    loading: Ref<boolean>,
    appServiceId: number,
    page = 1,
    itemsPerPage = 10,
    sortBy: string | null = null,
    sortDesc = false,
    filters: {
      searchText?: string | null;
      createdFrom?: string | null;
      createdTo?: string | null;
    } = {},
    jobId: number | null = null
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());

    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }

    if (filters.searchText) params.append("searchText", filters.searchText);
    if (filters.createdFrom) params.append("createdFrom", filters.createdFrom);
    if (filters.createdTo) params.append("createdTo", filters.createdTo);
    if (jobId !== null) params.append("jobId", jobId.toString());

    return fetch(
      `${getApiBase()}${JOB_BASE}/appservice/${appServiceId}?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobsByLoadbalancerId(
    loading: Ref<boolean>,
    lbVirtualServerId: number,
    page = 1,
    itemsPerPage = 10,
    sortBy: string | null = null,
    sortDesc = false
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());

    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }

    return fetch(
      `${getApiBase()}${JOB_BASE}/loadbalancer/${lbVirtualServerId}?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobsByStorageId(
    loading: Ref<boolean>,
    storageType: string,
    uuid: string,
    page = 1,
    itemsPerPage = 10,
    sortBy: string | null = null,
    sortDesc = false
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());

    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }

    return fetch(
      `${getApiBase()}${JOB_BASE}/storage/${storageType}/${encodeURIComponent(uuid)}?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobsByOpenshiftNamespaceId(
    loading: Ref<boolean>,
    namespaceId: number,
    page = 1,
    itemsPerPage = 10,
    sortBy: string | null = null,
    sortDesc = false
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());

    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }

    return fetch(
      `${getApiBase()}${JOB_BASE}/openshift/${namespaceId}?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobsByRepositoryId(
    loading: Ref<boolean>,
    repositoryId: number,
    page = 1,
    itemsPerPage = 10,
    sortBy: string | null = null,
    sortDesc = false
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());

    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }

    return fetch(
      `${getApiBase()}${JOB_BASE}/repository/${repositoryId}?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobsByUsername(
    loading: Ref<boolean>,
    page = 1,
    itemsPerPage = 10,
    sortBy: string | null = null,
    sortDesc = false
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());

    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }

    return fetch(
      `${getApiBase()}${JOB_BASE}/user?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getJobStatistics(
    loading: Ref<boolean>,
    startDate: string,
    endDate: string
  ): Promise<JobStatistics[]> {
    return apiFetch<JobStatistics[]>(
      `${getApiBase()}${JOB_BASE}/statistics?startDate=${encodeURIComponent(startDate)}&endDate=${encodeURIComponent(endDate)}`,
      {},
      loading
    );
  },

  getAwxJobs(loading: Ref<boolean>, jobId: number): Promise<JobAwxDetails> {
    return apiFetch<JobAwxDetails>(
      `${getApiBase()}${JOB_BASE}/${jobId}/awx-jobs`,
      {},
      loading
    );
  },

  getJobIncidents(
    loading: Ref<boolean>,
    jobId: number
  ): Promise<JobIncidentSummary[]> {
    return apiFetch<JobIncidentSummary[]>(
      `${getApiBase()}${JOB_BASE}/${jobId}/incidents`,
      {},
      loading
    );
  },

  getJobCis(loading: Ref<boolean>, jobId: number): Promise<JobCiDetails[]> {
    return apiFetch<JobCiDetails[]>(
      `${getApiBase()}${JOB_BASE}/${jobId}/cis`,
      {},
      loading
    );
  },

  searchJobs(
    loading: Ref<boolean>,
    page: number,
    itemsPerPage: number,
    sortBy: string | null = null,
    sortDesc = false,
    jobId: string | null = null,
    awxJobId: string | null = null,
    createdAtFrom: string | null = null,
    createdAtTo: string | null = null,
    changeStartDateFrom: string | null = null,
    changeStartDateTo: string | null = null,
    userId: number | null = null,
    serverId: number | null = null,
    appserviceId: number | null = null,
    awxVariables: string | null = null,
    actionIdentifier: string[] | null = null,
    statusIdentifier: string | null = null,
    lbVirtualServerId: number | null = null,
    storageType: string | null = null,
    storageUuid: string | null = null,
    kubernetesNamespaceId: number | null = null,
    searchText: string | null = null
  ): Promise<Page<JobList>> {
    loading.value = true;
    const params = new URLSearchParams();
    params.append("page", page.toString());
    params.append("itemsPerPage", itemsPerPage.toString());
    if (sortBy) {
      params.append("sortBy", sortBy);
      params.append("sortDesc", sortDesc.toString());
    }
    if (jobId) params.append("jobId", jobId);
    if (awxJobId) params.append("awxJobId", awxJobId);
    if (createdAtFrom) params.append("createdFrom", createdAtFrom);
    if (createdAtTo) params.append("createdTo", createdAtTo);
    if (changeStartDateFrom)
      params.append("changeStartFrom", changeStartDateFrom);
    if (changeStartDateTo) params.append("changeStartTo", changeStartDateTo);
    if (userId) params.append("userId", userId.toString());
    if (serverId) params.append("serverId", serverId.toString());
    if (appserviceId) params.append("appserviceId", appserviceId.toString());
    if (awxVariables) params.append("awxVariables", awxVariables);
    if (actionIdentifier && actionIdentifier.length)
      params.append("actionIdentifier", actionIdentifier.join(","));
    if (statusIdentifier) params.append("statusIdentifier", statusIdentifier);
    if (lbVirtualServerId)
      params.append("lbVirtualServerId", lbVirtualServerId.toString());
    if (storageType && storageUuid) {
      params.append("storageType", storageType);
      params.append("storageUuid", storageUuid);
    }
    if (kubernetesNamespaceId)
      params.append("kubernetesNamespaceId", kubernetesNamespaceId.toString());
    if (searchText) params.append("searchText", searchText);

    return fetch(
      `${getApiBase()}${JOB_BASE}/search?${params.toString()}`,
      getConfig()
    )
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getNotifications(loading: Ref<boolean>) {
    loading.value = true;
    return fetch(`${getApiBase()}${JOB_BASE}/user/notification`, getConfig())
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  resetNotifications(loading: Ref<boolean>) {
    loading.value = true;
    return fetch(`${getApiBase()}${JOB_BASE}/user/notification`, putConfig({}))
      .then((response) => {
        defaultResponseHandler(response);
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getAllActionIdentifiers(loading: Ref<boolean>): Promise<string[]> {
    loading.value = true;
    return fetch(`${getApiBase()}${JOB_BASE}/actions`, getConfig())
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },

  getAllStatusIdentifiers(loading: Ref<boolean>): Promise<string[]> {
    loading.value = true;
    return fetch(`${getApiBase()}${JOB_BASE}/status`, getConfig())
      .then((response) => {
        defaultResponseHandler(response);
        return response.json();
      })
      .finally(() => {
        loading.value = false;
      });
  },
};
