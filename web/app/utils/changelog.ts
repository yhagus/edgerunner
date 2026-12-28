/** CHANGELOG.md lists releases newest first. Skip any unreleased preamble. */
export function parseReleases(source: string) {
  const sections = source.split(/^#{1,2} +(?=v?\d+\.\d+\.\d+\b)/m)
  return sections.slice(1).map((section) => {
    const [title = '', ...body] = section.split('\n')
    return { title: title.trim(), notes: body.join('\n').trim() }
  })
}

export function previewNotes(notes: string) {
  const highlights = notes.match(/^#### Notable changes\s*\n([\s\S]*?)(?=^#### |(?![\s\S]))/m)
  return (highlights?.[1] ?? notes).replace(
    / – \[[a-f0-9]+\]\(https:\/\/github\.com\/yhagus\/edgerunner\/commit\/[a-f0-9]+\)(?:, \[[a-f0-9]+\]\(https:\/\/github\.com\/yhagus\/edgerunner\/commit\/[a-f0-9]+\))*$/gm,
    '',
  )
}
