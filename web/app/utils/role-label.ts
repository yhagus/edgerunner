const systemRoleLabels: Record<string, string> = {
  admin: 'Admin',
  qa_engineer: 'QA Engineer',
  viewer: 'Viewer',
}

/** Custom roles have no other label than their name. */
export function roleLabel(roleName: string): string {
  return systemRoleLabels[roleName] ?? roleName
}
