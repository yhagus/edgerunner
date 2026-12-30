import { describe, expect, it } from 'vitest'
import { readAllPages } from '../../app/utils/all-pages'

const shrunk = async (page: number) => ({ items: page === 1 ? [1] : [], total: 5 })

describe('readAllPages', () => {
  const all = Array.from({ length: 230 }, (_, index) => index)
  const readPage = async (page: number) => ({
    items: all.slice((page - 1) * 100, page * 100),
    total: all.length,
  })

  it('reads every page until it has the total', async () => {
    expect(await readAllPages(readPage)).toEqual(all)
  })

  it('stops at an empty page when the total is out of date', async () => {
    expect(await readAllPages(shrunk)).toEqual([1])
  })
})
