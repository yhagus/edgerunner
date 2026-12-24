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
let reported = false;
let socket;

exports.attend = (context) => {
  connect();
  contexts.set(context, false);
  context.debugger.on('pausedstatechanged', () => {
    if (isPaused(context)) contexts.set(context, false);
    steer(context);
    report();
  });
  context.once('close', () => {
    contexts.delete(context);
    // Otherwise the action that was held never learns that its page is gone.
    if (isPaused(context)) context.debugger.resume().catch(() => {});
    report();
  });
  steer(context);
  stopClock();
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

const send = (message) => socket.write(`${JSON.stringify(message)}\n`);

function report() {
  const paused = [...contexts.keys()].some(isPaused);
  if (paused === reported) return;
  reported = paused;
  send({ paused });
}

function obey(order) {
  wanted = order.pause;
  if (wanted) stopClock();
  else startClocks();
  for (const context of contexts.keys()) steer(context);
  if (order.capture) capture(order.capture, order.limit);
}

async function capture(number, limit) {
  const context = [...contexts.keys()].at(-1);
  const answer = { paused: reported, capture: number };
  try {
    // Some pages have databases that cannot be read. The rest is still useful.
    if (context) answer.state = await context.storageState({ indexedDB: true }).catch(() => context.storageState());
    if (Buffer.byteLength(JSON.stringify(answer.state ?? null)) > limit) {
      delete answer.state;
      answer.error = 'too_large';
    }
  } catch (error) {
    answer.error = String(error.message ?? error).split('\n')[0];
  }
  answer.paused = reported;
  send(answer);
}
