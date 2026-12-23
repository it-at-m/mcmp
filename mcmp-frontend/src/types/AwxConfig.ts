import type { BaseIntegrationConfig } from "./BaseIntegrationConfig";

export interface AwxConfig extends BaseIntegrationConfig {
  type: "awx";
  enabled: boolean;
  apiUsername: string;
  apiPassword?: string;
  maxJobsPerMinute?: number;
  capacityGreedinessPct?: number;
  syntheticPerJobCapacity?: number;
  mcmpAwxOrganizationId?: number;
  selfTestWorkflowTemplateId?: number;
  selfTestEnabled: boolean;
}
