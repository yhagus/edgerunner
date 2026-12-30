import { createSharedAuthProfile } from './support/chats'
import { createProject } from './support/projects'
import { scriptRunner } from './support/runner'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

const requirement = (fields: Record<string, unknown>) => ({
  kind: 'requirement',
  basis: 'documented',
  ...fields,
})

const sources = [
  {
    name: 'orders.md',
    content: '# Orders\nCustomers can cancel a paid order.\n',
    mimeType: 'text/markdown',
  },
  {
    name: 'billing.csv',
    content: 'reference,title\nPAY-1,Refunds are paid back\n',
    mimeType: 'text/csv',
  },
]

test('reviews what the agent suggests from a document and a spreadsheet', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const project = await createProject(adminApi)
  await createTargetEnvironment(adminApi, project.id, { name: 'dev' })
  await createSharedAuthProfile(adminApi)
  const base = `/api/v1/projects/${project.id}`
  await adminApi.post(`${base}/acceptance-reviews`, {
    data: { name: 'Summer release', deliveryOrder: 1 },
  })
  // The leading digits of time-ordered IDs also occur in unrelated chat prompts.
  const focus = `Project ${project.id}`
  await scriptRunner(stack.runnerDirectory, {
    match: focus,
    turn: [
      {
        tool: {
          name: 'propose_acceptance_requirements',
          input: {
            suggestions: [
              requirement({
                source: 'billing.csv, row 2',
                businessArea: 'Billing',
                reference: 'PAY-1',
                title: 'Refunds are paid back',
                priority: 'essential',
                criteria: [{ text: 'The money returns within a week', mandatory: true }],
              }),
              requirement({ basis: 'inferred', title: 'Carts are kept for a week' }),
              {
                kind: 'exclusion',
                basis: 'documented',
                source: 'orders.md, Orders',
                description: 'Gift cards',
              },
            ],
          },
        },
      },
      { text: 'Suggested' },
    ],
  })

  const page = await signIn('qa_engineer', `/projects/${project.id}/user-acceptance/reviews`)
  await page.getByRole('link', { name: 'Prepare acceptance review' }).click()
  await page.getByLabel('Source material').setInputFiles(
    sources.map(({ name, mimeType, content }) => ({
      name,
      mimeType,
      buffer: Buffer.from(content),
    })),
  )
  await page.getByLabel('What to focus on').fill(focus)
  await page.getByRole('button', { name: 'Prepare' }).click()

  await page.getByRole('link', { name: 'Review suggestions' }).click()
  const refunds = page.getByRole('article', { name: 'Refunds are paid back' })
  await expect(refunds.getByText('Source: billing.csv, row 2')).toBeVisible()
  await expect(refunds.getByText('Documented')).toBeVisible()
  const carts = page.getByRole('article', { name: 'Carts are kept for a week' })
  await expect(carts.getByText('Inferred from product behaviour')).toBeVisible()
  await expect(carts.getByText(/Missing: source, Business Area/)).toBeVisible()

  await carts.getByRole('button', { name: 'Reject' }).click()
  await expect(carts).toBeHidden()

  await refunds.getByRole('textbox', { name: 'Title' }).fill('Refunds reach the customer')
  await refunds.getByRole('checkbox', { name: 'Select requirement' }).click()
  await page
    .getByRole('article', { name: 'Gift cards' })
    .getByRole('checkbox', { name: 'Select exclusion' })
    .click()
  await page.getByRole('combobox', { name: 'Draft review' }).click()
  await page.getByRole('option', { name: 'Summer release' }).click()
  await page.getByRole('button', { name: 'Add 2 to the draft' }).click()
  await expect(page.getByText('Every suggestion is decided.')).toBeVisible()

  await page.getByRole('link', { name: 'Open review' }).click()
  await expect(page.getByText('Refunds reach the customer')).toBeVisible()
  await expect(page.getByText('Gift cards')).toBeVisible()
  await expect(page.getByText('Carts are kept for a week')).toBeHidden()
})
