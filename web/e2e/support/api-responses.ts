import type { Page } from '@playwright/test'

/** Returns a function that reads the bodies of all API responses since, to search them for secrets. */
export function recordApiResponses(page: Page): () => Promise<string[]> {
  const bodies: Promise<string>[] = []
  page.on('response', (response) => {
    // A reload can discard a body before it is read.
    if (response.url().includes('/api/')) bodies.push(response.text().catch(() => ''))
  })
  return () => Promise.all(bodies)
}
