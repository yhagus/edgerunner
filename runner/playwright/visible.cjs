// Node loads this first in every process of a live run. It makes each page
// show what Playwright does to it: a pointer that moves to where it clicks and
// a frame around the element. Playwright's input does not move the pointer of
// the screen. Hooking in here instead of a fixture reaches every context of
// every Test Spec, however it imports Playwright. takeover.cjs needs them as well.
//
// When Playwright holds an action of a browser with a window, it opens its
// Inspector in front of the page, where it takes the keys of the person who has
// control. This turns that off.
process.env.PW_CODEGEN_NO_INSPECTOR = '1';
const playwright = require('/opt/runner/node_modules/playwright-core');
const { attend, rememberAll } = require('./takeover.cjs');

// The title is off because it repeats typed text, which can be a secret.
const SHOWN = {
  cursor: 'pointer',
  duration: Math.max(600, Number(process.env.RUNNER_SLOW_MOTION) || 0),
  style: {
    point: 'width: 24px; height: 24px; border-radius: 50%; background: rgba(255, 64, 0, .55)',
    highlight: 'outline: 3px solid #ff4000; background: rgba(255, 64, 0, .15)',
    title: 'display: none',
  },
};

const show = (page) => {
  // The page may be closed already.
  page.screencast.showActions(SHOWN).catch(() => {});
};
const watch = (context) => {
  attend(context);
  context.pages().forEach(show);
  context.on('page', show);
};

for (const type of [playwright.chromium, playwright.firefox, playwright.webkit]) {
  const { launch, launchPersistentContext } = type;
  type.launch = async function (...args) {
    const browser = await launch.apply(this, args);
    browser.on('context', watch);
    const { close } = browser;
    browser.close = async (...options) => {
      await rememberAll(browser.contexts(), true);
      return close.apply(browser, options);
    };
    return browser;
  };
  type.launchPersistentContext = async function (...args) {
    const context = await launchPersistentContext.apply(this, args);
    watch(context);
    return context;
  };
}
