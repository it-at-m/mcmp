import type AwxNodeHierarchy from "@/types/AwxNodeHierarchy";

export default class AwxJobDetails {
  constructor(
    public id: number | null,
    public awxJobId: number | null,
    public awxJobLink: string | null,
    public awxJobName: string | null,
    public awxJobStatus: string | null,
    public awxJobFailed: boolean | null,
    public awxJobReturnCompleted: boolean | null,
    public awxJobReturnMessage: string | null,
    public awxJobReturnData: string | null,
    public awxJobOrg: string | null,
    public awxJobErrorMessage: string | null,
    public awxJobArtifacts: string | null,
    public awxArtifacts: string | null,
    public awxTemplateName: string | null,
    public awxTemplateLink: string | null,
    public awxStartDate: string | null,
    public awxEndDate: string | null,
    public awxDuration: number | null,
    public awxError: string | null,
    public awxNodes: AwxNodeHierarchy[] = []
  ) {}
}
