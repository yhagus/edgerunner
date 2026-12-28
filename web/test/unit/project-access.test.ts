import { expect, test } from 'vitest'
import { askProjectOwner, projectOwnerLabel } from '../../app/utils/project-access'

type Project = Parameters<typeof askProjectOwner>[0]

const sharedProject: Project = {
  id: 'project-1',
  name: 'Shop',
  slug: 'shop',
  description: '',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  owner: { id: 'user-1', name: 'Olive Owner' },
  ownershipUnresolved: false,
  reportBranding: {
    logoDataUrl: '',
    organizationName: '',
    accentColor: '',
    footer: '',
    confidentialityNotice: '',
  },
  sharingSettings: {
    enabled: false,
    qaEngineersMayPublish: true,
    requirePasswords: false,
    defaultExpiryDays: 7,
    maxExpiryDays: 90,
    allowPermanent: false,
    allowEvidence: true,
    allowDownloads: true,
  },
  access: { relationship: 'member', permissions: [] },
}

test('names the owner to a member', () => {
  expect(askProjectOwner(sharedProject, 'add one')).toBe(
    'Ask the Project Owner, Olive Owner, to add one.',
  )
})

test('sends nobody to an owner who is deactivated', () => {
  const project = { ...sharedProject, ownershipUnresolved: true }
  expect(askProjectOwner(project, 'add one')).toBe(
    'Only a Project Owner can add one. An administrator has to assign one to this Project first.',
  )
})

test('does not tell owners whose role is too narrow to ask themselves', () => {
  const access: Project['access'] = { relationship: 'owner', permissions: [] }
  expect(askProjectOwner({ ...sharedProject, access }, 'add one')).toBe(
    'Your role does not allow you to add one. An administrator can change it.',
  )
})

test('labels a Project with its owner', () => {
  expect(projectOwnerLabel(sharedProject)).toBe('Owner: Olive Owner')
})

test('labels an owner whose account is deactivated differently from a missing one', () => {
  const unresolved = { ...sharedProject, ownershipUnresolved: true }
  expect(projectOwnerLabel(unresolved)).toBe('Owner: Olive Owner (account deactivated)')
  expect(projectOwnerLabel({ ...unresolved, owner: null })).toBe('No owner')
})
