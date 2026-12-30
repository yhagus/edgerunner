/** Every item of a paged list, for choices that must not miss one. */
export async function readAllPages<Item>(
  readPage: (page: number) => Promise<{ items: Item[]; total: number }>,
): Promise<Item[]> {
  const items: Item[] = []
  for (let page = 1; ; page += 1) {
    const read = await readPage(page)
    items.push(...read.items)
    if (read.items.length === 0 || items.length >= read.total) return items
  }
}
