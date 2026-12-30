/** The unsent prompt of a Chat Thread, which guided actions add their request to. */
export function useChatPrompt(draftId: string) {
  return useState(`chat-prompt-${draftId}`, () => '')
}
