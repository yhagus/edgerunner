/** Where to go after signing in. Refuses paths that lead to another site. */
export function returnPath(redirect: unknown): string {
  const isLocalPath = typeof redirect === 'string' && /^\/(?![/\\])/.test(redirect)
  return isLocalPath ? redirect : '/'
}
