import { readFile } from 'node:fs/promises'
import { join } from 'node:path'
import { repositoryRoot } from './support/run'
import { expect, test } from './support/test'

test('opens the latest release and links to the full history', async ({ signIn }) => {
  const source = await readFile(join(repositoryRoot, 'CHANGELOG.md'), 'utf8')
  const [latest, previous] = Array.from(
    source.matchAll(/^#{1,2} (v?\d+\.\d+\.\d+.*)$/gm),
    ([, title]) => title?.trim(),
  )
  if (!latest || !previous) throw new Error('Expected a latest release and an earlier one')

  const page = await signIn('viewer')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Changelog' }).click()
  const dialog = page.getByRole('dialog', { name: 'Latest release' })
  await expect(dialog.getByRole('article')).toHaveCount(1)
  await expect(dialog.getByRole('heading', { name: latest, exact: true })).toBeVisible()
  await expect(dialog.getByRole('listitem').first()).toBeVisible()
  await dialog.getByRole('link', { name: 'View all releases' }).click()
  await expect(page).toHaveURL(/\/changelog$/)
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('heading', { name: latest, exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: previous, exact: true })).toBeVisible()
  await expect(page.getByText('Full Changelog', { exact: true }).first()).toBeVisible()
})
