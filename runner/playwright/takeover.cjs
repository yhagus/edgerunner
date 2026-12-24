// Lets a person use the browser of a live run. visible.cjs calls attend for
// every browser context. The runner daemon says over a socket when to stop
// before the next action, and when to go on: see
// edgerunner/internal/runner/protocol/takeover.go.
const net = require('node:net');
const readline = require('node:readline');

const SOCKET = '/run/runnerd/takeover.sock';

// The open contexts, in the order in which they opened. The value tells
// whether a pause was requested that has not taken effect. Playwright cannot
// take such a request back: resuming fails until then, and the pause would
// come later, for ever. So it stays, and pausedstatechanged resumes at once.
const contexts = new Map();
// Tests whose timeout stands still. Playwright only does that while an action
// is held, but one that is under way goes on during a login, and must not
// cost the test its time.
const stopped = new Set();
let wanted = false;
// What the daemon knows: see TakeoverReport.
let reported = { paused: false, open: false };
let socket;
// Whether a person had control at any time in this run. From then on the
// platform learns the session of every context, to hide it in what the run
// leaves: see remember.
let used = false;
// Set for good once the session of a context could not be read.
let missing = false;
// Contexts whose session was read right before they close.
const closing = new WeakSet();
let limit = 0;

exports.attend = (context) => {
  connect();
  contexts.set(context, false);
  if (used) listen(context);
  const { close } = context;
  context.close = async (...args) => {
    await rememberAll([context], true);
    return close.apply(context, args);
  };
  context.debugger.on('pausedstatechanged', () => {
    if (isPaused(context)) contexts.set(context, false);
    steer(context);
    report();
  });
  context.once('close', () => {
    if (used && !closing.has(context)) missing = true; // The browser crashed.
    contexts.delete(context);
    seen.delete(context);
    // Otherwise the action that was held never learns that its page is gone.
    if (isPaused(context)) context.debugger.resume().catch(() => {});
    report();
  });
  steer(context);
  stopClock();
  report();
};

const isPaused = (context) => context.debugger.pausedDetails() !== null;

function steer(context) {
  if (!contexts.has(context)) return;
  if (isPaused(context)) {
    if (!wanted) context.debugger.resume().catch(() => {});
  } else if (wanted && !contexts.get(context)) {
    contexts.set(context, true);
    context.debugger.requestPause().catch(() => {}); // The context is closing.
  }
}

function stopClock() {
  if (!wanted) return;
  let info;
  try {
    info = require('/opt/runner/node_modules/@playwright/test').test.info();
  } catch {
    return; // No test is running, such as in a global setup.
  }
  if (stopped.has(info)) return;
  stopped.add(info);
  info._setIgnoreTimeouts(true);
}

function startClocks() {
  for (const info of stopped) info._setIgnoreTimeouts(false);
  stopped.clear();
}

function connect() {
  if (socket) return;
  socket = net.connect(SOCKET);
  socket.unref(); // It must not keep the process alive.
  socket.on('error', () => {}); // Without a daemon the tests still run.
  readline.createInterface({ input: socket }).on('line', (line) => obey(JSON.parse(line)));
}

const send = (message = {}) => socket.write(`${JSON.stringify({ ...reported, missing, ...message })}\n`);

function report() {
  const now = { paused: [...contexts.keys()].some(isPaused), open: used && contexts.size > 0 };
  if (now.paused === reported.paused && now.open === reported.open) return;
  reported = now;
  send();
}

function obey(order) {
  const paused = wanted;
  wanted = order.pause;
  limit = order.limit;
  if (order.used && !used) {
    used = true;
    for (const context of contexts.keys()) listen(context);
    report();
  }
  if (paused && !wanted) goOn();
  else follow();
  if (order.capture && order.all) rememberAll().then(() => send({ capture: order.capture }));
  else if (order.capture) capture(order.capture);
}

function follow() {
  if (wanted) stopClock();
  else startClocks();
  for (const context of contexts.keys()) steer(context);
}

// Lets the automation go on once the sessions are known: it can end them.
async function goOn() {
  await rememberAll();
  if (!wanted) follow(); // Otherwise somebody took over again.
}

// What requests and responses said about the session, by context. The storage
// of a browser has only the latest cookies, and some pages keep their token in
// memory.
const seen = new Map();
const MAX_SEEN = 500;

function listen(context) {
  if (seen.has(context)) return;
  const values = new Set();
  const reading = new Set();
  seen.set(context, { values, reading });
  const add = (value) => {
    if (value && values.size < MAX_SEEN) values.add(value);
  };
  const read = async (response) => {
    for (const { name, value } of await response.headersArray()) {
      if (name.toLowerCase() === 'set-cookie') add(value.split(';')[0].replace(/^[^=]*=/, '').trim());
    }
    const { authorization } = await response.request().allHeaders();
    add(authorization?.split(' ').at(-1));
  };
  context.on('response', (response) => {
    const done = read(response).catch(() => {}).then(() => reading.delete(done)); // The page may be gone.
    reading.add(done);
  });
}

const REMEMBER_TIMEOUT = 5_000;
const READ_TIMEOUT = 1_000;

// Reports the session of a context that a person may have signed in to. The last
// time, right before the context closes, is the one that must succeed: an
// earlier one that is still under way then fails.
async function remember(context, last) {
  if (!used || !contexts.has(context)) return;
  let timer;
  const late = new Promise((_, reject) => (timer = setTimeout(reject, REMEMBER_TIMEOUT)));
  try {
    const state = await Promise.race([late, session(context)]);
    if (state) send({ session: state });
  } catch {
    if (last || !closing.has(context)) {
      missing = true;
      send();
    }
  }
  clearTimeout(timer);
}

const rememberAll = (which = [...contexts.keys()], last = false) => {
  if (last) which.forEach((context) => closing.add(context));
  return Promise.all(which.map((context) => remember(context, last)));
};
exports.rememberAll = rememberAll;

async function session(context) {
  const { values, reading } = seen.get(context);
  // A response without an end must not cost the rest.
  await Promise.race([Promise.all(reading), new Promise((resolve) => setTimeout(resolve, READ_TIMEOUT))]);
  const state = await stateOf(context);
  const cookies = [...state.cookies, ...[...values].map((value) => ({ name: '', value }))];
  const origins = state.origins.map(({ indexedDB, ...origin }) => origin);
  if (!cookies.length && !origins.length) return undefined;
  // Rather a part than nothing. Playwright does not record databases.
  const part = [{ cookies, origins: state.origins }, { cookies, origins }, { cookies, origins: [] }].find(fits);
  if (!part || (origins.length && !part.origins.length)) missing = true;
  return part;
}

const fits = (state) => Buffer.byteLength(JSON.stringify(state)) <= limit;

// Some pages have databases that cannot be read. The rest is still useful.
const stateOf = (context) => context.storageState({ indexedDB: true }).catch(() => context.storageState());

async function capture(number) {
  const context = [...contexts.keys()].at(-1);
  const answer = { capture: number };
  try {
    if (context) answer.state = await stateOf(context);
    if (!fits(answer.state ?? null)) {
      delete answer.state;
      answer.error = 'too_large';
    }
  } catch (error) {
    answer.error = String(error.message ?? error).split('\n')[0];
  }
  send(answer);
}
