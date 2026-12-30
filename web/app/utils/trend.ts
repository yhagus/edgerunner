import type { Schemas } from '~/api/api-client'
import type { ProgressMeasure } from './progress'

export type Trend = Schemas['Trend']
export type TrendPoint = Schemas['TrendPoint']
export type CheckpointResult = Schemas['CheckpointResult']
export type DeliveryPlan = Schemas['DeliveryPlan']
export type DeliveryPlans = Schemas['DeliveryPlans']
export type CriterionEvent = Schemas['CriterionEvent']
export type OpenProblem = Schemas['OpenProblem']
export type ScopeMovement = Schemas['ScopeMovement']

const datePattern = /^\d{4}-\d{2}-\d{2}$/

/** The date a field or the address holds, if it holds one. */
export function calendarDate(text: string | undefined): string | undefined {
  return text && datePattern.test(text) ? text : undefined
}

/** The moment a date starts in UTC, as the API takes it. */
export function dayStartInstant(date: string | undefined): string | undefined {
  const day = calendarDate(date)
  return day && `${day}T00:00:00Z`
}

/**
 * The last moment of a date in UTC. There is none for a date that has not ended,
 * which leaves the API at now.
 */
export function dayEndInstant(date: string | undefined, now = new Date()): string | undefined {
  const day = calendarDate(date)
  if (!day || day >= now.toISOString().slice(0, 10)) return undefined
  return lastInstantOf(day)
}

export function lastInstantOf(date: string): string {
  return `${date}T23:59:59.999999Z`
}

export function measureMovementText(
  label: string,
  start: ProgressMeasure,
  startTotal: number,
  end: ProgressMeasure,
  endTotal: number,
): string {
  if (end.percent === null) return `${label}: nothing was agreed yet.`
  const to = shareText(end, endTotal)
  if (start.percent === null) return `${label} started the period with nothing agreed, now ${to}.`
  const from = shareText(start, startTotal)
  if (start.count === end.count && startTotal === endTotal) return `${label} stayed at ${to}.`
  const direction =
    end.percent > start.percent ? 'rose' : end.percent < start.percent ? 'fell' : 'stayed level,'
  return `${label} ${direction} from ${from} to ${to}.`
}

function shareText({ count, percent }: ProgressMeasure, total: number): string {
  return `${count} of ${total} (${percent}%)`
}

export function scopeGrowthText(startTotal: number, endTotal: number): string {
  const requirements = endTotal === 1 ? 'requirement' : 'requirements'
  if (startTotal === endTotal) return `The Agreed Scope stayed at ${endTotal} ${requirements}.`
  const direction = endTotal > startTotal ? 'grew' : 'shrank'
  return `The Agreed Scope ${direction} from ${startTotal} to ${endTotal} ${requirements}.`
}

type Subject = Pick<CriterionEvent, 'reference' | 'title' | 'criterionText' | 'mandatory'>

/** What happened to a criterion of a requirement, in a sentence that names both. */
function criterionSentence(
  { reference, title, criterionText, mandatory }: Subject,
  happened: string,
): string {
  const optional = mandatory ? '' : ' (optional criterion)'
  return `${reference} ${title} ${happened}: “${criterionText}”${optional}.`
}

const breakages: Record<string, string> = {
  regression: 'stopped working',
  new_expectation: 'does not meet a new expectation',
  previously_undetected: 'was found not to work, a problem not noticed before',
}

export function breakageText(event: Subject & Pick<CriterionEvent, 'kind'>): string {
  return criterionSentence(event, breakages[event.kind] ?? 'failed')
}

export function recoveryText(event: Subject): string {
  return criterionSentence(event, 'works again')
}

export function withdrawnText(event: Subject): string {
  return criterionSentence(event, 'needs checking again')
}

export function problemText(
  problem: Subject & Pick<OpenProblem, 'status' | 'regressions'>,
): string {
  const happened =
    problem.status === 'recurring_issue'
      ? `has stopped working again (${problem.regressions} times so far)`
      : 'is still not working'
  return criterionSentence(problem, happened)
}

export interface MovementItem {
  key: string
  at: string
  text: string
  detail?: string
}

type Explained = Pick<
  Schemas['Movement'],
  'scopeChanges' | 'withdrawnEvidence' | 'regressions' | 'newFailures' | 'recoveries' | 'problems'
>

/** The causes of a period's movement, each kind on its own. */
export function movementSections(movement: Explained) {
  const broken = [...movement.regressions, ...movement.newFailures].toSorted((a, b) =>
    a.at.localeCompare(b.at),
  )
  return [
    {
      title: 'Changes to the Agreed Scope',
      empty: 'No Scope Change was approved.',
      items: movement.scopeChanges.map(scopeItem),
    },
    {
      title: 'What broke',
      empty: 'No failure was confirmed.',
      items: broken.map((event) =>
        eventItem(event, breakageText(event), impactText(event.businessImpact)),
      ),
    },
    {
      title: 'What was restored',
      empty: 'Nothing was restored.',
      items: movement.recoveries.map((event) => eventItem(event, recoveryText(event))),
    },
    {
      title: 'Evidence QA withdrew',
      empty: 'No evidence was withdrawn.',
      items: movement.withdrawnEvidence.map((event) =>
        eventItem(
          event,
          withdrawnText(event),
          `Why: ${event.reason}. This is not a confirmed failure.`,
        ),
      ),
    },
    {
      title: 'Still not working at the end of the period',
      empty: 'No Regression is outstanding.',
      items: movement.problems.map((problem) => ({
        key: `${problem.requirementId}-${problem.criterionId}`,
        at: problem.since,
        text: problemText(problem),
        detail: impactText(problem.businessImpact),
      })),
    },
  ]
}

function eventItem(event: CriterionEvent, text: string, detail?: string): MovementItem {
  return { key: `${event.at}-${event.criterionId}`, at: event.at, text, detail }
}

export function impactText(impact: string): string | undefined {
  return impact ? `What it costs the business: ${impact}` : undefined
}

export function scopeItem({
  at,
  agreementRevision,
  added,
  removed,
  revised,
}: ScopeMovement): MovementItem {
  const changes = Object.entries({ added, removed, revised })
    .filter(([, requirements]) => requirements.length > 0)
    .map(([verb, requirements]) => {
      const names = requirements.map(({ reference, title }) => `${reference} ${title}`)
      return `${verb} ${names.join(', ')}`
    })
  const text = `Revision ${agreementRevision} ${changes.join('; ') || 'changed no requirement'}.`
  return { key: String(agreementRevision), at, text }
}
