import { Marked } from 'marked'
import type { MarkedToken, Token } from 'marked'
import { h } from 'vue'
import type { VNodeChild } from 'vue'
import { citationAtStartOf, findCitation, readCitation } from './citation'
import type { Citation, CitedRepository } from './citation'

export interface MarkdownOptions {
  /** The code that the text may cite. */
  repositories: readonly CitedRepository[]
  /** Links to a page of the dashboard. */
  pageLink: (to: string, content: VNodeChild) => VNodeChild
  citationLink: (citation: Citation, content: VNodeChild) => VNodeChild
}

/** Deeper than any real text. Without a limit, a hostile one overflows the stack. */
const maxDepth = 30
/** A line that starts with 50 quote or list marks, each of which Marked reads anew. */
const hostileNesting = /^[ \t]*(?:(?:>[ \t]*)|(?:[-*+]|\d{1,9}[.)])[ \t]+){50}/m
/**
 * How many characters one text may cost to search for the end of emphasis and
 * for citations. Marked searches the whole paragraph for each opening mark, so
 * a hostile paragraph of a few kilobytes would freeze the page for seconds.
 */
const searchBudget = 2_000_000
/** Headings of the agent come below those of the page. */
const headingOffset = 2
const lowestHeading = 6

/**
 * Renders the Markdown of the agent, which can contain anything that it read:
 * code, web pages and instructions of strangers. It becomes elements of Vue and
 * never HTML. Raw HTML stays text, nothing loads by itself, and only http(s)
 * addresses, pages of the dashboard and citations are links.
 */
export function createMarkdownRenderer({
  repositories,
  pageLink,
  citationLink,
}: MarkdownOptions): (source: string) => VNodeChild[] {
  let charactersLeft = searchBudget

  /** Returns whether the search may still run. */
  function spend(characters: number): boolean {
    charactersLeft -= characters
    return charactersLeft > 0
  }

  function nextCitation(text: string): number | undefined {
    if (charactersLeft <= 0) return undefined
    const index = findCitation(text, repositories)?.index
    spend(index ?? text.length)
    return index
  }

  const marked = new Marked({
    tokenizer: {
      // False means the usual tokenizer, and undefined that nothing starts here.
      emStrong: (_text, paragraph) => (spend(paragraph.length) ? false : undefined),
      del: (_text, paragraph) => (spend(paragraph.length) ? false : undefined),
    },
    extensions: [
      {
        // A token of its own, because a path can look like formatting: "a/__init__.py:3".
        name: 'citation',
        level: 'inline',
        start: nextCitation,
        tokenizer(text) {
          const found = citationAtStartOf(text, repositories)
          return found && { type: 'citation', raw: found.text }
        },
      },
    ],
  })

  function renderAll(tokens: Token[], depth: number, insideLink: boolean): VNodeChild[] {
    return tokens.map((token) => renderToken(token, depth, insideLink))
  }

  function renderToken(token: Token, depth: number, insideLink: boolean): VNodeChild {
    if (depth > maxDepth) return token.raw
    if (!isMarkdown(token)) {
      const citation = insideLink ? undefined : readCitation(token.raw, repositories)
      return citation ? citationLink(citation, token.raw) : token.raw
    }
    const children = (tokens: Token[]) => renderAll(tokens, depth + 1, insideLink)
    switch (token.type) {
      case 'heading':
        return h(`h${Math.min(token.depth + headingOffset, lowestHeading)}`, children(token.tokens))
      case 'paragraph':
        return h('p', children(token.tokens))
      case 'blockquote':
        return h('blockquote', children(token.tokens))
      case 'list':
        return h(
          token.ordered ? 'ol' : 'ul',
          token.ordered && token.start !== 1 ? { start: token.start } : null,
          token.items.map((item) => h('li', children(item.tokens))),
        )
      case 'checkbox':
        return token.checked ? '☑ ' : '☐ '
      case 'table':
        return h('table', [
          h(
            'thead',
            h(
              'tr',
              token.header.map((cell) => h('th', children(cell.tokens))),
            ),
          ),
          h(
            'tbody',
            token.rows.map((row) =>
              h(
                'tr',
                row.map((cell) => h('td', children(cell.tokens))),
              ),
            ),
          ),
        ])
      case 'code':
        return h('pre', h('code', token.text))
      case 'codespan': {
        const citation = insideLink ? undefined : readCitation(token.text, repositories)
        const code = h('code', token.text)
        return citation ? citationLink(citation, code) : code
      }
      case 'strong':
      case 'em':
      case 'del':
        return h(token.type, children(token.tokens))
      case 'link':
        return insideLink ? children(token.tokens) : renderLink(token, depth)
      case 'image':
        return insideLink ? token.text : renderLink(token, depth)
      case 'text':
        return token.tokens ? children(token.tokens) : withoutEntities(token.text)
      case 'escape':
        return token.text
      case 'html':
        return token.block ? h('p', token.raw) : token.raw
      case 'br':
        return h('br')
      case 'hr':
        return h('hr')
      case 'space':
      case 'def':
        return null
      default:
        return token.raw
    }
  }

  function renderLink(
    token: Extract<MarkedToken, { type: 'link' | 'image' }>,
    depth: number,
  ): VNodeChild {
    const { href } = token
    const label =
      token.type === 'image'
        ? `Image: ${token.text || href}`
        : renderAll(token.tokens, depth + 1, true)
    const citation = readCitation(decoded(href), repositories)
    if (citation) return citationLink(citation, label)
    if (isWebAddress(href)) {
      return h('a', { href, title: href, target: '_blank', rel: 'noopener noreferrer' }, label)
    }
    // Shows the address too, because the user cannot follow it.
    return isDashboardPath(href) ? pageLink(href, label) : token.raw
  }

  return (source) => {
    if (hostileNesting.test(source)) return [h('p', source)]
    charactersLeft = searchBudget
    try {
      return renderAll(marked.lexer(source), 0, false)
    } catch {
      return [h('p', source)]
    }
  }
}

function isMarkdown(token: Token): token is MarkedToken {
  return token.type !== 'citation'
}

function isWebAddress(address: string): boolean {
  return /^https?:\/\//i.test(address) && URL.canParse(address)
}

function isDashboardPath(address: string): boolean {
  if (!address.startsWith('/')) return false
  // Browsers read "//host" and "/\host" as another site.
  const dashboard = 'http://dashboard.invalid'
  return URL.canParse(address, dashboard) && new URL(address, dashboard).origin === dashboard
}

function decoded(address: string): string {
  try {
    return decodeURI(address)
  } catch {
    return address
  }
}

const entities: Record<string, string> = {
  '&amp;': '&',
  '&lt;': '<',
  '&gt;': '>',
  '&quot;': '"',
  '&#39;': "'",
  '&nbsp;': '\u00A0',
}

function withoutEntities(text: string): string {
  return text.replaceAll(/&(?:amp|lt|gt|quot|#39|nbsp);/g, (entity) => entities[entity] ?? entity)
}
