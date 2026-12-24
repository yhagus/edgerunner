import { describe, expect, it } from 'vitest'
import { emptyQaFinding, qaFindingChanges } from '~/utils/qa-finding-input'
import type { QaFindingInput } from '~/utils/qa-finding-input'

const run = { id: 't1', mode: 'api_only', status: 'failed', createdAt: '', available: false }
const report = { id: 'a1', kind: 'report', name: 'index.html', available: false }
const reference = {
  repositoryId: 'r1',
  repositoryName: 'Shop',
  branch: 'gone',
  commit: '4f2a91c0',
  path: 'src/cart.ts',
  startLine: 3,
  endLine: 5,
  available: false,
}
const linked: QaFindingInput = {
  ...emptyQaFinding(),
  title: 'Wrong total',
  severity: 'high',
  environment: { id: 'e1', name: 'stg' },
  testRun: run,
  artifacts: [report],
  codeReferences: [reference],
}

describe('changes of a QA Finding', () => {
  it('leaves out what stays, so that links to what is gone survive', () => {
    expect(qaFindingChanges(linked, { ...linked, title: 'Wrong sum' })).toEqual({
      title: 'Wrong sum',
    })
  })

  it('sends a gone code reference with the values it was saved with', () => {
    const added = { ...reference, path: 'src/total.ts', available: true }

    expect(qaFindingChanges(linked, { ...linked, codeReferences: [reference, added] })).toEqual({
      codeReferences: [
        {
          repositoryId: 'r1',
          branch: 'gone',
          commit: '4f2a91c0',
          path: 'src/cart.ts',
          startLine: 3,
          endLine: 5,
        },
        {
          repositoryId: 'r1',
          branch: 'gone',
          commit: '4f2a91c0',
          path: 'src/total.ts',
          startLine: 3,
          endLine: 5,
        },
      ],
    })
  })

  it('leaves the Target Environment to a newly linked Test Run', () => {
    const other = { ...run, id: 't2', available: true }
    const after = {
      ...linked,
      testRun: other,
      environment: { id: 'e2', name: 'dev' },
      artifacts: [],
    }

    expect(qaFindingChanges(linked, after)).toEqual({ testRunId: 't2', artifactIds: [] })
  })

  it('removes a Target Environment that was deleted since', () => {
    const before = { ...emptyQaFinding(), environment: { id: '', name: 'old' } }

    expect(qaFindingChanges(before, { ...before, environment: undefined })).toEqual({
      targetEnvironmentId: '',
    })
  })
})
