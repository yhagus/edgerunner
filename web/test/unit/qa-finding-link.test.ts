import { describe, expect, it } from 'vitest'
import { newQaFindingLink, qaFindingDraftOf } from '~/utils/qa-finding-link'

describe('link to the form of a new QA Finding', () => {
  it('names code, a Test Run and its Test Artifacts', () => {
    const { query } = newQaFindingLink('p1', {
      code: {
        repositoryId: 'r1',
        commit: '4f2a91c0',
        ref: 'feature/login',
        path: 'src/log in.ts',
        lines: { start: 3, end: 5 },
      },
      testRunId: 't1',
      artifactIds: ['a1', 'a2'],
    })

    expect(qaFindingDraftOf(query)).toEqual({
      code: {
        repositoryId: 'r1',
        commit: '4f2a91c0',
        ref: 'feature/login',
        path: 'src/log in.ts',
        lines: { start: 3, end: 5 },
      },
      testRunId: 't1',
      artifactIds: ['a1', 'a2'],
    })
  })

  it('ignores code without lines, and Test Artifacts without their Test Run', () => {
    const query = { repo: 'r1', ref: '4f2a91c0', path: 'src/cart.ts', artifact: 'a1' }

    expect(qaFindingDraftOf(query)).toEqual({ artifactIds: [] })
  })
})
