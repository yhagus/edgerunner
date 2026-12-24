import { expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'

/** The live preview of a Test Run, or with another title that of a Chat Thread. */
export function livePreview(page: Page, title = 'Live preview'): Locator {
  return page.getByRole('region', { name: title })
}

/** A point on the screen of a browser. The fake one has 640 by 360 pixels. */
interface Point {
  x: number
  y: number
}

/** Waits until the preview shows a color such as `#ff0000`, by default in the top left corner. */
export async function expectScreen(preview: Locator, color: string, at: Point = { x: 0, y: 0 }) {
  await expect.poll(() => screenColor(preview, at)).toBe(color)
}

async function screenColor(preview: Locator, { x, y }: Point): Promise<string | undefined> {
  const canvas = preview.locator('canvas')
  if ((await canvas.count()) === 0) return undefined
  return canvas.evaluate(
    (element, point) => {
      if (!(element instanceof HTMLCanvasElement) || element.width === 0) return undefined
      const pixel = element.getContext('2d')?.getImageData(point.x, point.y, 1, 1).data
      const channels = [...(pixel ?? [])].slice(0, 3)
      return `#${channels.map((channel) => channel.toString(16).padStart(2, '0')).join('')}`
    },
    { x, y },
  )
}
