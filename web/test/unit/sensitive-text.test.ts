import { describe, expect, it } from 'vitest'
import { sensitiveSectionLabel } from '../../app/utils/sensitive-text'

describe('sensitiveSectionLabel', () => {
  it.each([
    ['title', 'Title'],
    ['content.requirements[3].description', 'Requirement 4, description'],
    ['content.requirements[0].criteria[1].text', 'Requirement 1, criterion 2, text'],
    ['content.evidence[0].observation', 'Evidence 1, observation'],
    ['commentary.nextActions', 'Commentary, next actions'],
    ['step.0', 'Step 1'],
    ['qa_notes', 'QA notes'],
  ])('words %s for a reader', (section, label) => {
    expect(sensitiveSectionLabel(section)).toBe(label)
  })
})
