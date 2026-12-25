import * as v from 'valibot'
import type { Schemas } from '~/api/api-client'
import { apiErrorOf, describeError } from '~/api/api-error'

/** Who has control of a live browser. The events of its Test Run have these fields. */
export type Takeover = Pick<Schemas['TakeoverView'], 'holder' | 'automation' | 'ended'>

const userSchema = v.object({ id: v.string(), name: v.string() })
/** The fields of the event `takeover`, which the streams of a Test Run and of a Chat Thread have. */
export const takeoverEventEntries = {
  holder: v.nullable(v.object({ user: userSchema, claimedAt: v.string() })),
  automation: v.string(),
  ended: v.nullable(v.object({ reason: v.string(), user: userSchema })),
}

/** Wording for the codes that taking control can answer with. */
const takeoverErrors = {
  TAKEOVER_HELD: 'Somebody else has control of the browser.',
  TAKEOVER_LOST: 'You no longer have control of the browser.',
  TEST_RUN_NOT_LIVE: 'The browser is not open right now.',
}

/** Explains why the user did not get control, or could not hand it back. */
export function describeTakeoverError(error: unknown): string {
  const holder = apiErrorOf(error)?.fields.find(({ field }) => field === 'holder')
  // The API names them here: "Dana Doe has control of the browser".
  return holder ? `${holder.errors.join('. ')}.` : describeError(error, takeoverErrors)
}

/** Says why the latest takeover ended, to the user with the ID. */
export function takeoverEndText(
  { reason, user }: NonNullable<Takeover['ended']>,
  ownUserId: string | undefined,
): string {
  const isOwn = user.id === ownUserId
  switch (reason) {
    case 'released':
      return isOwn ? 'You handed control back.' : `${user.name} handed control back.`
    case 'disconnected':
    case 'expired':
      return isOwn
        ? 'You lost control because your connection was gone for too long.'
        : `${user.name} lost the connection, and with it control.`
    case 'access_lost':
      return isOwn
        ? 'You lost control because your access changed or your Login Session ended.'
        : `${user.name} may no longer control the browser.`
    default:
      return `Control ended with the Test Run.`
  }
}

/** Keys that a keyboard on a screen or a paste does not have, as X11 keysyms. */
export const specialKeys = {
  Tab: 0xff09,
  Enter: 0xff0d,
  Escape: 0xff1b,
  Backspace: 0xff08,
} as const

const lastLatinCharacter = 0xff
/** X11 numbers all other characters by Unicode, from here on. */
const unicodeKeysyms = 0x01000000

/** The keys that type a text, as X11 keysyms. */
export function keysymsOf(text: string): number[] {
  return Array.from(text.replaceAll('\r\n', '\n'), (character) => {
    if (character === '\n') return specialKeys.Enter
    if (character === '\t') return specialKeys.Tab
    const codePoint = character.codePointAt(0) ?? 0
    return codePoint <= lastLatinCharacter ? codePoint : unicodeKeysyms + codePoint
  })
}
