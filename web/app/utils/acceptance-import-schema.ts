import * as v from 'valibot'
import { importLimits } from './acceptance-import'

const text = (max: number) =>
  v.pipe(v.string(), v.trim(), v.maxLength(max, `Use at most ${max} characters`))
const requiredText = (max: number, message: string) => v.pipe(text(max), v.nonEmpty(message))

const requirementSchema = v.object({
  businessArea: requiredText(importLimits.businessArea, 'Name the Business Area'),
  reference: text(importLimits.reference),
  title: requiredText(importLimits.title, 'Enter a title'),
  description: text(importLimits.description),
  priority: v.picklist(['essential', 'important', 'desirable'], 'Choose the priority'),
  criteria: v.array(
    v.object({ text: requiredText(2_000, 'Describe this criterion, or remove it') }),
  ),
})

const exclusionSchema = v.object({
  description: requiredText(importLimits.exclusion, 'Say what is left out'),
})

/** Checks only the selected suggestions: the others are not sent. */
const suggestionSchema = v.lazy((input) => {
  const entry = v.parse(v.object({ isSelected: v.boolean(), kind: v.string() }), input)
  if (!entry.isSelected) return v.looseObject({})
  return entry.kind === 'exclusion' ? exclusionSchema : requirementSchema
})

export const applySchema = v.object({
  reviewId: v.pipe(v.string(), v.nonEmpty('Choose a draft review')),
  suggestions: v.array(suggestionSchema),
})
