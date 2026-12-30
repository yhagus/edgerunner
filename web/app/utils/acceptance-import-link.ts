export function importsLink(projectId: string): string {
  return `/projects/${projectId}/user-acceptance/imports`
}

export function importLink(projectId: string, importId: string): string {
  return `${importsLink(projectId)}/${importId}`
}
