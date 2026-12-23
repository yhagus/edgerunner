/** A permission name from internal/biz/permission.go, such as `projects:create`. */
export type Permission = `${string}:${string}`

export interface ResourcePermissions {
  /** Readable name of what the actions apply to, such as "git credentials". */
  resource: string
  actions: string[]
}

/** Groups permission names by what they apply to, in the given order. */
export function groupPermissions(permissions: string[]): ResourcePermissions[] {
  const byResource = Map.groupBy(permissions, (name) => name.split(':')[0] ?? name)
  return [...byResource].map(([resource, names]) => ({
    resource: resource.replaceAll('_', ' '),
    actions: names.map((name) => name.slice(resource.length + 1)),
  }))
}
