export interface AdminUser {
  id: number;
  username: string;
  department: string;
  admin: boolean;
  adminNotes: string | null;
}
