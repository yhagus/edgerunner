import type { Schemas } from '~/api/api-client'

export type ScreenshotMask = Required<Schemas['ScreenshotMask']>

interface Point {
  x: number
  y: number
}

/** Where a picture is on screen, and how large it really is. */
export interface PictureBox {
  left: number
  top: number
  width: number
  height: number
  naturalWidth: number
  naturalHeight: number
}

function toPictureOffset(offset: number, shown: number, natural: number): number {
  return Math.max(0, Math.min(natural, (offset * natural) / shown))
}

/**
 * The rectangle of the picture, in its own pixels, between the two screen
 * points of a drag. Nothing for a click.
 */
export function maskFromDrag(from: Point, to: Point, box: PictureBox): ScreenshotMask | undefined {
  const xs = [from.x, to.x].map((x) => toPictureOffset(x - box.left, box.width, box.naturalWidth))
  const ys = [from.y, to.y].map((y) => toPictureOffset(y - box.top, box.height, box.naturalHeight))
  const x = Math.floor(Math.min(...xs))
  const y = Math.floor(Math.min(...ys))
  const width = Math.ceil(Math.max(...xs)) - x
  const height = Math.ceil(Math.max(...ys)) - y
  return width && height ? { x, y, width, height } : undefined
}

/** How close to either end of a recording counts as having seen it, in seconds. */
const playbackTolerance = 0.25

/** Whether a recording was played in one go from its start to its end. */
export function hasPlayedThrough(played: TimeRanges, duration: number): boolean {
  return (
    played.length === 1 &&
    played.start(0) < playbackTolerance &&
    played.end(0) >= duration - playbackTolerance
  )
}
