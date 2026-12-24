const shortShaLength = 8

export function shortSha(sha: string): string {
  return sha.slice(0, shortShaLength)
}

/** Whether a ref names a commit itself instead of a branch or tag. */
export function isCommitSha(ref: string): boolean {
  return /^[0-9a-f]{7,40}$/i.test(ref)
}

/** Names a ref for people: "main", "v1.2" or "4f2a91c0". */
export function refLabel(ref: string): string {
  if (isCommitSha(ref)) return shortSha(ref)
  return ref.replace(/^refs\/(heads|tags)\//, '')
}

/** The first line of a commit's message. */
export function commitSubject({ message }: { message: string }): string {
  return message.split('\n', 1)[0]?.trim() || 'Commit without a message'
}
