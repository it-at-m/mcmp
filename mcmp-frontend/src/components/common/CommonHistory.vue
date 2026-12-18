<template>
  <common-card :title="title ?? ''">
    <template #toolbar-actions>
      <v-btn
        v-if="showRefresh"
        :icon="refreshIcon"
        @click="$emit('refresh')"
      />
    </template>
    <slot />
    <component
      :is="serverSide ? VDataTableServer : VDataTable"
      v-model:expanded="expanded"
      :headers="headers"
      :item-value="getHistoryItemKey"
      :items="formattedHistory"
      :items-per-page="itemsPerPage"
      :page="page"
      :items-length="serverSide ? totalItems : undefined"
      class="elevation-1"
      :loading="loading"
      show-expand
      :items-per-page-options="itemsPerPageOptions"
      @update:page="$emit('update:page', $event)"
      @update:items-per-page="$emit('update:itemsPerPage', $event)"
    >
      <template #headers>
        <tr>
          <th
            v-for="header in headers"
            :key="header.key"
          >
            <span
              :aria-label="'sortiere nach ' + header.key"
              style="cursor: pointer; display: flex; align-items: center"
              tabindex="0"
              :aria-sort="
                sortBy === header.key
                  ? sortDesc
                    ? 'descending'
                    : 'ascending'
                  : 'none'
              "
              @click="setSort(header.key)"
              @keyup.space="setSort(header.key)"
            >
              {{ header.title }}
              <v-icon
                :style="{
                  visibility: sortBy === header.key ? 'visible' : 'hidden',
                }"
              >
                {{ sortDesc ? mdiArrowDown : mdiArrowUp }}
              </v-icon>
            </span>
          </th>
        </tr>
      </template>
      <template #no-data>
        <v-row>
          <v-col> Keine History-Einträge gefunden.</v-col>
        </v-row>
      </template>
      <template #expanded-row="{ item, columns }">
        <tr>
          <td :colspan="columns.length">
            <v-card
              flat
              class="pa-3"
            >
              <div class="details-table">
                <common-card
                  title="Job Details"
                  :is-default-expanded="true"
                  top-margin="0"
                >
                  <template #prepend-title>
                    <job-status-icon
                      :status="item.status"
                      :overall="true"
                      class="mr-2"
                    />
                  </template>
                  <div class="detail-content">
                    <div class="detail-row">
                      <span class="detail-label">Beschreibung:</span>
                      <span
                        class="detail-value"
                        style="font-weight: bold"
                        >{{ item.description }}</span
                      >
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">MCMP Job ID:</span>
                      <span class="detail-value">{{ item.id }}</span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">Status:</span>
                      <div class="detail-value d-flex flex-row align-center">
                        <job-status-icon
                          :status="item.status"
                          :overall="true"
                        />
                        <span class="ml-2">{{
                          getOverallStatusLabel(item.status)
                        }}</span>
                      </div>
                    </div>
                    <div
                      v-if="item.changeRequired"
                      class="detail-row"
                    >
                      <span class="detail-label">Change:</span>
                      <div class="detail-value">
                        <workflow-status
                          :job="item"
                          hide-overall
                        />
                      </div>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">Erstellt am:</span>
                      <span class="detail-value">{{
                        item.createdAtFormatted
                      }}</span>
                    </div>
                    <div
                      v-if="item.userName"
                      class="detail-row"
                    >
                      <span class="detail-label">Durchgeführt von:</span>
                      <span class="detail-value"
                        >{{ item.userName }} ({{ item.userDepartment }})</span
                      >
                    </div>
                    <div
                      v-if="item.serverId"
                      class="detail-row"
                    >
                      <span class="detail-label">Server:</span>
                      <span class="detail-value">
                        <a :href="serverHref(item.serverId)">
                          {{ item.serverName }}
                        </a>
                      </span>
                    </div>
                    <div
                      v-if="item.appServiceId"
                      class="detail-row"
                    >
                      <span class="detail-label">Anwendungsservice:</span>
                      <span class="detail-value">
                        <a :href="appserviceHref(item.appServiceId)">
                          {{ item.appServiceName }}
                        </a>
                      </span>
                    </div>
                    <!-- Incidents table -->
                    <div
                      v-if="jobIncidents[item.id]?.length"
                      class="detail-row"
                      style="align-items: center"
                    >
                      <span class="detail-label">Incidents:</span>
                      <div class="detail-value">
                        <v-data-table
                          :headers="getIncidentHeaders(item.id)"
                          :items="jobIncidents[item.id]"
                          :loading="incidentsLoading[item.id]"
                          density="compact"
                          class="elevation-0 border links"
                          hide-default-footer
                          :items-per-page="-1"
                        >
                          <template #item.incidentNumber="{ item: incident }">
                            <a
                              :href="incident.incidentLink"
                              target="_blank"
                              rel="noopener noreferrer"
                            >
                              {{ incident.incidentNumber }}
                            </a>
                          </template>
                          <template #item.status="{ item: incident }">
                            <incident-status-icon :status="incident.status" />
                          </template>
                          <template #item.success="{ item: incident }">
                            <v-icon
                              v-if="
                                incident.success !== null &&
                                incident.success !== undefined
                              "
                              :icon="
                                incident.success
                                  ? mdiCheckCircle
                                  : mdiCloseCircle
                              "
                              :color="incident.success ? 'success' : 'error'"
                            />
                          </template>
                          <template #item.awxJobId="{ item: incident }">
                            <a
                              v-if="incident.awxJobLink"
                              :href="incident.awxJobLink"
                              target="_blank"
                              rel="noopener noreferrer"
                            >
                              {{ incident.awxJobId ?? "AWX Job" }}
                            </a>
                            <span v-else-if="incident.awxJobId != null">
                              {{ incident.awxJobId }}
                            </span>
                            <span v-else>–</span>
                          </template>
                        </v-data-table>
                      </div>
                    </div>
                  </div>
                </common-card>

                <!-- ServiceNow section -->
                <common-card
                  v-if="item.changeRequired"
                  title="ServiceNow"
                  :is-default-expanded="false"
                  top-margin="0"
                >
                  <template #prepend-title>
                    <job-status-icon
                      :status="item.changeStatus"
                      class="mr-2"
                    />
                  </template>
                  <div class="detail-content">
                    <div
                      v-if="item.changeStartDate"
                      class="detail-row"
                    >
                      <span class="detail-label">geplante Startzeit:</span>
                      <span class="detail-value">{{
                        item.changeStartDateFormatted
                      }}</span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">ServiceNow Status:</span>
                      <div class="detail-value d-flex flex-row align-center">
                        <job-status-icon :status="item.changeStatus" />
                        <span class="ml-2">{{
                          getChangeState(
                            item.changeStatus,
                            item.status,
                            item.changeCloseStatus
                          ).title
                        }}</span>
                      </div>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">Change:</span>
                      <span class="detail-value">
                        <a
                          :href="`${item.changeLink}`"
                          target="_blank"
                          rel="noopener noreferrer"
                        >
                          {{ item.changeNumber }}
                        </a>
                      </span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">ServiceNow:</span>
                      <span class="detail-value">{{
                        item.snowApiDescription
                      }}</span>
                    </div>
                    <div
                      v-if="item.changeError"
                      class="detail-row"
                    >
                      <span class="detail-label">Fehlermeldung:</span>
                      <span class="detail-value">{{ item.changeError }}</span>
                    </div>
                  </div>
                </common-card>

                <!-- AWX section -->
                <common-card
                  v-if="item.awxJobEnabled"
                  title="AWX"
                  top-margin="0"
                  :is-default-expanded="false"
                >
                  <template #prepend-title>
                    <job-status-icon
                      :status="item.awxStatus"
                      class="mr-2"
                    />
                  </template>

                  <div class="detail-content">
                    <div class="detail-row">
                      <span class="detail-label">AWX:</span>
                      <span class="detail-value">{{
                        item.awxApiDescription
                      }}</span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">Template Typ:</span>
                      <span class="detail-value">{{
                        item.awxTemplateType
                      }}</span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">Template ID:</span>
                      <span class="detail-value links">
                        <a
                          v-if="item.awxTemplateLink"
                          :href="item.awxTemplateLink"
                          target="_blank"
                          rel="noopener noreferrer"
                        >
                          {{ item.awxTemplateId }}
                        </a>
                        <span v-else>{{ item.awxTemplateId }}</span>
                      </span>
                    </div>
                    <div
                      v-if="item.awxMcmpLabelName || item.awxMcmpLabelLink"
                      class="detail-row"
                    >
                      <span class="detail-label">AWX Label:</span>
                      <span class="detail-value links">
                        <a
                          v-if="item.awxMcmpLabelLink"
                          :href="item.awxMcmpLabelLink"
                          target="_blank"
                          rel="noopener noreferrer"
                        >
                          {{ item.awxMcmpLabelName }}
                        </a>
                        <span v-else>{{ item.awxMcmpLabelName }}</span>
                      </span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">AWX Gesamtstatus:</span>
                      <div class="detail-value">
                        <job-status-icon :status="item.awxStatus" />
                      </div>
                    </div>
                    <div
                      v-if="item.awxVariables"
                      class="detail-row"
                    >
                      <span class="detail-label">AWX Launch Request:</span>
                      <pre class="detail-value description-text">{{
                        item.awxVariables
                      }}</pre>
                    </div>
                    <div
                      v-if="!item.awxVariables && item.awxExtraVars"
                      class="detail-row"
                    >
                      <span class="detail-label">AWX ExtraVars:</span>
                      <pre class="detail-value description-text">{{
                        item.awxExtraVars
                      }}</pre>
                    </div>
                  </div>

                  <!-- All AWX jobs -->
                  <div class="mt-1">
                    <v-data-table
                      :headers="awxJobHeaders"
                      :items="jobAwxDetails[item.id]?.awxJobs ?? []"
                      :loading="awxJobsLoading[item.id]"
                      density="compact"
                      class="elevation-0 border links"
                      hide-default-footer
                      show-expand
                      :items-per-page="-1"
                      item-value="id"
                    >
                      <template #item.awxJobId="{ item: awxJob }">
                        <a
                          v-if="awxJob.awxJobLink"
                          :href="awxJob.awxJobLink"
                          target="_blank"
                          rel="noopener noreferrer"
                        >
                          {{ awxJob.awxJobName || awxJob.awxJobId }}
                        </a>
                        <span v-else>{{
                          awxJob.awxJobName || awxJob.awxJobId
                        }}</span>
                      </template>
                      <template #item.awxJobStatus="{ item: awxJob }">
                        <job-status-icon :status="awxJob.awxJobStatus" />
                      </template>
                      <template #item.awxStartDate="{ item: awxJob }">
                        {{ formatToBerlinDateTime(awxJob.awxStartDate) }}
                      </template>
                      <template #item.awxEndDate="{ item: awxJob }">
                        {{ formatToBerlinDateTime(awxJob.awxEndDate) }}
                      </template>
                      <template #item.awxDuration="{ item: awxJob }">
                        {{ formatDuration(awxJob.awxDuration) }}
                      </template>

                      <template
                        #expanded-row="{ item: awxJob, columns: awxColumns }"
                      >
                        <tr>
                          <td :colspan="awxColumns.length">
                            <div class="pa-4 node-details-expanded">
                              <div class="detail-row">
                                <span class="detail-label">Job ID:</span>
                                <span class="detail-value links">
                                  <a
                                    v-if="awxJob.awxJobLink"
                                    :href="awxJob.awxJobLink"
                                    target="_blank"
                                    rel="noopener noreferrer"
                                  >
                                    {{ awxJob.awxJobId }}
                                  </a>
                                  <span v-else>{{ awxJob.awxJobId }}</span>
                                </span>
                              </div>
                              <div class="detail-row">
                                <span class="detail-label">Template Name:</span>
                                <span class="detail-value links">
                                  <a
                                    v-if="awxJob.awxTemplateLink"
                                    :href="awxJob.awxTemplateLink"
                                    target="_blank"
                                    rel="noopener noreferrer"
                                  >
                                    {{ awxJob.awxTemplateName }}
                                  </a>
                                  <span v-else>{{
                                    awxJob.awxTemplateName
                                  }}</span>
                                </span>
                              </div>
                              <div
                                v-if="awxJob.awxJobOrg"
                                class="detail-row"
                              >
                                <span class="detail-label"
                                  >AWX Organisation:</span
                                >
                                <span class="detail-value">{{
                                  awxJob.awxJobOrg
                                }}</span>
                              </div>
                              <div class="detail-row">
                                <span class="detail-label"
                                  >AWX Job Status:</span
                                >
                                <div class="detail-value">
                                  <job-status-icon
                                    :status="awxJob.awxJobStatus"
                                  />
                                </div>
                              </div>
                              <div
                                v-if="
                                  awxJob.awxJobReturnCompleted !== null &&
                                  awxJob.awxJobReturnCompleted !== undefined
                                "
                                class="detail-row"
                              >
                                <span class="detail-label"
                                  >Job Result Completed:</span
                                >
                                <span class="detail-value">{{
                                  awxJob.awxJobReturnCompleted
                                }}</span>
                              </div>
                              <div
                                v-if="awxJob.awxJobReturnMessage"
                                class="detail-row"
                              >
                                <span class="detail-label"
                                  >Job Result Message:</span
                                >
                                <pre class="detail-value description-text">{{
                                  awxJob.awxJobReturnMessage
                                }}</pre>
                              </div>
                              <div
                                v-if="awxJob.awxJobReturnData"
                                class="detail-row"
                              >
                                <span class="detail-label"
                                  >Job Result Data:</span
                                >
                                <pre class="detail-value description-text">{{
                                  awxJob.awxJobReturnData
                                }}</pre>
                              </div>
                              <div
                                v-if="awxJob.awxJobErrorMessage"
                                class="detail-row"
                              >
                                <span class="detail-label"
                                  >AWX Fehlermeldung:</span
                                >
                                <pre class="detail-value description-text">{{
                                  awxJob.awxJobErrorMessage
                                }}</pre>
                              </div>
                              <div
                                v-if="awxJob.awxError"
                                class="detail-row"
                              >
                                <span class="detail-label">Fehlermeldung:</span>
                                <span class="detail-value">{{
                                  awxJob.awxError
                                }}</span>
                              </div>
                              <div
                                v-if="awxJob.awxArtifacts"
                                class="detail-row"
                              >
                                <span class="detail-label">Artifacts:</span>
                                <pre class="detail-value description-text">{{
                                  awxJob.awxArtifacts
                                }}</pre>
                              </div>
                            </div>

                            <!-- Nodes of this AWX job -->
                            <div
                              v-if="awxJob.awxNodes?.length"
                              class="mt-1 node-table-indent"
                            >
                              <v-data-table
                                v-model:expanded="expandedNodes[awxJob.id ?? 0]"
                                :headers="nodeHeaders"
                                :items="awxJob.awxNodes"
                                density="compact"
                                class="elevation-0 border links"
                                hide-default-footer
                                :items-per-page="-1"
                                show-expand
                                item-value="nodeAlias"
                              >
                                <template
                                  #item.data-table-expand="{
                                    internalItem,
                                    isExpanded,
                                    toggleExpand,
                                    item: node,
                                  }"
                                >
                                  <v-btn
                                    v-if="node.jobStatus !== 'not executed'"
                                    :icon="
                                      isExpanded(internalItem)
                                        ? '$collapse'
                                        : '$expand'
                                    "
                                    variant="text"
                                    density="comfortable"
                                    @click="toggleExpand(internalItem)"
                                  ></v-btn>
                                </template>
                                <template #item.nodeAlias="{ item: node }">
                                  <div
                                    :style="{
                                      paddingLeft:
                                        Math.max(0, (node.jobDepth || 0) - 1) *
                                          20 +
                                        'px',
                                    }"
                                  >
                                    <span v-if="(node.jobDepth || 0) > 0"
                                      >└─
                                    </span>
                                    <a
                                      v-if="node.jobAwxLink"
                                      :href="node.jobAwxLink"
                                      target="_blank"
                                      rel="noopener noreferrer"
                                    >
                                      {{ node.nodeAlias }}
                                    </a>
                                    <span v-else>{{ node.nodeAlias }}</span>
                                  </div>
                                </template>
                                <template #item.jobStatus="{ item: node }">
                                  <div
                                    style="display: flex; align-items: center"
                                  >
                                    <job-status-icon :status="node.jobStatus" />
                                    <v-tooltip
                                      v-if="node.jobIsRootCause"
                                      text="Root Cause"
                                    >
                                      <template
                                        #activator="{ props: activatorProps }"
                                      >
                                        <v-icon
                                          v-bind="activatorProps"
                                          :icon="mdiCheckCircle"
                                          color="error"
                                          class="ml-1"
                                        />
                                      </template>
                                    </v-tooltip>
                                  </div>
                                </template>
                                <template
                                  #item.jobReturnMessage="{ item: node }"
                                >
                                  <v-tooltip
                                    v-if="
                                      node.jobReturnMessage &&
                                      node.jobReturnMessage.length > 10
                                    "
                                    :text="node.jobReturnMessage"
                                  >
                                    <template
                                      #activator="{ props: activatorProps }"
                                    >
                                      <span v-bind="activatorProps">{{
                                        truncateString(
                                          node.jobReturnMessage,
                                          10
                                        )
                                      }}</span>
                                    </template>
                                  </v-tooltip>
                                  <span v-else>{{
                                    node.jobReturnMessage
                                  }}</span>
                                </template>
                                <template
                                  #item.jobErrorMessage="{ item: node }"
                                >
                                  <v-tooltip
                                    v-if="
                                      node.jobErrorMessage &&
                                      node.jobErrorMessage.length > 10
                                    "
                                    :text="node.jobErrorMessage"
                                  >
                                    <template
                                      #activator="{ props: activatorProps }"
                                    >
                                      <span v-bind="activatorProps">{{
                                        truncateString(node.jobErrorMessage, 10)
                                      }}</span>
                                    </template>
                                  </v-tooltip>
                                  <span v-else>{{ node.jobErrorMessage }}</span>
                                </template>
                                <template #item.jobStarted="{ item: node }">
                                  {{ formatToBerlinDateTime(node.jobStarted) }}
                                </template>
                                <template #item.jobFinished="{ item: node }">
                                  {{ formatToBerlinDateTime(node.jobFinished) }}
                                </template>
                                <template #item.jobDuration="{ item: node }">
                                  {{ formatDuration(node.jobDuration) }}
                                </template>
                                <template
                                  #item.jobReturnCompleted="{ item: node }"
                                >
                                  <v-tooltip
                                    v-if="node.jobReturnCompleted !== null"
                                    :text="
                                      node.jobReturnCompleted ? 'true' : 'false'
                                    "
                                  >
                                    <template
                                      #activator="{ props: activatorProps }"
                                    >
                                      <v-icon
                                        v-bind="activatorProps"
                                        :icon="
                                          node.jobReturnCompleted
                                            ? mdiCheckCircle
                                            : mdiCloseCircle
                                        "
                                        :color="
                                          node.jobReturnCompleted
                                            ? 'success'
                                            : 'error'
                                        "
                                      />
                                    </template>
                                  </v-tooltip>
                                </template>
                                <template
                                  #expanded-row="{
                                    item: node,
                                    columns: nodeColumns,
                                  }"
                                >
                                  <tr>
                                    <td :colspan="nodeColumns.length">
                                      <div class="pa-4 node-details-expanded">
                                        <div
                                          v-if="node.awxDescription"
                                          class="detail-row"
                                        >
                                          <span class="detail-label">AWX:</span>
                                          <span class="detail-value">{{
                                            node.awxDescription
                                          }}</span>
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label">Job:</span>
                                          <span class="detail-value links">
                                            <a
                                              v-if="node.jobAwxLink"
                                              :href="node.jobAwxLink"
                                              target="_blank"
                                              rel="noopener noreferrer"
                                            >
                                              {{ node.jobId }}
                                            </a>
                                            <span v-else>{{ node.jobId }}</span>
                                          </span>
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >Template ID:</span
                                          >
                                          <span class="detail-value links">
                                            <a
                                              v-if="node.templateLink"
                                              :href="node.templateLink"
                                              target="_blank"
                                              rel="noopener noreferrer"
                                            >
                                              {{ node.templateId }}
                                            </a>
                                            <span v-else>{{
                                              node.templateId
                                            }}</span>
                                          </span>
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >AWX-Startzeit:</span
                                          >
                                          <span class="detail-value">
                                            {{
                                              formatToBerlinDateTime(
                                                node.jobStarted
                                              )
                                            }}</span
                                          >
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >AWX-Endzeit:</span
                                          >
                                          <span class="detail-value">
                                            {{
                                              formatToBerlinDateTime(
                                                node.jobFinished
                                              )
                                            }}</span
                                          >
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >AWX-Laufzeit:</span
                                          >
                                          <span class="detail-value">{{
                                            formatDuration(node.jobDuration)
                                          }}</span>
                                        </div>
                                        <div
                                          v-if="node.jobDepth === 0"
                                          class="detail-row"
                                        >
                                          <span class="detail-label"
                                            >AWX Gesamtstatus:</span
                                          >
                                          <div class="detail-value">
                                            <job-status-icon
                                              :status="node.awxStatus"
                                            />
                                          </div>
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >AWX Job Status:</span
                                          >
                                          <div class="detail-value">
                                            <job-status-icon
                                              :status="node.jobStatus"
                                            />
                                          </div>
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >Job Result Completed:</span
                                          >
                                          <span class="detail-value">{{
                                            node.jobReturnCompleted
                                          }}</span>
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >Job Result Message:</span
                                          >
                                          <pre class="description-text">{{
                                            node.jobReturnMessage
                                          }}</pre>
                                        </div>
                                        <div class="detail-row">
                                          <span class="detail-label"
                                            >Job Result Data:</span
                                          >
                                          <pre class="description-text">{{
                                            node.jobReturnData
                                          }}</pre>
                                        </div>
                                        <div
                                          v-if="node.jobErrorMessage"
                                          class="detail-row"
                                        >
                                          <span class="detail-label"
                                            >Error:</span
                                          >
                                          <pre class="description-text">{{
                                            node.jobErrorMessage
                                          }}</pre>
                                        </div>
                                        <div
                                          v-if="
                                            node.jobDepth === 0 &&
                                            node.awxLaunchRequest
                                          "
                                          class="detail-row"
                                        >
                                          <span class="detail-label"
                                            >AWX Launch Request:</span
                                          >
                                          <pre class="description-text">{{
                                            node.awxLaunchRequest
                                          }}</pre>
                                        </div>
                                        <div
                                          v-if="
                                            node.jobExtraVars &&
                                            ((node.jobDepth === 0 &&
                                              !node.awxLaunchRequest) ||
                                              (node.jobDepth ?? 0) > 0)
                                          "
                                          class="detail-row"
                                        >
                                          <span class="detail-label"
                                            >ExtraVars:</span
                                          >
                                          <pre class="description-text">{{
                                            node.jobExtraVars
                                          }}</pre>
                                        </div>
                                        <div
                                          v-if="node.jobArtifacts"
                                          class="detail-row"
                                        >
                                          <span class="detail-label"
                                            >Artifacts:</span
                                          >
                                          <pre class="description-text">{{
                                            node.jobArtifacts
                                          }}</pre>
                                        </div>
                                      </div>
                                    </td>
                                  </tr>
                                </template>
                              </v-data-table>
                            </div>
                          </td>
                        </tr>
                      </template>
                    </v-data-table>
                  </div>
                </common-card>

                <!-- Discovery / Tagging section -->
                <common-card
                  v-if="item.taggingAction"
                  :model-value="ciSectionExpanded[item.id] ?? false"
                  title="Discovery / Tagging"
                  :is-default-expanded="false"
                  top-margin="0"
                  @update:model-value="ciSectionExpanded[item.id] = $event"
                >
                  <template #prepend-title>
                    <job-status-icon
                      :status="item.quickdiscoveryStatus"
                      class="mr-2"
                    />
                  </template>
                  <div class="detail-content">
                    <div class="detail-row">
                      <span class="detail-label">CI-Typ:</span>
                      <span class="detail-value">{{
                        formatTaggingAction(item.taggingAction)
                      }}</span>
                    </div>
                    <div
                      v-if="item.hostname"
                      class="detail-row"
                    >
                      <span class="detail-label">Hostname:</span>
                      <span class="detail-value">{{ item.hostname }}</span>
                    </div>
                    <div
                      v-if="item.ip"
                      class="detail-row"
                    >
                      <span class="detail-label">IP:</span>
                      <span class="detail-value">{{ item.ip }}</span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">Discovery Status:</span>
                      <span class="detail-value">
                        <job-status-icon :status="item.quickdiscoveryStatus" />
                      </span>
                    </div>
                    <div class="detail-row">
                      <span class="detail-label">Tagging Status:</span>
                      <span class="detail-value">
                        <job-status-icon :status="item.taggingStatus" />
                      </span>
                    </div>

                    <div class="mt-3">
                      <v-data-table
                        :headers="ciHeaders"
                        :items="jobCis[item.id] ?? []"
                        :loading="jobCisLoading[item.id]"
                        density="compact"
                        class="elevation-0 border links"
                        hide-default-footer
                        :items-per-page="-1"
                        item-value="id"
                      >
                        <template #item.snowName="{ item: ci }">
                          <a
                            v-if="ci.snowLink"
                            :href="ci.snowLink"
                            target="_blank"
                            rel="noopener noreferrer"
                          >
                            {{ ci.snowName || ci.snowSysId }}
                          </a>
                          <span v-else>{{ ci.snowName || ci.snowSysId }}</span>
                        </template>
                        <template #item.discoveryStatus="{ item: ci }">
                          <job-status-icon :status="ci.discoveryStatus" />
                        </template>
                        <template #item.taggingStatus="{ item: ci }">
                          <job-status-icon :status="ci.taggingStatus" />
                        </template>
                        <template #item.discoveryError="{ item: ci }">
                          <v-tooltip
                            v-if="ci.discoveryError"
                            :text="ci.discoveryError"
                          >
                            <template #activator="{ props: activatorProps }">
                              <span v-bind="activatorProps">{{
                                truncateString(ci.discoveryError, 20)
                              }}</span>
                            </template>
                          </v-tooltip>
                          <span v-else>–</span>
                        </template>
                        <template #item.taggingError="{ item: ci }">
                          <v-tooltip
                            v-if="ci.taggingError"
                            :text="ci.taggingError"
                          >
                            <template #activator="{ props: activatorProps }">
                              <span v-bind="activatorProps">{{
                                truncateString(ci.taggingError, 20)
                              }}</span>
                            </template>
                          </v-tooltip>
                          <span v-else>–</span>
                        </template>
                        <template #item.discoveredAt="{ item: ci }">
                          {{
                            ci.discoveredAt
                              ? formatToBerlinDateTime(ci.discoveredAt)
                              : "–"
                          }}
                        </template>
                        <template #item.taggedAt="{ item: ci }">
                          {{
                            ci.taggedAt
                              ? formatToBerlinDateTime(ci.taggedAt)
                              : "–"
                          }}
                        </template>
                        <template #no-data>
                          <v-row>
                            <v-col>Keine CIs gefunden.</v-col>
                          </v-row>
                        </template>
                      </v-data-table>
                    </div>
                  </div>
                </common-card>
              </div>
            </v-card>
          </td>
        </tr>
      </template>
      <!-- eslint-disable-next-line vue/valid-v-slot -->
      <template #item.status="{ item }">
        <v-tooltip
          location="top"
          :text="getJobStatusTooltip(item.status)"
        >
          <template #activator="{ props: activatorProps }">
            <div v-bind="activatorProps">
              <job-status-icon
                :status="item.status"
                :overall="true"
                hide-tooltip
              />
            </div>
          </template>
        </v-tooltip>
      </template>
      <template #item.id="{ item }">
        <div
          style="display: flex; align-items: center"
          class="links"
        >
          <a
            v-if="linkJobsToAppservice && item.appServiceId"
            :href="appserviceJobHref(item.appServiceId, item.id)"
            @click.stop
            >{{ item.id }}</a
          >
          <span v-else>{{ item.id }}</span>
          <v-tooltip
            :text="item.awxTemplateType === 'workflow' ? 'Workflow' : 'Job'"
          >
            <template #activator="{ props: activatorProps }">
              <v-icon
                v-bind="activatorProps"
                size="x-small"
                class="ml-1"
                :icon="item.awxTemplateType === 'workflow' ? mdiCogs : mdiCog"
              />
            </template>
          </v-tooltip>
        </div>
      </template>
      <template #item.createdAt="{ item }">
        {{ item.createdAtFormatted }}
      </template>
      <!-- eslint-disable-next-line vue/valid-v-slot -->
      <template #item.changeStartDate="{ item }">
        {{ item.changeStartDateFormatted }}
      </template>
    </component>
  </common-card>
</template>

<script setup lang="ts">
import type JobAwxDetails from "@/types/JobAwxDetails";
import type JobCiDetails from "@/types/JobCiDetails";
import type JobIncidentSummary from "@/types/JobIncidentSummary";
import type JobList from "@/types/JobList";

import {
  mdiArrowDown,
  mdiArrowUp,
  mdiCheckCircle,
  mdiCloseCircle,
  mdiCog,
  mdiCogs,
  mdiRefresh,
} from "@mdi/js";
import { computed, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { VDataTable, VDataTableServer } from "vuetify/components";

import jobService from "@/api/jobService";
import CommonCard from "@/components/common/CommonCard.vue";
import IncidentStatusIcon from "@/components/common/IncidentStatusIcon.vue";
import JobStatusIcon from "@/components/common/JobStatusIcon.vue";
import WorkflowStatus from "@/components/common/WorkflowStatus.vue";
import { taggingActionOptions } from "@/types/TaggingAction";
import { getChangeState } from "@/util/changeStatus";
import { formatDuration, formatToBerlinDateTime } from "@/util/formatter";
import { getJobStatusTooltip, getOverallStatusLabel } from "@/util/jobStatus";

const props = withDefaults(
  defineProps<{
    type: string;
    history: JobList[];
    loading: boolean;
    headers: { title: string; key: string; [key: string]: unknown }[];
    page: number;
    itemsPerPage: number;
    serverSide?: boolean;
    totalItems?: number;
    itemsPerPageOptions?: number[];
    title?: string;
    showRefresh?: boolean;
    refreshIcon?: string;
    jobIdToExpand?: number | null;
    linkJobsToAppservice?: boolean;
  }>(),
  {
    serverSide: false,
    totalItems: 0,
    itemsPerPageOptions: () => [10, 25, 50, 100],
    showRefresh: false,
    refreshIcon: mdiRefresh,
    title: undefined,
    jobIdToExpand: null,
    linkJobsToAppservice: false,
  }
);

const emit = defineEmits<{
  (e: "update:page" | "update:itemsPerPage", value: number): void;
  (e: "update:sortBy", sortBy: string): void;
  (e: "update:sortDesc", sortDesc: boolean): void;
  (e: "update:sort", sort: { by: string; desc: boolean }): void;
  (e: "refresh"): void;
}>();

const expanded = ref<string[]>([]);
const expandedNodes = ref<Record<number, string[]>>({});
const router = useRouter();

function getHistoryItemKey(item: Pick<JobList, "id">) {
  return String(item.id);
}

watch(
  () => [props.jobIdToExpand, props.history] as const,
  ([jobId, history]) => {
    if (jobId === null) return;
    if (!history.some((job) => job.id === jobId)) {
      expanded.value = [];
      return;
    }
    expanded.value = [String(jobId)];
  },
  { immediate: true }
);

function serverHref(serverId: number) {
  return router.resolve({
    path: `/server/${serverId}`,
  }).href;
}

function appserviceHref(appserviceId: number) {
  return router.resolve({
    path: `/appservice/${appserviceId}`,
  }).href;
}

function appserviceJobHref(appserviceId: number, jobId: number) {
  return router.resolve({
    path: `/appservice/${appserviceId}`,
    query: { tab: "History", jobId: String(jobId) },
  }).href;
}

const formattedHistory = computed(() =>
  props.history.map((job) => ({
    ...job,
    createdAtFormatted: job.createdAt
      ? formatToBerlinDateTime(job.createdAt)
      : "",
    createdAtDate: job.createdAt ? new Date(job.createdAt) : null,
    changeStartDateFormatted: job.changeStartDate
      ? formatToBerlinDateTime(job.changeStartDate)
      : "",
    awxStartDateFormatted: job.awxStartDate
      ? formatToBerlinDateTime(job.awxStartDate)
      : "",
    awxEndDateFormatted: job.awxEndDate
      ? formatToBerlinDateTime(job.awxEndDate)
      : "",
  }))
);

const nodeHeaders = [
  { title: "Name", key: "nodeAlias" },
  { title: "Typ", key: "templateType" },
  { title: "Org", key: "jobOrg" },
  { title: "Status", key: "jobStatus" },
  { title: "Completed", key: "jobReturnCompleted" },
  { title: "Message", key: "jobReturnMessage" },
  { title: "Error", key: "jobErrorMessage" },
  //{ title: "Start", key: "jobStarted" },
  //{ title: "Ende", key: "jobFinished" },
  { title: "Dauer", key: "jobDuration" },
] as const;

const incidentHeaders = [
  { title: "Nummer", key: "incidentNumber", width: "10%" },
  { title: "Quelle", key: "sourceType", width: "10%" },
  { title: "Status", key: "status", width: "10%" },
  { title: "Erfolgreich", key: "success", width: "10%" },
  {
    title: "Abschlussnotiz",
    key: "closeNotes",
    width: "100%",
    minWidth: "200px",
  },
];

const awxJobColumnHeader = {
  title: "AWX-Job",
  key: "awxJobId",
  sortable: false,
  width: "10%",
};

const jobIncidents = ref<Record<number, JobIncidentSummary[]>>({});
const incidentsLoading = ref<Record<number, boolean>>({});
const pendingIncidentReload = new Set<number>();
const incidentDetailsVersion = new Map<number, number>();

function hasAwxJobInfo(jobId: number): boolean {
  return (jobIncidents.value[jobId] ?? []).some(
    (incident: JobIncidentSummary) =>
      incident.awxJobId != null || !!incident.awxJobLink
  );
}

function getIncidentHeaders(jobId: number) {
  if (!hasAwxJobInfo(jobId)) return incidentHeaders;
  const sourceIndex = incidentHeaders.findIndex(
    (header) => header.key === "sourceType"
  );
  const insertAt = sourceIndex < 0 ? incidentHeaders.length : sourceIndex + 1;
  return [
    ...incidentHeaders.slice(0, insertAt),
    awxJobColumnHeader,
    ...incidentHeaders.slice(insertAt),
  ];
}

const sortBy = ref<string>("id");
const sortDesc = ref<boolean>(true);

const jobAwxDetails = ref<Record<number, JobAwxDetails>>({});
const awxJobsLoading = ref<Record<number, boolean>>({});
const pendingAwxReload = new Set<number>();
const awxDetailsVersion = new Map<number, number>();

const awxJobHeaders = [
  { title: "AWX Job", key: "awxJobId" },
  { title: "Status", key: "awxJobStatus" },
  { title: "Startzeit", key: "awxStartDate" },
  { title: "Endzeit", key: "awxJobEndDate" },
  { title: "Laufzeit", key: "awxDuration" },
];

const ciHeaders = [
  { title: "CI", key: "snowName" },
  { title: "SysID", key: "snowSysId" },
  { title: "Discovery-Status", key: "discoveryStatus" },
  { title: "Discovery-Versuche", key: "discoveryAttempts" },
  { title: "Discovery-Fehler", key: "discoveryError" },
  { title: "Discovery am", key: "discoveredAt" },
  { title: "Tagging-Status", key: "taggingStatus" },
  { title: "Tagging-Versuche", key: "taggingAttempts" },
  { title: "Tagging-Fehler", key: "taggingError" },
  { title: "Tagging am", key: "taggedAt" },
  { title: "Appservice", key: "appserviceNumber" },
] as const;

function invalidateAwxJob(jobId: number) {
  jobAwxDetails.value = Object.fromEntries(
    Object.entries(jobAwxDetails.value).filter(([key]) => Number(key) !== jobId)
  );

  pendingAwxReload.delete(jobId);

  awxDetailsVersion.set(jobId, (awxDetailsVersion.get(jobId) ?? 0) + 1);
  pruneExpandedNodes();
}

/**
 * Removes expanded-node state for AWX jobs that are no longer present in
 * any cached AWX detail so stale expansion state does not accumulate.
 */
function pruneExpandedNodes() {
  const referencedAwxJobIds = new Set<number>();
  Object.values(jobAwxDetails.value).forEach((details) => {
    (details.awxJobs ?? []).forEach((awxJob) => {
      if (awxJob.id != null) referencedAwxJobIds.add(awxJob.id);
    });
  });

  expandedNodes.value = Object.fromEntries(
    Object.entries(expandedNodes.value).filter(([key]) =>
      referencedAwxJobIds.has(Number(key))
    )
  );
}

function loadAwxJobs(jobId: number, force = false) {
  if (awxJobsLoading.value[jobId]) {
    // Remember the forced reload and run it once the running request settles
    if (force) pendingAwxReload.add(jobId);
    return;
  }
  if (!force && jobAwxDetails.value[jobId]) return;
  awxJobsLoading.value[jobId] = true;

  const requestVersion = (awxDetailsVersion.get(jobId) ?? 0) + 1;
  awxDetailsVersion.set(jobId, requestVersion);

  const fetchLoading = ref(false);
  jobService
    .getAwxJobs(fetchLoading, jobId)
    .then((details) => {
      // Drop responses whose cache entry was invalidated in the meantime
      if (awxDetailsVersion.get(jobId) === requestVersion) {
        jobAwxDetails.value[jobId] = details;
        pruneExpandedNodes();
      }
    })
    .catch((error) => {
      console.debug("Failed to load AWX jobs:", error);
    })
    .finally(() => {
      awxJobsLoading.value[jobId] = false;
      if (pendingAwxReload.delete(jobId)) {
        loadAwxJobs(jobId, true);
      }
    });
}

const jobCis = ref<Record<number, JobCiDetails[]>>({});
const jobCisLoading = ref<Record<number, boolean>>({});
const pendingJobCiReload = new Set<number>();
const jobCiVersion = new Map<number, number>();
const ciSectionExpanded = ref<Record<number, boolean>>({});

function invalidateJobCis(jobId: number) {
  jobCis.value = Object.fromEntries(
    Object.entries(jobCis.value).filter(([key]) => Number(key) !== jobId)
  );
  pendingJobCiReload.delete(jobId);
  jobCiVersion.set(jobId, (jobCiVersion.get(jobId) ?? 0) + 1);
}

function loadJobCis(jobId: number, force = false) {
  if (jobCisLoading.value[jobId]) {
    // Remember the forced reload and run it once the running request settles
    if (force) pendingJobCiReload.add(jobId);
    return;
  }
  if (!force && jobCis.value[jobId]) return;
  jobCisLoading.value[jobId] = true;

  const requestVersion = (jobCiVersion.get(jobId) ?? 0) + 1;
  jobCiVersion.set(jobId, requestVersion);

  const fetchLoading = ref(false);
  jobService
    .getJobCis(fetchLoading, jobId)
    .then((cis) => {
      // Drop responses whose cache entry was invalidated in the meantime
      if (jobCiVersion.get(jobId) === requestVersion) {
        // Backend serializes CI status enums in upper case, while the
        // shared status icon uses the lower-case enum values
        jobCis.value[jobId] = cis.map((ci) => ({
          ...ci,
          discoveryStatus: ci.discoveryStatus.toLowerCase(),
          taggingStatus: ci.taggingStatus.toLowerCase(),
        }));
      }
    })
    .catch((error) => {
      console.debug("Failed to load job CIs:", error);
    })
    .finally(() => {
      jobCisLoading.value[jobId] = false;
      if (pendingJobCiReload.delete(jobId)) {
        loadJobCis(jobId, true);
      }
    });
}

watch(
  expanded,
  (newExpanded) => {
    newExpanded.forEach((id) => {
      const numericId = parseInt(id, 10);
      loadAwxJobs(numericId);

      if (!jobIncidents.value[numericId]) {
        loadIncidents(numericId);
      }

      // Load CIs when the row re-opens and Discovery/Tagging was expanded
      if (ciSectionExpanded.value[numericId]) {
        loadJobCis(numericId);
      }
    });
  },
  { immediate: true }
);

watch(
  ciSectionExpanded,
  (state) => {
    Object.entries(state).forEach(([jobId, isExpanded]) => {
      const numericId = Number(jobId);
      if (isExpanded && expanded.value.includes(String(numericId))) {
        loadJobCis(numericId);
      }
    });
  },
  { deep: true }
);

/**
 * After a history refresh (auto refresh or refresh button) reload the detail
 * data of all currently expanded rows. Cached details of rows that are no
 * longer displayed, or that are displayed but collapsed, are dropped so they
 * are fetched fresh when they are expanded again.
 */
function reloadExpandedDetails() {
  const visibleIds = new Set(props.history.map((job) => job.id));
  const expandedIds = new Set(
    expanded.value
      .map((id) => parseInt(id, 10))
      .filter((id) => !Number.isNaN(id))
  );

  // Job CIs are only loaded while the Discovery/Tagging card is expanded
  const openCiIds = new Set(
    Object.entries(ciSectionExpanded.value)
      .filter(([, isOpen]) => isOpen)
      .map(([jobId]) => Number(jobId))
  );

  Object.keys(jobCis.value).forEach((key) => {
    const id = Number(key);
    if (!visibleIds.has(id) || !expandedIds.has(id) || !openCiIds.has(id)) {
      invalidateJobCis(id);
    }
  });

  Object.keys(jobCisLoading.value).forEach((key) => {
    const id = Number(key);
    if (
      jobCisLoading.value[id] &&
      (!visibleIds.has(id) || !expandedIds.has(id) || !openCiIds.has(id))
    ) {
      jobCiVersion.set(id, (jobCiVersion.get(id) ?? 0) + 1);
    }
  });

  jobCis.value = Object.fromEntries(
    Object.entries(jobCis.value).filter(([key]) => {
      const id = Number(key);
      return visibleIds.has(id) && expandedIds.has(id) && openCiIds.has(id);
    })
  );

  openCiIds.forEach((id) => {
    if (visibleIds.has(id) && expandedIds.has(id)) {
      loadJobCis(id, true);
    }
  });

  Object.keys(jobAwxDetails.value).forEach((key) => {
    const id = Number(key);
    if (!visibleIds.has(id) || !expandedIds.has(id)) {
      invalidateAwxJob(id);
    }
  });

  // Invalidate in-flight requests whose job got collapsed or removed
  Object.keys(awxJobsLoading.value).forEach((key) => {
    const id = Number(key);
    if (
      awxJobsLoading.value[id] &&
      (!visibleIds.has(id) || !expandedIds.has(id))
    ) {
      awxDetailsVersion.set(id, (awxDetailsVersion.get(id) ?? 0) + 1);
    }
  });

  Object.keys(jobIncidents.value).forEach((key) => {
    const id = Number(key);
    if (!visibleIds.has(id) || !expandedIds.has(id)) {
      incidentDetailsVersion.set(id, (incidentDetailsVersion.get(id) ?? 0) + 1);
      pendingIncidentReload.delete(id);
    }
  });

  jobIncidents.value = Object.fromEntries(
    Object.entries(jobIncidents.value).filter(([key]) => {
      const id = Number(key);
      return visibleIds.has(id) && expandedIds.has(id);
    })
  );

  expandedIds.forEach((id) => {
    if (!visibleIds.has(id)) return;
    loadAwxJobs(id, true);
    void loadIncidents(id, true);
  });
}

watch(() => props.history, reloadExpandedDetails);

async function loadIncidents(jobId: number, force = false) {
  if (incidentsLoading.value[jobId]) {
    if (force) pendingIncidentReload.add(jobId);
    return;
  }

  const requestVersion = (incidentDetailsVersion.get(jobId) ?? 0) + 1;
  incidentDetailsVersion.set(jobId, requestVersion);

  const loadingRef = ref(false);
  incidentsLoading.value[jobId] = true;

  try {
    const incidents = await jobService.getJobIncidents(loadingRef, jobId);

    if (incidentDetailsVersion.get(jobId) === requestVersion) {
      jobIncidents.value = {
        ...jobIncidents.value,
        [jobId]: incidents,
      };
    }
  } catch (error) {
    console.debug("Failed to load job incidents:", error);
  } finally {
    incidentsLoading.value[jobId] = false;
    if (pendingIncidentReload.delete(jobId)) {
      void loadIncidents(jobId, true);
    }
  }
}

function truncateString(str: string | null, num: number) {
  if (!str) return "";
  if (str.length <= num) {
    return str;
  }
  return str.slice(0, num) + "...";
}

function setSort(key: string) {
  if (sortBy.value === key) {
    if (sortDesc.value) {
      sortBy.value = "";
      sortDesc.value = false;
    } else {
      sortDesc.value = true;
    }
  } else {
    sortBy.value = key;
    sortDesc.value = false;
  }
  emit("update:sortBy", sortBy.value);
  emit("update:sortDesc", sortDesc.value);
  emit("update:sort", { by: sortBy.value, desc: sortDesc.value });
}

function formatTaggingAction(
  action: JobList["taggingAction"] | JobCiDetails["taggingAction"]
) {
  return taggingActionOptions.find((o) => o.key === action)?.text ?? "–";
}
</script>

<!--suppress CssUnresolvedCustomProperty -->
<style scoped>
.details-table {
  width: 100%;
}

.detail-section-title {
  font-weight: bold;
  margin-bottom: 8px;
  color: rgb(var(--v-theme-primary));
}

.detail-content {
  margin-left: 16px;
}

.detail-row {
  display: flex;
  align-items: flex-start;
  margin-bottom: 0;
  min-height: 16px;
}

.detail-row:last-child {
  margin-bottom: 0;
}

.detail-label {
  width: 200px;
  min-width: 200px;
  text-align: right;
  font-weight: bold;
  padding-right: 16px;
  flex-shrink: 0;
}

.detail-value {
  flex: 1;
  text-align: left;
}

.description-text {
  white-space: pre-wrap;
  word-break: break-word;
}

.detail-value a {
  color: #1976d2;
  text-decoration: none;
}

.detail-value a:hover {
  text-decoration: underline;
}

.icon-grey-bg {
  background-color: grey;
  color: rgb(var(--v-theme-bg_icon)) !important;
  border-radius: 50%;
  font-size: 18px;
  text-align: center;
}

.icon-blue-bg {
  background-color: rgb(var(--v-theme-accent));
  color: rgb(var(--v-theme-bg_icon)) !important;
  border-radius: 50%;
  font-size: 18px;
  text-align: center;
}

.status-icon {
  display: flex;
  background-color: rgb(var(--v-theme-bg_icon));
  align-items: center;
  justify-content: center;
  width: 15px !important;
  flex-shrink: 0;
}

.round-icon {
  height: 15px !important;
  border-radius: 50%;
}

.square-icon {
  height: 12px !important;
}

:deep(.v-data-table.border td),
:deep(.v-data-table.border th) {
  padding: 0 2px !important;
}

.node-details-expanded {
  background-color: rgba(var(--v-theme-on-surface), 0.05);
  color: rgb(var(--v-theme-on-surface));
}

.node-table-indent {
  margin-left: 24px;
  padding-left: 8px;
}
</style>
