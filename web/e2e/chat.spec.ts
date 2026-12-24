import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { createChatStage } from './support/chats'
import { scriptRunner, signalRunner } from './support/runner'
import { expect, test } from './support/test'

/** Text that no other test's script matches. It also names signals. */
function uniqueText(text: string): string {
  return `${text} ${randomUUID().slice(0, 8)}`
}

function turn(page: Page, number: number) {
  return page.getByRole('article', { name: new RegExp(`^Turn ${number} by`) })
}

/** Shared by all tests of a worker, so there can be several to choose from. */
async function chooseAuthProfile(page: Page, name: string) {
  await page.getByRole('combobox', { name: 'Auth Profile' }).click()
  await page.getByRole('option', { name }).click()
}

async function sendPrompt(page: Page, prompt: string) {
  await page.getByRole('textbox', { name: 'Prompt' }).fill(prompt)
  await page.getByRole('button', { name: 'Send' }).click()
}

test('everyone watches the answer grow before the turn ends', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi)
  const prompt = uniqueText('Look at the cart')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      { text: 'I will read ' },
      { waitFor: `${prompt} 1` },
      { text: 'the cart first.' },
      { tool: { name: 'Read', input: { file_path: 'src/cart.ts' }, output: 'const items = []' } },
      { waitFor: `${prompt} 2` },
      { text: 'It has no limit.' },
    ],
  })
  const [engineer, viewer] = await Promise.all([
    signIn('qa_engineer', chat.path),
    signIn('viewer', chat.path),
  ])
  await expect(viewer.getByText('No prompt yet')).toBeVisible()
  await chooseAuthProfile(engineer, chat.authProfile.name)
  await sendPrompt(engineer, prompt)

  for (const page of [engineer, viewer]) {
    await expect(turn(page, 1)).toContainText('Quinn Engineer')
    await expect(turn(page, 1).getByText('I will read', { exact: true })).toBeVisible()
    await expect(page.getByText('The agent is working for Quinn Engineer')).toBeVisible()
  }
  await signalRunner(stack.runnerDirectory, `${prompt} 1`)
  for (const page of [engineer, viewer]) {
    await expect(turn(page, 1).getByText('I will read the cart first.')).toBeVisible()
    await turn(page, 1).getByRole('button', { name: 'Read src/cart.ts' }).click()
    await expect(turn(page, 1).getByText('const items = []')).toBeVisible()
    await expect(page.getByText('The agent is working for Quinn Engineer')).toBeVisible()
  }
  await signalRunner(stack.runnerDirectory, `${prompt} 2`)
  for (const page of [engineer, viewer]) {
    await expect(turn(page, 1).getByText('It has no limit.')).toBeVisible()
    await expect(turn(page, 1).getByText(/^Took/)).toBeVisible()
    await expect(turn(page, 1).getByText(/tokens read/)).toBeVisible()
    await expect(page.getByText('The agent is working for Quinn Engineer')).toBeHidden()
  }
})
