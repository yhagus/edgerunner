type Signature = readonly [name: string, pattern: RegExp]

// Order matters: Edge and Opera also claim to be Chrome, Chrome claims to be
// Safari, and Android claims to be Linux.
const browsers: Signature[] = [
  ['Edge', /\bEdg(?:e|A|iOS)?\//],
  ['Opera', /\bOPR\//],
  ['Firefox', /\b(?:Firefox|FxiOS)\//],
  ['Chrome', /\b(?:Chrome|HeadlessChrome|CriOS)\//],
  ['Safari', /\bSafari\//],
]
const systems: Signature[] = [
  ['iOS', /\b(?:iPhone|iPad)\b/],
  ['Android', /\bAndroid\b/],
  ['Windows', /\bWindows\b/],
  ['macOS', /\bMac OS X\b/],
  ['Linux', /\bLinux\b/],
]

/** Names the device behind a User-Agent header: "Chrome on macOS". */
export function deviceName(userAgent: string | null): string {
  if (!userAgent) return 'Unknown device'
  const browser = match(browsers, userAgent)
  const system = match(systems, userAgent)
  if (browser && system) return `${browser} on ${system}`
  return browser ?? system ?? userAgent
}

function match(signatures: Signature[], userAgent: string): string | undefined {
  return signatures.find(([, pattern]) => pattern.test(userAgent))?.[0]
}
