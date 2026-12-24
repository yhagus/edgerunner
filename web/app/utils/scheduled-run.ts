import type { Schemas } from '~/api/api-client'

export type ScheduledRun = Schemas['ScheduledRunView']
export type WebhookDelivery = Schemas['WebhookDeliveryView']

/** Wording for the codes that Scheduled Runs can answer with. */
export const scheduledRunErrors = {
  SCHEDULED_RUN_NAME_TAKEN: 'Another Scheduled Run of this Project has this name.',
  SCHEDULED_RUN_LIMIT_REACHED:
    'This Project has 50 Scheduled Runs, the most possible. Delete one that is no longer needed first.',
}

/** Schedules to start from. */
export const commonSchedules = [
  { label: 'Every hour', cron: '0 * * * *' },
  { label: 'Every day', cron: '0 2 * * *' },
  { label: 'Monday to Friday', cron: '0 6 * * 1-5' },
  { label: 'Every Monday', cron: '0 6 * * 1' },
  { label: 'Every month', cron: '0 2 1 * *' },
]

export const webhookKinds = {
  slack: {
    label: 'Slack',
    description: 'A message in a channel, through an incoming webhook.',
    placeholder: 'https://hooks.slack.com/services/…',
  },
  discord: {
    label: 'Discord',
    description: 'A message in a channel, through a webhook of the channel.',
    placeholder: 'https://discord.com/api/webhooks/…',
  },
  generic: {
    label: 'Other',
    description:
      'JSON for a service of your own: the Test Run with its link and counts, and the first failed tests.',
    placeholder: 'https://alerts.example.com/qa',
  },
} as const

export type WebhookKind = keyof typeof webhookKinds

export function isWebhookKind(kind: unknown): kind is WebhookKind {
  return typeof kind === 'string' && kind in webhookKinds
}

/** The time zones that this browser knows, with the user's own first. */
export function timeZoneChoices(): string[] {
  return [...new Set([ownTimeZone(), 'UTC', ...Intl.supportedValuesOf('timeZone')])]
}

export function ownTimeZone(): string {
  return new Intl.DateTimeFormat().resolvedOptions().timeZone
}
