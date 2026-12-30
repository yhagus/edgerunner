/** A permission name from internal/biz/permission.go, such as `projects:create`. */
export type Permission = `${string}:${string}`

export interface ResourcePermissions {
  /** Readable name of what the actions apply to, such as "Git credentials". */
  resource: string
  actions: string[]
}

/** Actions whose name alone does not say what they allow. */
const actionLabels: Record<string, string> = {
  'user_acceptance:assign': 'assign responsibilities',
}

/** Groups permission names by what they apply to, in the given order. */
export function groupPermissions(permissions: string[]): ResourcePermissions[] {
  const byResource = Map.groupBy(permissions, (name) => name.split(':')[0] ?? name)
  return [...byResource].map(([resource, names]) => ({
    resource: sentenceCase(resource),
    actions: names.map((name) => actionLabels[name] ?? name.slice(resource.length + 1)),
  }))
}

function sentenceCase(name: string): string {
  const words = name
    .replaceAll('_', ' ')
    .replace(/\b(?:qa|mcp)\b/g, (abbreviation) => abbreviation.toUpperCase())
  return words.charAt(0).toUpperCase() + words.slice(1)
}
