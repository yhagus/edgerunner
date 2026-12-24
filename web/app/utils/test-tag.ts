import type { LocationQuery } from 'vue-router'
import * as v from 'valibot'
import type { Schemas } from '~/api/api-client'
import { queryTexts } from './route-query'

/** The API's limit for a filter, see api/project/v1/scenario.proto. */
export const maxFilterTags = 20

/** The API's rule, see api/project/v1/test_run.proto. */
export const testTagSchema = v.pipe(
  v.string(),
  v.regex(
    /^@[A-Za-z0-9_:./-]{1,60}$/,
    'A tag has letters, digits and _ : . / - after its @, at most 60',
  ),
)

/** Playwright tags start with an @. */
export function withAtSign(tag: string): string {
  const name = tag.trim()
  return name.startsWith('@') ? name : `@${name}`
}

/** The tags that the address of a filtered list has. */
export function queryTags(query: LocationQuery): string[] {
  return queryTexts(query.tag).filter((tag) => tag.startsWith('@'))
}

/** A tag to choose, with how many tests have it. */
export function testTagChoice({
  tag,
  testCount,
}: Pick<Schemas['TestTagView'], 'tag' | 'testCount'>) {
  return { value: tag, label: tag, description: testCountText(testCount) }
}

export function testCountText(count: number): string {
  if (count === 0) return 'No tests'
  return count === 1 ? '1 test' : `${count} tests`
}
