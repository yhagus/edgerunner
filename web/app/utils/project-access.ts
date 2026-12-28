import type { DeepReadonly } from 'vue'
import type { Schemas } from '~/api/api-client'
import type { Permission } from './permission'

type Project = Schemas['ProjectView']
type Profile = Schemas['UserView']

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

/**
 * Tells whether a user may assign another owner to a Project without an active
 * one. The API leaves this to administrators, members or not, so it is the one
 * action that depends on a role instead of a permission.
 */
export function mayRecoverProject(
  { ownershipUnresolved }: Project,
  profile: DeepReadonly<Profile> | null | undefined,
): boolean {
  const isAdministrator = profile?.roles.some(({ name }) => name === 'admin') ?? false
  return ownershipUnresolved && isAdministrator
}
