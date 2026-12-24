const units = ['bytes', 'KB', 'MB', 'GB']
const bytesPerKilobyte = 1024

/** Words a size, such as "980 bytes" or "1.4 MB". */
export function byteSize(bytes: number): string {
  const exponent = bytes < 1 ? 0 : Math.floor(Math.log(bytes) / Math.log(bytesPerKilobyte))
  const unit = Math.min(exponent, units.length - 1)
  if (unit === 0) return bytes === 1 ? '1 byte' : `${bytes} bytes`
  return `${(bytes / bytesPerKilobyte ** unit).toFixed(1)} ${units[unit]}`
}

/** How many bytes a text takes in the API and in Git. */
export function utf8Length(text: string): number {
  return new TextEncoder().encode(text).length
}
