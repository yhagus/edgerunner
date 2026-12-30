import { describe, expect, it } from 'vitest'
import * as v from 'valibot'
import { ApiError } from '~/api/api-error'
import {
  applyErrors,
  applySelection,
  preparationRequest,
  suggestionInputs,
} from '~/utils/acceptance-import'
import type { AcceptanceSuggestion } from '~/utils/acceptance-import'
import { applySchema } from '~/utils/acceptance-import-schema'

function suggestion(id: string, fields: Partial<AcceptanceSuggestion> = {}): AcceptanceSuggestion {
  return {
    id,
    kind: 'requirement',
    basis: 'documented',
    source: 'orders.md',
    businessArea: 'Orders',
    reference: '',
    title: `Requirement ${id}`,
    description: '',
    priority: 'essential',
    criteria: [],
    status: 'pending',
    requirementId: '',
    missingFields: [],
    duplicateReference: '',
    ...fields,
  }
}

const exclusion = (id: string) =>
  suggestion(id, { kind: 'exclusion', title: '', description: 'Gift cards' })

const incomplete = () => suggestionInputs([suggestion('a', { businessArea: '', priority: '' })])

describe('suggestionInputs', () => {
  it('offers only undecided suggestions, none of them selected', () => {
    const inputs = suggestionInputs([suggestion('a'), suggestion('b', { status: 'rejected' })])

    expect(inputs.map(({ suggestionId, isSelected }) => [suggestionId, isSelected])).toEqual([
      ['a', false],
    ])
  })

  it('keeps what the user edited when others are decided', () => {
    const edited = suggestionInputs([suggestion('a')]).map((input) => ({
      ...input,
      title: 'Reworded',
      isSelected: true,
    }))

    const inputs = suggestionInputs([suggestion('a'), suggestion('b')], edited)

    expect(inputs.map(({ title }) => title)).toEqual(['Reworded', 'Requirement b'])
  })
})

describe('applySelection', () => {
  it('sends only the selected suggestions, as edited', () => {
    const inputs = suggestionInputs([suggestion('a'), suggestion('b'), exclusion('c')])

    const selection = applySelection(
      inputs.map((input) => ({
        ...input,
        title: ` ${input.title} reworded `,
        isSelected: input.suggestionId !== 'b',
      })),
    )

    expect(selection.requirements).toMatchObject([
      { suggestionId: 'a', title: 'Requirement a reworded' },
    ])
    expect(selection.exclusions).toEqual([{ suggestionId: 'c', description: 'Gift cards' }])
  })
})

describe('applySchema', () => {
  it('ignores what is missing from a suggestion that is not selected', () => {
    const result = v.safeParse(applySchema, { reviewId: 'r', suggestions: incomplete() })

    expect(result.success).toBe(true)
  })

  it('names what a selected requirement still needs', () => {
    const suggestions = incomplete().map((input) => ({ ...input, isSelected: true }))

    const result = v.safeParse(applySchema, { reviewId: 'r', suggestions })

    expect(result.issues?.map((issue) => v.getDotPath(issue))).toEqual([
      'suggestions.0.businessArea',
      'suggestions.0.priority',
    ])
  })
})

describe('applyErrors', () => {
  it('places a refused field at the suggestion it was sent from', () => {
    const inputs = suggestionInputs([suggestion('a'), exclusion('b'), suggestion('c')])
    const selected = inputs.map((input) => ({ ...input, isSelected: input.suggestionId !== 'a' }))
    const refusal = new ApiError({
      statusCode: 400,
      errorCode: 'ACCEPTANCE_IMPORT_INVALID',
      message: 'Invalid',
      details: [
        { field: 'requirements.0.title', errors: ['Too long'] },
        { field: 'exclusions.0.description', errors: ['Empty'] },
      ],
    })

    expect(applyErrors(refusal, selected)).toEqual([
      { name: 'suggestions.2.title', message: 'Too long' },
      { name: 'suggestions.1.description', message: 'Empty' },
    ])
  })
})

describe('preparationRequest', () => {
  it('titles the Chat Thread after the files and passes on what QA adds', () => {
    const request = preparationRequest(['orders.md', 'billing.csv'], ' Only checkout. ')

    expect(request.title).toBe('Acceptance review: orders.md, billing.csv')
    expect(request.prompt).toContain('propose_acceptance_requirements')
    expect(request.prompt.endsWith('Only checkout.')).toBe(true)
  })
})
