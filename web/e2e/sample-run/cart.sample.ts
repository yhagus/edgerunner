import { expect, test } from '@playwright/test'

/** Counts long enough to seek in the video. */
const cartScript = `
  const output = document.querySelector('output')
  const timer = setInterval(() => {
    output.value = Number(output.value) + 1
    if (output.value === '20') clearInterval(timer)
  }, 100)`
const cartPage = `<!doctype html>
<title>Cart</title>
<h1>Your cart</h1>
<p>Total: <output>0</output></p>
<script>${cartScript}</script>`

test('adds up the cart', async ({ page }, testInfo) => {
  await page.setContent(cartPage)
  // A trace holds the attachments of its test, so this one has a script.
  await testInfo.attach('cart.js', { body: cartScript, contentType: 'text/javascript' })
  await expect(page.getByText('Total: 20')).toBeVisible()
  // Fails on purpose, for a screenshot and an error in the report.
  await expect(page.getByRole('heading')).toHaveText('Your basket', { timeout: 100 })
})
