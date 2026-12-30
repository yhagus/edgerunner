import * as v from 'valibot'

const text = (max: number) =>
  v.pipe(v.string(), v.trim(), v.maxLength(max, `Use at most ${max} characters`))
const requiredText = (max: number, message: string) => v.pipe(text(max), v.nonEmpty(message))

const orderMessage = `Use a whole number from 1 to ${reviewLimits.deliveryOrder}`

export const deliveryEntries = {
  name: requiredText(reviewLimits.name, 'Enter a name'),
  releaseVersion: text(reviewLimits.label),
  phase: text(reviewLimits.label),
  deliverySequence: text(reviewLimits.label),
  deliveryOrder: v.pipe(
    v.number(),
    v.integer(orderMessage),
    v.minValue(1, orderMessage),
    v.maxValue(reviewLimits.deliveryOrder, orderMessage),
  ),
}

/** The wording of a requirement in the scope of a review. */
export const wordingSchema = v.object({
  title: requiredText(reviewLimits.requirementTitle, 'Enter a title'),
  description: text(reviewLimits.requirementDescription),
  criteria: v.array(
    v.object({
      text: requiredText(2_000, 'Describe this criterion, or remove it'),
    }),
  ),
})

export const draftSchema = v.object({
  ...deliveryEntries,
  requirements: v.array(wordingSchema),
  exclusions: v.array(
    v.object({
      description: requiredText(reviewLimits.exclusion, 'Say what is left out and why'),
    }),
  ),
})
