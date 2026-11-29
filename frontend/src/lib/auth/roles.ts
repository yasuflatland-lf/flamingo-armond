// Frontend single source of truth for system role names, mirroring AdminRoleName,
// GeneralRoleName, and Role.IsSystem in backend/internal/domain/role.go.
// The backend blocks renaming and deleting system roles; the UI mirrors that guard.
export const ADMIN_ROLE_NAME = "admin" as const;
export const GENERAL_ROLE_NAME = "general" as const;
export const SYSTEM_ROLE_NAMES: ReadonlySet<string> = new Set([ADMIN_ROLE_NAME, GENERAL_ROLE_NAME]);

export function isSystemRoleName(name: string): boolean {
  return SYSTEM_ROLE_NAMES.has(name);
}
