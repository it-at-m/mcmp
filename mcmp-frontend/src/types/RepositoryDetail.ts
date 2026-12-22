import type { RepositoryLockStatus } from "@/types/Repository";

export interface RepositoryAppserviceRef {
  id: number;
  name: string;
}

export interface RepositoryDetail {
  id: number;
  name: string;
  snowName: string | null;
  snowSysId: string | null;
  snowSysClass: string | null;
  snowLastDiscovered: string | null;
  repositoryUrl: string | null;
  lockStatus: RepositoryLockStatus;
  isFavorite: boolean;
  appservices: RepositoryAppserviceRef[];
  canEdit: boolean;
}
