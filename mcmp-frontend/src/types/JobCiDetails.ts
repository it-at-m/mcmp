export default interface JobCiDetails {
  id: number;
  snowName: string | null;
  snowSysId: string;
  snowSysClass: string | null;
  snowLink: string | null;
  taggingStatus: string;
  taggingAction: string;
  taggingAttempts: number;
  taggingError: string | null;
  taggedAt: string | null;
  discoveredAt: string | null;
  discoveryStatus: string;
  discoveryAttempts: number;
  discoveryError: string | null;
  appserviceNumber: string | null;
}
