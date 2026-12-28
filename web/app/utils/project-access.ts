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
 * Says who can do what the current user may not, where `task` completes "Ask
 * the Project Owner to". In an open Project, use `useProjectPermissions()`.
 */
export function askProjectOwner({ access, owner }: Project, task: string): string {
  if (access.relationship === 'owner') {
    return `Your role does not allow you to ${task}. An administrator can change it.`
  }
  if (!owner) return `Only a Project Owner can ${task}, and this Project has no owner.`
  return `Ask the Project Owner, ${owner.name}, to ${task}.`
}
