import * as v from 'valibot'
import { verificationLimits } from './verification'

const requiredText = (max: number, message: string) =>
  v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty(message),
    v.maxLength(max, `Use at most ${max} characters`),
  )
const date = v.pipe(v.string(), v.nonEmpty('Choose a date'))

export const deliveryUpdateSchema = v.object({
  status: v.picklist(
    ['awaiting_delivery', 'partially_delivered', 'delivered'],
    'Choose how much is delivered',
  ),
  representative: requiredText(verificationLimits.person, 'Name the Delivery Representative'),
  reportedOn: date,
  note: v.pipe(
    v.string(),
    v.maxLength(verificationLimits.note, `Use at most ${verificationLimits.note} characters`),
  ),
})

export const attemptSchema = v.object({
  result: v.picklist(['met', 'failed', 'blocked', 'incomplete'], 'Choose the result'),
  observer: requiredText(verificationLimits.person, 'Name who checked'),
  observedOn: date,
  observation: requiredText(verificationLimits.observation, 'Say what was observed'),
  businessImpact: v.pipe(
    v.string(),
    v.maxLength(verificationLimits.businessImpact, 'Shorten the business impact'),
  ),
})

export const reconfirmSchema = v.object({
  observation: requiredText(
    verificationLimits.observation,
    'Say why the earlier evidence still applies',
  ),
})

export const reverificationSchema = v.object({
  reason: requiredText(verificationLimits.reason, 'Say why the evidence no longer applies'),
})

export const rejectionSchema = v.object({
  reason: requiredText(verificationLimits.rejectionReason, 'Say why the result is rejected'),
})
