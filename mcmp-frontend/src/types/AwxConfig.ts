import type { AwxTemplateType } from "./AwxTemplateType";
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
  selfTestTemplateId?: number;
  selfTestTemplateType: AwxTemplateType;
  selfTestEnabled: boolean;
}
