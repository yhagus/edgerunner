import { expect, test } from './support/test'

test('opens the latest release and links to the full history', async ({ signIn }) => {
  const page = await signIn('viewer')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Changelog' }).click()
  const dialog = page.getByRole('dialog', { name: 'Latest release' })
  await expect(dialog.getByRole('article')).toHaveCount(1)
  await expect(dialog.getByRole('listitem').first()).toBeVisible()
  await dialog.getByRole('link', { name: 'View all releases' }).click()
  await expect(page).toHaveURL(/\/changelog$/)
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('heading', { name: 'v0.1.0', exact: true })).toBeVisible()
  await expect(page.getByText('Full Changelog', { exact: true }).first()).toBeVisible()
})
