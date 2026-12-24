// The escape character starts the sequences by which programs colour a terminal.
const terminalSequence = new RegExp(`${String.fromCharCode(27)}\\[[0-9;?]*[A-Za-z]`, 'g')

/** Removes the colours and cursor movements that a program printed for a terminal. */
export function plainText(output: string): string {
  return output.replace(terminalSequence, '')
}
