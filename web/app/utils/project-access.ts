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

/** Names who to ask about a Project, and says when they cannot answer any more. */
export function projectOwnerLabel({ owner, ownershipUnresolved }: Project): string {
  if (!owner) return 'No owner'
  return ownershipUnresolved ? `Owner: ${owner.name} (account deactivated)` : `Owner: ${owner.name}`
}

/**
 * Tells whether the current user may invite and remove members and transfer the Project,
 * which only its owner may.
 */
export function mayShareProject(project: Project): boolean {
  return project.access.relationship === 'owner' && hasProjectPermission(project, 'projects:update')
}

/**
 * Says who can do what the current user may not, where `task` completes "Ask
 * the Project Owner to". In an open Project, use `useProjectPermissions()`.
 */
export function askProjectOwner(
  { access, owner, ownershipUnresolved }: Project,
  task: string,
): string {
  if (access.relationship === 'owner') {
    return `Your role does not allow you to ${task}. An administrator can change it.`
  }
  if (!owner || ownershipUnresolved) {
    return `Only a Project Owner can ${task}. An administrator has to assign one to this Project first.`
  }
  return `Ask the Project Owner, ${owner.name}, to ${task}.`
}
