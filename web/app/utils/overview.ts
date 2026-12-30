import type { Schemas } from '~/api/api-client'
import { deliveryText } from './acceptance-review'
import type { ProgressMeasures } from './progress'

export type OverviewReview = Schemas['OverviewReview']
export type OverviewRequirement = Schemas['OverviewRequirement']
export type DeliveryLine = Schemas['DeliveryLine']
/** `measures` is null while there are conflicts, which the generated type leaves out. */
export type ScopeFigures = Omit<Schemas['ScopeFigures'], 'measures'> & {
  measures: ProgressMeasures | null
}

export type FiguresState =
  | { kind: 'conflicting' }
  | { kind: 'empty' }
  | { kind: 'measured'; measures: ProgressMeasures }

export function figuresState(measures: ProgressMeasures | null): FiguresState {
  if (measures === null) return { kind: 'conflicting' }
  return measures.total === 0 ? { kind: 'empty' } : { kind: 'measured', measures }
}

type NamedReview = Pick<OverviewReview, 'id' | 'name' | 'deliverySequence' | 'deliveryOrder'>

/** The reviews of `ids`, each with its Delivery Sequence and Delivery Order. */
export function reviewNames(ids: string[], reviews: NamedReview[]): string {
  return ids
    .map((id) => {
      const review = reviews.find((one) => one.id === id)
      return review ? `${review.name} (${deliveryText(review)})` : id
    })
    .join(', ')
}
