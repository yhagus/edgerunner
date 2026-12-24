import * as v from 'valibot'
import type { Schemas } from '~/api/api-client'

/** A saved browser session. The API never returns what is in it. */
export type BrowserAuthState = Schemas['BrowserAuthStateView']

/** The API's limit, see api/project/v1/browser_auth_state.proto. */
const maxLabelLength = 100

export const browserAuthStateSchema = v.object({
  label: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a label'),
    v.maxLength(maxLabelLength, `Use at most ${maxLabelLength} characters`),
  ),
})

/** Wording for the codes that saving a Browser Auth State can answer with. */
export const browserAuthStateErrors = {
  TEST_RUN_NOT_LIVE: 'The browser is not open any more.',
  BROWSER_NOT_OPEN: 'No page is open in the browser right now. Try again when there is one.',
  BROWSER_AUTH_STATE_EMPTY:
    'The browser has no cookies and nothing in its storage yet. Sign in first.',
  BROWSER_AUTH_STATE_TOO_LARGE:
    'The browser session is larger than 1 MiB, the most that can be saved.',
  TAKEOVER_HELD:
    'Somebody else has control of the browser, so only they can save the browser session.',
  TAKEOVER_LOST: 'You no longer have control of the browser. Take control again, then save.',
}

/** Says how much is in a Browser Auth State: "2 cookies, storage of 1 site". */
export function browserAuthStateContent({
  cookies,
  origins,
}: Pick<BrowserAuthState, 'cookies' | 'origins'>): string {
  const cookieText = `${cookies} ${cookies === 1 ? 'cookie' : 'cookies'}`
  return `${cookieText}, storage of ${origins} ${origins === 1 ? 'site' : 'sites'}`
}
