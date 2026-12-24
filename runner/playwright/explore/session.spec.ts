// The browser of an exploratory run. It does the steps that an agent asks for
// and tells what the page looks like after them. The messages are documented
// in edgerunner/internal/runner/protocol/explore.go.
//
// The control plane has checked the steps, but the pages are not trusted.
import net from 'node:net';
import readline from 'node:readline';
import { type BrowserContext, type Locator, type Page, test } from '@playwright/test';

type Step = {
  action: string;
  ref?: string;
  url?: string;
  text?: string;
  secret?: string;
  key?: string;
  values?: string[];
  tab?: number;
  milliseconds?: number;
};
type Command = { id: number; steps?: Step[]; close?: boolean };

const SOCKET = '/run/runnerd/explore.sock';
const ACTION_TIMEOUT = 10_000;
const PAGE_TIMEOUT = 30_000;
// How long a page may go on loading after the last step.
const QUIET_TIMEOUT = 1_500;
const MAX_NOTES = 30;
const MAX_NOTE = 500;
const MAX_SNAPSHOT = 1 << 20;
// Terminal colours in Playwright's messages.
const COLOURS = /\u001b\[[0-9;]*m/g;

// Environment Secrets are typed into the Target Environment and nowhere else.
const trusted = [process.env.WEB_BASE_URL, process.env.API_BASE_URL].filter(Boolean).map((url) => new URL(url!).origin);

test('explores the Target Environment', async ({ context, page: first }) => {
  const session = new Session(context, first);
  const socket = net.connect(SOCKET);
  const send = (answer: object) => socket.write(`${JSON.stringify(answer)}\n`);
  send({ id: 0 });
  for await (const line of readline.createInterface({ input: socket })) {
    const command: Command = JSON.parse(line);
    if (command.close) break;
    const steps = await session.run(command.steps ?? []);
    send({ id: command.id, steps, ...(await session.view()) });
  }
  socket.end();
});

class Session {
  private notes: string[] = [];
  private count = 0;

  constructor(
    private readonly context: BrowserContext,
    private page: Page,
  ) {
    this.watch(page);
    context.on('page', (opened) => {
      this.watch(opened);
      this.page = opened;
      this.note('A new tab opened and is shown now.');
    });
  }

  private note(text: string) {
    if (this.notes.length < MAX_NOTES) this.notes.push(text.slice(0, MAX_NOTE));
  }

  private watch(page: Page) {
    page.on('console', (message) => {
      if (message.type() === 'error') this.note(`Console error: ${message.text()}`);
    });
    page.on('pageerror', (error) => this.note(`Uncaught error: ${error.message}`));
    page.on('response', (response) => {
      if (response.status() >= 400) this.note(`${response.request().method()} ${response.url()} answered ${response.status()}`);
    });
    page.on('requestfailed', (request) => {
      this.note(`${request.method()} ${request.url()} failed: ${request.failure()?.errorText}`);
    });
    page.on('crash', () => this.note('The page crashed.'));
    page.on('dialog', async (dialog) => {
      this.note(`A dialog (${dialog.type()}) said "${dialog.message()}" and was dismissed.`);
      await dialog.dismiss().catch(() => {});
    });
    page.on('close', () => {
      if (this.page !== page) return;
      this.page = this.context.pages().find((other) => other !== page) ?? page;
      this.note('The tab closed.');
    });
  }

  // Stops at the first step that fails.
  async run(steps: Step[]) {
    const results: { error?: string; locator?: string }[] = [];
    for (const step of steps) {
      this.count++;
      const element = step.ref ? this.page.getByRef(step.ref) : undefined;
      // Ask first: the element can be gone after the step.
      const locator = await this.locatorOf(element);
      const title = [step.action, locator ?? step.ref ?? step.url ?? step.key].filter(Boolean).join(' ');
      try {
        await test.step(title, () => this.take(step, element));
        results.push({ locator });
        console.log(`${this.count}. ${title}`);
      } catch (error) {
        const message = String((error as Error).message ?? error).replace(COLOURS, '');
        results.push({ locator, error: message });
        console.log(`${this.count}. ${title}: ${message.split('\n')[0]}`);
        break;
      }
    }
    return results;
  }

  // Returns code that finds the element in a Test Spec, if it is there.
  private async locatorOf(element?: Locator) {
    if (!element || (await element.count().catch(() => 0)) === 0) return undefined;
    return element.normalize().then(String, () => undefined);
  }

  private async take(step: Step, element?: Locator) {
    const { page } = this;
    const timeout = ACTION_TIMEOUT;
    switch (step.action) {
      case 'open':
        await page.goto(step.url!, { timeout: PAGE_TIMEOUT });
        break;
      case 'back':
        await page.goBack({ timeout: PAGE_TIMEOUT });
        break;
      case 'click':
        await element!.click({ timeout });
        break;
      case 'hover':
        await element!.hover({ timeout });
        break;
      case 'fill':
        await element!.fill(step.secret ? await secretFor(step.secret, element!) : (step.text ?? ''), { timeout });
        break;
      case 'press':
        await (element ? element.press(step.key!, { timeout }) : page.keyboard.press(step.key!));
        break;
      case 'select':
        await element!.selectOption(step.values ?? [], { timeout });
        break;
      case 'check':
        await element!.check({ timeout });
        break;
      case 'uncheck':
        await element!.uncheck({ timeout });
        break;
      case 'wait':
        if (step.text) await page.getByText(step.text).first().waitFor({ timeout: step.milliseconds || timeout });
        else await page.waitForTimeout(step.milliseconds ?? 0);
        break;
      case 'tab':
        await this.showTab(step.tab ?? 0);
        break;
      case 'screenshot':
        await page.screenshot({ path: test.info().outputPath(`step-${this.count}.png`), timeout });
        break;
      default:
        throw new Error('Unknown action.');
    }
  }

  private async showTab(index: number) {
    const page = this.context.pages()[index];
    if (!page) throw new Error('There is no such tab.');
    this.page = page;
    await page.bringToFront();
  }

  // Describes the page as it is now.
  async view() {
    const { page } = this;
    await page.waitForLoadState('domcontentloaded', { timeout: ACTION_TIMEOUT }).catch(() => {});
    await page.waitForLoadState('networkidle', { timeout: QUIET_TIMEOUT }).catch(() => {});
    const snapshot = await page.ariaSnapshot({ mode: 'ai', timeout: ACTION_TIMEOUT }).then((text) => withoutPasswords(page, text)).catch((error: Error) => {
      this.note(`The page cannot be read: ${error.message}`);
      return '';
    });
    const pages = this.context.pages();
    const tabs = await Promise.all(pages.map(async (tab) => ({ url: tab.url(), title: await tab.title().catch(() => '') })));
    const notes = this.notes;
    this.notes = [];
    const active = pages.indexOf(page);
    return { url: page.url(), title: tabs[active]?.title ?? '', tabs, active, snapshot: snapshot.slice(0, MAX_SNAPSHOT), notes };
  }
}

// Hides what is in the password fields of a snapshot: people see dots there,
// but Playwright returns the value, also one that a person typed. It is on the
// line of the field, or in a text below it when the field has a placeholder.
async function withoutPasswords(page: Page, snapshot: string) {
  const lines = snapshot.split('\n');
  for (let i = 0; i < lines.length; i++) {
    const field = /^(\s*)- textbox .*?\[ref=((?:f\d+)?e\d+)\].*?:( .*)?$/.exec(lines[i]);
    if (!field) continue;
    const [, indent, ref, value] = field;
    const type = await page.getByRef(ref).getAttribute('type', { timeout: 1_000 }).catch(() => 'password'); // It is gone: better safe.
    if (type?.toLowerCase() !== 'password') continue;
    if (value) lines[i] = lines[i].slice(0, -value.length) + ' (hidden)';
    for (let below = i + 1; lines[below]?.startsWith(`${indent}  `); below++) {
      lines[below] = lines[below].replace(/- text: .*/, '- text: (hidden)');
    }
  }
  return lines.join('\n');
}

// The value never leaves the runner: the control plane hides it wherever the
// page repeats it.
async function secretFor(name: string, element: Locator) {
  const value = process.env[name];
  if (value === undefined) throw new Error(`There is no Environment Secret ${name}.`);
  const origin = await element.evaluate(() => window.origin, undefined, { timeout: ACTION_TIMEOUT });
  if (!trusted.includes(origin)) {
    throw new Error(`Environment Secrets can only be typed into the Target Environment, not into ${origin}.`);
  }
  return value;
}
