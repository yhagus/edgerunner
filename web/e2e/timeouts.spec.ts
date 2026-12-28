import { randomUUID } from 'node:crypto'
import { createChatStage } from './support/chats'
import { scriptRunner } from './support/runner'
import { expect, test } from './support/test'
import { createTestRunStage, testStarted, testsFound } from './support/test-runs'

// One runner for everything, so whatever comes second needs that of the first.
test.use({
  serverSettings: {
    RUNNER_MAX_CONCURRENT: '1',
    RUNNER_RUN_TIMEOUT: '3s',
    RUNNER_TURN_TIMEOUT: '2s',
  },
})

test('ends a Test Run and a turn that take too long, and gives their runner to the next', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  await stage.script([
    testsFound(2),
    testStarted({ title: 'waits forever' }),
    { hang: 'until_cancelled' },
  ])
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = `Think forever ${randomUUID()}`
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: 'Hm' }, { hang: 'until_cancelled' }],
  })
  const run = await stage.launch()
  const page = await signIn('qa_engineer', run.path)
  await expect(page.getByRole('list', { name: 'Running now' })).toContainText('waits forever')
  const conversation = await signIn('qa_engineer', chat.path)
  await expect(conversation.getByText('No prompt yet')).toBeVisible()
  await chat.sendPrompt(prompt)

  const failure = page.getByRole('region', { name: 'Why the Test Run did not pass' })
  await expect(failure).toContainText('Run fewer Test Specs at once')
  await expect(page.getByRole('main').getByText('Timed out', { exact: true })).toBeVisible()

  const turn = conversation.getByRole('article', { name: /^Turn 1 by/ })
  await expect(turn).toContainText('Hm')
  await expect(turn.getByRole('alert')).toContainText('This turn took too long')

  // Without a script, a Test Run passes at once.
  await page.goto(`${stage.path}/new`)
  await page.getByRole('button', { name: 'Start Test Run' }).click()
  await expect(page.getByRole('main')).toContainText('Passed 1')
})
