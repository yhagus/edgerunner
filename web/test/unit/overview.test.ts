import { describe, expect, it } from 'vitest'
import { figuresState, reviewNames } from '../../app/utils/overview'

const none = { count: 0, percent: null }
const measures = (total: number) => ({ total, delivered: none, verified: none, met: none })
const review = (id: string, name: string, deliverySequence: string, deliveryOrder: number) => ({
  id,
  name,
  deliverySequence,
  deliveryOrder,
})

describe('figuresState', () => {
  it('has no figures while a requirement has several applicable deliveries', () => {
    expect(figuresState(null)).toEqual({ kind: 'conflicting' })
  })

  it('tells zero scope apart from nothing achieved', () => {
    expect(figuresState(measures(0))).toEqual({ kind: 'empty' })
    expect(figuresState(measures(2))).toEqual({ kind: 'measured', measures: measures(2) })
  })
})

describe('reviewNames', () => {
  it('names each review with its place among the deliveries', () => {
    const reviews = [review('a', 'Shop 1.0', 'Shop', 1), review('b', 'Version 2.0', '', 2)]

    expect(reviewNames(['b', 'a'], reviews)).toBe('Version 2.0 (Main, 2), Shop 1.0 (Shop, 1)')
  })
})
