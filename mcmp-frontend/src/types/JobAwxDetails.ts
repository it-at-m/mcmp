import type AwxJobDetails from "@/types/AwxJobDetails";

export default class JobAwxDetails {
  constructor(
    public awxStatus: string | null,
    public awxJobs: AwxJobDetails[]
  ) {}
}
