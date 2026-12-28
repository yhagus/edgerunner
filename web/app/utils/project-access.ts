import type { Schemas } from '~/api/api-client'
import type { Permission } from './permission'

type Project = Schemas['ProjectView']

/**
 * Tells whether the current user has a permission in a Project. In an open
 * Project, use `useProjectPermissions()`.
 */
export function hasProjectPermission({ access }: Project, permission: Permission): boolean {
  return access.permissions.includes(permission)
}

/** Names who to ask about a Project. */
export function projectOwnerLabel({ owner }: Project): string {
  return owner ? `Owner: ${owner.name}` : 'No owner'
}

/**
 * Tells whether the current user may invite and remove members and transfer the Project,
 * which only its owner may.
 */
export function mayShareProject(project: Project): boolean {
  return project.access.relationship === 'owner' && hasProjectPermission(project, 'projects:update')
}
