import { describe, expect, it } from 'vitest'
import { queryChanger, queryPage, queryText, queryTexts } from '~/utils/route-query'

describe('parameters of an address', () => {
  it('leaves out what has no text', () => {
    expect(queryTexts(['a', null, '', 'b'])).toEqual(['a', 'b'])
    expect(queryText([null, 'b'])).toBe('b')
    expect(queryText(null)).toBeUndefined()
  })

  it.each([
    ['3', 3],
    ['2.7', 2],
    ['0', 1],
    ['-4', 1],
    ['last', 1],
    [undefined, 1],
  ])('takes "%s" for page %i', (page, expected) => {
    expect(queryPage({ ...(page && { page }) })).toBe(expected)
  })
})

/** An address that follows only when `arrive` is called, as the router does. */
function slowAddress(query: Record<string, string>) {
  let shown: Record<string, unknown> = query
  const underWay: (() => void)[] = []
  const changer = queryChanger(
    () => shown as Record<string, string>,
    (wanted) =>
      new Promise<void>((resolve) => {
        underWay.push(() => {
          shown = wanted
          resolve()
        })
      }),
  )
  return { ...changer, shown: () => shown, arrive: () => underWay.splice(0).at(-1)?.() }
}

describe('changes of an address', () => {
  it('keeps a change that is still on its way', async () => {
    const address = slowAddress({ user: 'u1', page: '3' })
    void address.change({ from: '2024-03-01' })
    const last = address.change({ to: '2024-03-31', user: undefined })
    expect(address.latest()).toEqual({ from: '2024-03-01', to: '2024-03-31' })
    address.arrive()
    await last
    expect(address.shown()).toEqual({ from: '2024-03-01', to: '2024-03-31' })
  })

  it('follows the address again after a change has arrived', async () => {
    const address = slowAddress({})
    const only = address.change({ status: 'open' })
    address.arrive()
    await only
    expect(address.latest()).toBe(address.shown())
  })
})
