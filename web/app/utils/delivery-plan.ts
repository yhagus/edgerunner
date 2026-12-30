import * as v from 'valibot'

export const deliveryPlanErrorMessages = {
  DELIVERY_PLAN_CHANGED:
    'Someone else changed the plan in the meantime. Close this, check the plan, then try again.',
}

const percentMessage = 'Give a whole number from 0 to 100'
const percent = v.pipe(
  v.number(percentMessage),
  v.integer(percentMessage),
  v.minValue(0, percentMessage),
  v.maxValue(100, percentMessage),
)

export const deliveryPlanSchema = v.object({
  targetDate: v.string(),
  checkpoints: v.array(
    v.object({
      date: v.pipe(v.string(), v.nonEmpty('Give the date')),
      delivered: percent,
      verified: percent,
      met: percent,
    }),
  ),
})
