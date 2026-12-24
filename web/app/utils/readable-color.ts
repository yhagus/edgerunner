/** Moves a color towards the text color, for enough contrast in both themes. */
export function readableColor(color: string): string {
  return `color-mix(in oklab, ${color} 65%, var(--ui-text-highlighted))`
}
