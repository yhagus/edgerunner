/** Groups whose entries are numbered, named as one entry. */
const singulars: Record<string, string> = {
  requirements: 'requirement',
  criteria: 'criterion',
  results: 'result',
  problems: 'problem',
  commitments: 'commitment',
}

/**
 * Words the path of a checked text, such as `content.requirements[3].description`,
 * as "Requirement 4, description".
 */
export function sensitiveSectionLabel(section: string): string {
  const segments = section
    .replace(/\[(\d+)\]/g, '.$1')
    .split('.')
    // The content of a revision only wraps its texts.
    .filter((segment) => segment !== 'content')
  const words: string[] = []
  for (const segment of segments) {
    if (/^\d+$/.test(segment)) {
      const group = words.pop() ?? ''
      words.push(`${singulars[group] ?? group} ${Number(segment) + 1}`)
    } else {
      words.push(spacedWords(segment))
    }
  }
  const label = words.join(', ')
  return label.charAt(0).toUpperCase() + label.slice(1)
}

function spacedWords(name: string): string {
  return name
    .replace(/_/g, ' ')
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .toLowerCase()
    .replace(/\bqa\b/, 'QA')
}
