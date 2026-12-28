import { isTemporary } from '~/api/api-error'

/**
 * Wraps a loader that is asked again and again. While the server is not
 * reachable for a moment, its last answer to the same question stays, instead
 * of a failure that takes the content away.
 */
export function keepLastAnswer<Question, Answer>(
  load: (question: Question) => Promise<Answer>,
): (question: Question) => Promise<Answer> {
  let last: { question: string; answer: Answer } | undefined

  return async (question) => {
    const asked = JSON.stringify(question)
    try {
      const answer = await load(question)
      last = { question: asked, answer }
      return answer
    } catch (error) {
      if (last && last.question === asked && isTemporary(error)) return last.answer
      // An outage after a refusal must not bring back what was refused.
      last = undefined
      throw error
    }
  }
}
