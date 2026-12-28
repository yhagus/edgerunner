import type { APIRequestContext, Page } from '@playwright/test'
import { createAccount, newAccount, roleAccounts } from './support/accounts'
import type { Account } from './support/accounts'
import { createChatStage } from './support/chats'
import { forgetAgentBrowser, scriptAgentBrowser, scriptRunner } from './support/runner'
import { expect, test } from './support/test'

const findingTitle = 'The total ignores the discount'

/**
 * A Project of Olga Owner in which a private Chat Thread of the QA engineer
 * left one of everything that a Project shares.
 */
async function createAgentResults(
  adminApi: APIRequestContext,
  creatorApi: APIRequestContext,
  ownerApi: APIRequestContext,
  runnerDirectory: string,
) {
  const chat = await createChatStage(adminApi, { creatorApi, ownerApi })
  const prompt = `Test the shop of ${chat.thread.id}`
  await scriptAgentBrowser(runnerDirectory, [
    { stdout: 'Opened the shop' },
    { answer: { url: 'https://dev.acme.test/', title: 'Shop', snapshot: '- button "Buy"' } },
  ])
  await scriptRunner(runnerDirectory, {
    match: prompt,
    turn: [
      { write: { path: 'tests/api/discount.spec.ts', content: 'export {}\n' } },
      { tool: { name: 'browser_explore', input: {} } },
      { tool: { name: 'browser_explore', input: { close: true } } },
      { tool: { name: 'run_playwright_api', input: { retries: 1 } } },
      {
        tool: {
          name: 'create_qa_finding_draft',
          input: { title: findingTitle, severity: 'high', steps: ['Enter a discount'] },
        },
      },
      { text: 'Done.' },
    ],
  })
  await chat.sendPrompt(prompt)
  await chat.waitUntilIdle()
  return { ...chat, projectPath: `/projects/${chat.project.id}` }
}

function runRow(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name })
}

function threadLinks(page: Page) {
  return page.getByRole('main').getByRole('link', { name: /^Chat Thread/ })
}

async function openFinding(page: Page, projectPath: string) {
  await page.goto(`${projectPath}/qa-findings`)
  await page.getByRole('link', { name: findingTitle }).click()
  await expect(page.getByRole('heading', { name: findingTitle })).toBeVisible()
}

async function openArtifactsOfExploration(page: Page) {
  await runRow(page, 'Exploration by the agent').getByRole('link').click()
  await page.getByRole('tab', { name: 'Artifacts' }).click()
}

test.afterEach(({ stack }) => forgetAgentBrowser(stack.runnerDirectory))

test('leads the creator of a Chat Thread from its results back to it', async ({
  adminApi,
  apiAs,
  engineerApi,
  signIn,
  stack,
}) => {
  const owner = await createAccount(adminApi, newAccount('Olga Owner'), 'qa_engineer')
  const chat = await createAgentResults(
    adminApi,
    engineerApi,
    await apiAs(owner),
    stack.runnerDirectory,
  )
  const page = await signIn('qa_engineer', `${chat.projectPath}/test-runs?thread=${chat.thread.id}`)

  await expect(
    page.getByRole('search', { name: 'Test Runs' }).getByRole('link', { name: /^Chat Thread/ }),
  ).toBeVisible()
  await expect(runRow(page, 'API only on dev')).toContainText('by the agent for Quinn Engineer')
  await openArtifactsOfExploration(page)
  await page.getByRole('link', { name: 'Agent transcript' }).click()
  await expect(page.getByRole('main')).toContainText('only you can see it')
  await expect(page.getByRole('link', { name: 'New QA Finding' })).toHaveCount(0)

  await openFinding(page, chat.projectPath)
  await expect(threadLinks(page)).toHaveCount(1)
  await page.goto(`${chat.projectPath}/qa-assets?view=commits`)
  await threadLinks(page).click()
  await expect(page).toHaveURL(chat.path)
})

const observers: { who: string; accountOf: (owner: Account) => Account }[] = [
  { who: 'another member', accountOf: (owner) => owner },
  { who: 'an administrator outside the Project', accountOf: () => roleAccounts.admin },
]

for (const { who, accountOf } of observers) {
  test(`shows ${who} the results of an agent, but not its Chat Thread`, async ({
    adminApi,
    apiAs,
    engineerApi,
    signIn,
    stack,
  }) => {
    const owner = await createAccount(adminApi, newAccount('Olga Owner'), 'qa_engineer')
    const chat = await createAgentResults(
      adminApi,
      engineerApi,
      await apiAs(owner),
      stack.runnerDirectory,
    )
    const page = await signIn(
      accountOf(owner),
      `${chat.projectPath}/test-runs?thread=${chat.thread.id}`,
    )
    const main = page.getByRole('main')

    await expect(page.getByText('No Test Run matches')).toBeVisible()
    await expect(main).not.toContainText('Chat Thread')
    await page.getByRole('link', { name: 'Show all Test Runs' }).click()
    await expect(runRow(page, 'API only on dev')).toContainText('by Quinn Engineer')
    await runRow(page, 'API only on dev').getByRole('link').click()
    await expect(page.getByRole('complementary', { name: 'Details' })).toContainText('dev')
    await expect(main).not.toContainText('Chat Thread')
    await page.getByRole('link', { name: 'All Test Runs' }).click()
    await openArtifactsOfExploration(page)
    await expect(page.getByRole('link', { name: 'run.log' })).toBeVisible()
    await expect(main).not.toContainText(/transcript/i)

    await openFinding(page, chat.projectPath)
    await expect(main).toContainText('by the agent for Quinn Engineer')
    await expect(main).not.toContainText('Chat Thread')

    await page.goto(`${chat.projectPath}/qa-assets?view=commits`)
    const commit = page.getByRole('list', { name: 'Commits' }).getByRole('listitem').first()
    await expect(commit).toContainText('Quinn Engineer')
    await commit.getByRole('link', { name: 'Agent turn' }).click()
    await expect(main).toContainText('tests/api/discount.spec.ts')
    await expect(main).not.toContainText('Chat Thread')

    await page.goto(`/usage?project=${chat.project.id}&group=user`)
    await expect(runRow(page, 'Quinn Engineer')).toContainText('120')
    await expect(page.getByRole('table').getByRole('link')).toHaveCount(0)
    await page.getByRole('radio', { name: 'Chat Thread' }).click()
    await expect(runRow(page, 'Other Chat Threads')).toContainText(`in ${chat.project.name}`)
    await expect(runRow(page, 'Other Chat Threads')).toContainText('120')
    await expect(page.getByRole('table').getByRole('link')).toHaveCount(0)
    await expect(main).not.toContainText(chat.thread.title)
  })
}
