import { createSSRApp, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { describe, expect, it } from 'vitest'
import { createMarkdownRenderer } from '~/utils/agent-markdown'

const repositories = [
  { repositoryId: 'r1', folder: 'shop', commit: 'c1' },
  { repositoryId: 'r2', folder: 'shop-api', commit: 'c2' },
]

/** The HTML that a browser would get for an answer of the agent. */
async function htmlOf(source: string): Promise<string> {
  const render = createMarkdownRenderer({
    repositories,
    pageLink: (to, content) => h('a', { 'data-page': to }, [content]),
    citationLink: ({ repositoryId, commit, path, lines }, content) =>
      h('a', { 'data-code': `${repositoryId}@${commit} ${path} ${lines.start}-${lines.end}` }, [
        content,
      ]),
  })
  const html = await renderToString(createSSRApp({ render: () => h('div', render(source)) }))
  return html.replaceAll(/<!--.*?-->/g, '').replace(/^<div>|<\/div>$/g, '')
}

describe('formatting', () => {
  it('renders headings, emphasis, lists, tables and code', async () => {
    const html = await htmlOf(
      [
        '## Risks',
        'A **bold** and _soft_ claim.',
        '',
        '3. first',
        '4. second',
        '',
        '| Case | Result |',
        '|---|---|',
        '| empty cart | 400 |',
        '',
        '```ts',
        'const a = 1 < 2',
        '```',
      ].join('\n'),
    )

    expect(html).toMatch(/<h[1-6][^>]*>Risks<\/h/)
    expect(html).toContain('<strong>bold</strong>')
    expect(html).toContain('<em>soft</em>')
    expect(html).toContain('<ol start="3"><li>first</li><li>second</li></ol>')
    expect(html).toContain('<td>empty cart</td><td>400</td>')
    expect(html).toContain('<pre><code>const a = 1 &lt; 2</code></pre>')
  })

  it('shows entities as the characters they stand for, except in code', async () => {
    expect(await htmlOf('a &amp;&amp; b, `&amp;`')).toBe(
      '<p>a &amp;&amp; b, <code>&amp;amp;</code></p>',
    )
  })
})

describe('untrusted content', () => {
  it('shows HTML as text', async () => {
    const html = await htmlOf('<script>steal()</script>\n\nHi <img src=x onerror=steal()> there')

    expect(html).toContain('&lt;script&gt;steal()&lt;/script&gt;')
    expect(html).toContain('&lt;img src=x onerror=steal()&gt;')
    expect(html).not.toMatch(/<(script|img)/)
  })

  it('turns images into links, so that nothing loads by itself', async () => {
    const html = await htmlOf('![proof](https://evil.test/p.png?q=secret)')

    expect(html).not.toContain('<img')
    expect(html).toContain('href="https://evil.test/p.png?q=secret"')
    expect(html).toContain('proof')
  })

  it('opens other sites without telling them where the user came from', async () => {
    const html = await htmlOf('[docs](https://docs.test/a)')

    expect(html).toContain('href="https://docs.test/a"')
    expect(html).toContain('rel="noopener noreferrer"')
  })

  it.each([
    'javascript:alert(1)',
    'JaVaScRiPt:alert(1)',
    'data:text/html,hi',
    'vbscript:x',
    'file:///etc/passwd',
    '//evil.test/a',
    '/\\evil.test/a',
    'evil.html',
  ])('makes no link of %s', async (address) => {
    const html = await htmlOf(`[click](<${address}>) ![image](<${address}>)`)

    expect(html).not.toContain('<a')
    expect(html).toContain('click')
  })

  it('links to pages of the dashboard', async () => {
    expect(await htmlOf('[assets](/projects/p1/qa-assets?path=a)')).toBe(
      '<p><a data-page="/projects/p1/qa-assets?path=a">assets</a></p>',
    )
  })

  it.each([
    ['quotes', '>'.repeat(100_000)],
    ['lists', '- '.repeat(50_000)],
    ['brackets', '['.repeat(20_000)],
    ['emphasis', '**a *b '.repeat(5_000)],
  ])('does not freeze on endless %s', async (_name, source) => {
    expect(await htmlOf(`${source}end`)).toContain('end')
  })
})

describe('citations', () => {
  it('links code to its repository, commit and lines', async () => {
    expect(await htmlOf('See shop/src/cart.ts:12, and (shop-api/main.go:3-9).')).toBe(
      '<p>See <a data-code="r1@c1 src/cart.ts 12-12">shop/src/cart.ts:12</a>, and ' +
        '(<a data-code="r2@c2 main.go 3-9">shop-api/main.go:3-9</a>).</p>',
    )
  })

  it('keeps underscores and brackets of a path', async () => {
    expect(await htmlOf('In shop/lib/__init__.py:4 and shop/pages/[id].vue:7')).toBe(
      '<p>In <a data-code="r1@c1 lib/__init__.py 4-4">shop/lib/__init__.py:4</a> and ' +
        '<a data-code="r1@c1 pages/[id].vue 7-7">shop/pages/[id].vue:7</a></p>',
    )
  })

  it('links citations written as code or as a link', async () => {
    expect(await htmlOf('`shop/my file.ts:2` [the cart](shop/src/cart.ts:12)')).toBe(
      '<p><a data-code="r1@c1 my file.ts 2-2"><code>shop/my file.ts:2</code></a> ' +
        '<a data-code="r1@c1 src/cart.ts 12-12">the cart</a></p>',
    )
  })

  it.each([
    'other/src/cart.ts:12',
    'shop/src/cart.ts',
    'my-shop/src/cart.ts:12',
    '/repos/shop/src/cart.ts:12',
  ])('leaves %s alone', async (text) => {
    expect(await htmlOf(text)).toBe(`<p>${text}</p>`)
  })

  it('puts no link into another link', async () => {
    const html = await htmlOf('[shop/src/cart.ts:12](https://docs.test/)')

    expect(html.match(/<a /g)).toHaveLength(1)
    expect(html).toContain('href="https://docs.test/"')
  })
})
