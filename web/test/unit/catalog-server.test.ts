import { describe, expect, it } from 'vitest'
import { catalogValueChanges, reasonsNotToRun } from '~/utils/catalog-server'

const parameter = {
  name: 'PROJECT',
  description: '',
  secret: false,
  required: false,
  defaultValue: '',
  hasValue: false,
  value: '',
}
const publicValue = { ...parameter, hasValue: true, value: 'QA' }
const savedSecret = { ...parameter, name: 'API_TOKEN', secret: true, hasValue: true }

describe('changes of catalog parameter values', () => {
  it('sends a value that was typed', () => {
    const changes = catalogValueChanges([
      { parameter, text: 'QA', deletesSaved: false },
      { parameter: savedSecret, text: 'new-token', deletesSaved: false },
    ])

    expect(changes).toEqual([
      { name: 'PROJECT', value: 'QA' },
      { name: 'API_TOKEN', value: 'new-token' },
    ])
  })

  it('leaves out what stays the same, including a saved secret that was not retyped', () => {
    const changes = catalogValueChanges([
      { parameter, text: '', deletesSaved: false },
      { parameter: publicValue, text: 'QA', deletesSaved: false },
      { parameter: savedSecret, text: '', deletesSaved: false },
    ])

    expect(changes).toEqual([])
  })

  it('deletes a cleared value, and a saved secret only on request', () => {
    const changes = catalogValueChanges([
      { parameter: publicValue, text: '', deletesSaved: false },
      { parameter: savedSecret, text: '', deletesSaved: true },
    ])

    expect(changes).toEqual([{ name: 'PROJECT' }, { name: 'API_TOKEN' }])
  })
})

describe('reasons why a catalog server does not run', () => {
  it('has none for an available server with all its values', () => {
    expect(reasonsNotToRun({ available: true, missingParameters: [] })).toEqual([])
  })

  it('names the disabled entry and every missing parameter', () => {
    const reasons = reasonsNotToRun({ available: false, missingParameters: ['API_TOKEN', 'URL'] })

    expect(reasons).toEqual([
      'An administrator disabled this entry.',
      'It needs a value for API_TOKEN and URL.',
    ])
  })
})
