import { describe, expect, it } from 'vitest'
import { navigationItems } from '~/utils/navigation'

const routes = [
  {
    name: 'admin-users',
    meta: {
      permission: 'users:read',
      navigation: { section: 'administration', label: 'Users', icon: 'i-users', order: 20 },
    },
  },
  {
    name: 'admin-roles',
    meta: {
      permission: 'roles:read',
      navigation: { section: 'administration', label: 'Access roles', icon: 'i-roles', order: 10 },
    },
  },
  {
    name: 'account-sessions',
    meta: {
      navigation: { section: 'account', label: 'Login sessions', icon: 'i-devices', order: 10 },
    },
  },
  { name: 'login', meta: {} },
] as const

describe('navigation', () => {
  it('lists the pages of a section in order', () => {
    const items = navigationItems(routes, 'administration', () => true)

    expect(items.map((item) => item.label)).toEqual(['Access roles', 'Users'])
  })

  it('leaves out pages that the user may not open', () => {
    const items = navigationItems(routes, 'administration', (name) => name === 'users:read')

    expect(items.map((item) => item.label)).toEqual(['Users'])
  })

  it('includes pages that take no permission', () => {
    const items = navigationItems(routes, 'account', () => false)

    expect(items).toEqual([
      { label: 'Login sessions', icon: 'i-devices', to: { name: 'account-sessions' } },
    ])
  })
})
